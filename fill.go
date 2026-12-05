package peel

import (
	"fmt"
	"reflect"
)

// Filling one field: which source wins (docs/diagrams/03-field-fill.md).
// The first entry whose key is present wins; after that there is no fallback.
//
// The destination is passed as field, a function that returns the field inside
// T. Call it only once a value is present: it allocates nil embedded pointer
// structs on the way.

// fillField sets the field from the first present source.
// If no source has the key, field is never called and the field keeps its zero value.
// Errors wrap ErrInvalidRequest: "peel: invalid request: field Page: query=page: …".
func fillField(field func() reflect.Value, fp *fieldPlan, d *requestData) error {
	for _, e := range fp.entries {
		present, err := fillFrom(field, fp, e, d)
		if err != nil {
			return fmt.Errorf("%w: field %s: %s%s%s: %w", ErrInvalidRequest, fp.name, e.src, tagKeySep, e.key, err)
		}
		if present {
			return nil
		}
	}
	return nil
}

func fillFrom(field func() reflect.Value, fp *fieldPlan, e entry, d *requestData) (present bool, err error) {
	switch e.src {
	case sourcePath:
		return fromPath(field, fp, e.key, d)
	case sourceQuery:
		return fromQuery(field, fp, e.key, d)
	case sourceHeader:
		return fromHeader(field, fp, e.key, d)
	case sourceBody:
		return fromBody(field, fp, e.key, d)
	}
	return false, fmt.Errorf("unknown source %q", e.src)
}

// fromQuery handles a query entry. present is false when the root key isn't
// in the query in any form: key, key[] or key[…].
func fromQuery(field func() reflect.Value, fp *fieldPlan, key string, d *requestData) (present bool, err error) {
	switch fp.shape {
	case shapeScalar:
		return queryScalar(field, fp, key, d)
	case shapeScalarSlice:
		return querySlice(field, fp, key, d)
	case shapeStructured:
		return queryStructured(field, fp, key, d)
	}
	return false, fmt.Errorf("field has no shape for query")
}

// queryScalar reads key exactly. key[…] for a scalar is present but wrong.
func queryScalar(field func() reflect.Value, fp *fieldPlan, key string, d *requestData) (bool, error) {
	values, ok := d.query[key]
	if ok {
		return true, setValues(field(), fp, values)
	}
	if hasRoot(d.query, key) {
		return true, fmt.Errorf("%w: a single value can't be sent with brackets", ErrWrongForm)
	}
	return false, nil
}

func querySlice(field func() reflect.Value, fp *fieldPlan, key string, d *requestData) (bool, error) {
	values, f, err := scalarSliceValues(d.query, key)
	if err != nil {
		return true, err
	}
	if f == formAbsent {
		return false, nil
	}
	return true, setValues(field(), fp, values)
}

func queryStructured(field func() reflect.Value, fp *fieldPlan, key string, d *requestData) (bool, error) {
	if !hasRoot(d.query, key) {
		return false, nil
	}
	t, err := buildTree(d.query, key)
	if err != nil {
		return true, err
	}
	return true, fillNested(derefAlloc(field()), fp.nested, t)
}

// fromHeader handles a header entry. Empty values count as absent. Each header
// line is one value; comma-separated lists are not split.
func fromHeader(field func() reflect.Value, fp *fieldPlan, key string, d *requestData) (present bool, err error) {
	var values []string
	for _, v := range d.header.Values(key) {
		if v != "" {
			values = append(values, v)
		}
	}
	if len(values) == 0 {
		return false, nil
	}
	return true, setValues(field(), fp, values)
}

// fromPath handles a path entry via r.PathValue. "" counts as absent:
// r.PathValue can't tell a missing param from an empty one.
func fromPath(field func() reflect.Value, fp *fieldPlan, key string, d *requestData) (present bool, err error) {
	v := d.req.PathValue(key)
	if v == "" {
		return false, nil
	}
	return true, setValues(field(), fp, []string{v})
}

// fromBody copies the decoded shadow value into the field (no string conversion).
func fromBody(field func() reflect.Value, fp *fieldPlan, key string, d *requestData) (present bool, err error) {
	if d.shadow == nil {
		return false, nil
	}
	v, ok := d.shadow.lookup(d.body, key)
	if !ok {
		return false, nil
	}
	field().Set(v)
	return true, nil
}

// setValues converts string values into dst according to fp.shape:
// scalar → exactly one value, unless the type is a ValuesUnmarshaler;
// scalar slice → each value is one element.
func setValues(dst reflect.Value, fp *fieldPlan, values []string) error {
	switch fp.shape {
	case shapeScalar:
		return fp.conv(dst, values)
	case shapeScalarSlice:
		return setSlice(derefAlloc(dst), fp.conv, values)
	}
	return fmt.Errorf("%s can't be set from strings", fp.typ)
}

// setSlice converts each value into one element. Errors name the element:
// "[2]: …".
func setSlice(dst reflect.Value, conv converter, values []string) error {
	s := reflect.MakeSlice(dst.Type(), len(values), len(values))
	for i, v := range values {
		if err := conv(s.Index(i), []string{v}); err != nil {
			return fmt.Errorf("[%d]: %w", i, err)
		}
	}
	dst.Set(s)
	return nil
}

// derefAlloc follows pointers in v, allocating nil ones, and returns the
// first non-pointer value. v must be settable.
func derefAlloc(v reflect.Value) reflect.Value {
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
		v = v.Elem()
	}
	return v
}
