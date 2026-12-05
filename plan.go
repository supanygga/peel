package peel

import (
	"fmt"
	"reflect"
	"slices"
)

// Type analysis: T → plan (docs/diagrams/02-type-plan.md).
// Everything that can't work is reported here, before request data is read.
//
// Files: plan.go (top-level fields), walk.go (field walk and embedding),
// nested.go (structured types for bracket notation), shadow.go (body).

// plan describes how to fill one struct type.
type plan struct {
	typ    reflect.Type
	fields []fieldPlan
	body   *shadowType // nil when no field reads the body
	rest   []int       // index path of the Rest field; nil if none
}

// shape is how a field's value is laid out in a non-body source.
type shape int

const (
	shapeInvalid     shape = iota // zero value: not set (a field read only from the body)
	shapeScalar                   // one value; any type with a converter, even a struct like time.Time
	shapeScalarSlice              // slice of scalars: tags, tags[] or tags[i]
	shapeStructured               // struct, slice or map without a converter: bracket notation
)

// fieldPlan is the plan for one top-level field (after flattening embedded structs).
type fieldPlan struct {
	index    []int // reflect index path into T
	name     string
	typ      reflect.Type
	entries  []entry   // sources in priority order
	shape    shape     // for path/query/header entries; shapeInvalid if only body
	conv     converter // shapeScalar: whole value; shapeScalarSlice: one element
	wantsAll bool      // shapeScalar: conv takes every value (ValuesUnmarshaler)
	nested   *nested   // shapeStructured only
}

var restType = reflect.TypeFor[Rest]()

// planner holds the state of one buildPlan call.
type planner struct {
	p    *plan
	memo nestedMemo
}

// buildPlan analyses t. t must be a struct type.
// Errors wrap ErrInvalidType and name the field:
// "peel: invalid type: field Page: …".
func buildPlan(t reflect.Type) (*plan, error) {
	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("%w: %s is not a struct", ErrInvalidType, t)
	}

	pl := &planner{p: &plan{typ: t}, memo: nestedMemo{}}
	if err := walkFields(t, nil, pl.visit); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidType, err)
	}

	body, err := buildShadow(pl.p.fields)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidType, err)
	}
	pl.p.body = body
	return pl.p, nil
}

// visit adds one top-level field to the plan; errors get the field name.
func (pl *planner) visit(f reflect.StructField, index []int) error {
	if err := pl.addField(f, index); err != nil {
		return fmt.Errorf("field %s: %w", f.Name, err)
	}
	return nil
}

func (pl *planner) addField(f reflect.StructField, index []int) error {
	ft, ok, err := tagOf(f)
	if err != nil || !ok {
		return err
	}
	if ft.rest {
		return pl.setRest(f, index)
	}

	fp, err := pl.planField(f, index, ft.entries)
	if err != nil {
		return err
	}
	pl.p.fields = append(pl.p.fields, fp)
	return nil
}

// setRest records the Rest field. Errors: wrong type, a second Rest field.
func (pl *planner) setRest(f reflect.StructField, index []int) error {
	if f.Type != restType {
		return fmt.Errorf("rest field must be peel.Rest, not %s", f.Type)
	}
	if pl.p.rest != nil {
		return fmt.Errorf("second rest field")
	}
	pl.p.rest = index
	return nil
}

// tagOf returns the sources of a top-level field: the peel tag if there is one,
// else body by JSON name if there is a json tag. ok is false when the field is
// not filled: no tag at all, or only json:"-".
func tagOf(f reflect.StructField) (ft fieldTag, ok bool, err error) {
	if tag, has := f.Tag.Lookup(tagName); has {
		ft, err = parseTag(tag)
		return ft, err == nil, err
	}
	if hasJSONTag(f) {
		name, _ := jsonName(f)
		return fieldTag{entries: []entry{{src: sourceBody, key: name}}}, true, nil
	}
	return fieldTag{}, false, nil
}

// planField builds the plan for one field from its entries. A field read only
// from the body needs no shape: encoding/json fills it.
func (pl *planner) planField(f reflect.StructField, index []int, entries []entry) (fieldPlan, error) {
	fp := fieldPlan{index: index, name: f.Name, typ: f.Type, entries: entries}
	if !readsStrings(entries) {
		return fp, nil
	}

	sh, err := shapeOf(f.Type)
	if err != nil {
		return fp, err
	}
	fp.shape = sh
	if err := checkSources(fp); err != nil {
		return fp, err
	}

	switch sh {
	case shapeScalar:
		fp.conv, fp.wantsAll, _ = converterFor(f.Type)
	case shapeScalarSlice:
		fp.conv, _, _ = converterFor(deref(f.Type).Elem())
	case shapeStructured:
		fp.nested, err = pl.memo.build(f.Type)
	}
	return fp, err
}

// readsStrings reports whether any entry is a string source: path, query or header.
func readsStrings(entries []entry) bool {
	return slices.ContainsFunc(entries, func(e entry) bool { return e.src != sourceBody })
}

// shapeOf decides the shape of t: a converter is checked first, then slice of
// scalars, then structured.
func shapeOf(t reflect.Type) (shape, error) {
	if _, _, ok := converterFor(t); ok {
		return shapeScalar, nil
	}
	b := deref(t)
	switch b.Kind() {
	case reflect.Slice:
		if _, _, ok := converterFor(b.Elem()); ok {
			return shapeScalarSlice, nil
		}
		return shapeStructured, nil
	case reflect.Struct, reflect.Map:
		return shapeStructured, nil
	}
	return shapeInvalid, fmt.Errorf("unsupported type %s", t)
}

// checkSources rejects combinations the plan can't serve: a structured field
// read from path or header. Structured values come only from query or body.
func checkSources(fp fieldPlan) error {
	if fp.shape != shapeStructured {
		return nil
	}
	i := slices.IndexFunc(fp.entries, func(e entry) bool {
		return e.src == sourcePath || e.src == sourceHeader
	})
	if i < 0 {
		return nil
	}
	e := fp.entries[i]
	return fmt.Errorf("%s%s%s: %s takes only scalars and slices of scalars", e.src, tagKeySep, e.key, e.src)
}

func deref(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}
