package peel

import (
	"fmt"
	"reflect"
)

// Structured types for bracket notation (docs/diagrams/05-brackets.md):
// what buildPlan knows about a struct, slice or map read from the query.

// nested describes a structured type reachable through bracket notation.
// Pointers are stripped from typ; the fill code allocates them.
type nested struct {
	typ      reflect.Type
	kind     reflect.Kind      // Struct, Slice or Map
	elem     *nested           // Slice/Map: element when it is structured
	conv     converter         // Slice/Map: element when it has a converter
	wantsAll bool              // conv takes every value (ValuesUnmarshaler)
	keyConv  converter         // Map: key
	fields   map[string]*inner // Struct: JSON name → inner field
}

// inner is one field of a nested struct. Exactly one of conv and nested is
// set; a slice of scalars is a nested Slice with conv.
type inner struct {
	index    []int
	typ      reflect.Type
	conv     converter
	wantsAll bool
	nested   *nested
}

// nestedMemo holds the types analysed so far in one buildPlan call, keyed
// without pointers. A recursive type gets the same *nested back while it is
// still being built, so analysis terminates.
type nestedMemo map[reflect.Type]*nested

// build analyses a structured type.
// Errors: a peel tag inside it, two fields with the same JSON key, unsupported
// element or key types.
func (m nestedMemo) build(t reflect.Type) (*nested, error) {
	t = deref(t)
	if n, ok := m[t]; ok {
		return n, nil
	}
	n := &nested{typ: t, kind: t.Kind()}
	m[t] = n

	var err error
	switch t.Kind() {
	case reflect.Slice:
		err = m.setElem(n, t.Elem())
	case reflect.Map:
		err = m.buildMap(n)
	case reflect.Struct:
		err = m.buildStruct(n)
	default:
		err = fmt.Errorf("unsupported type %s", t)
	}

	if err != nil {
		delete(m, t)
		return nil, err
	}
	return n, nil
}

func (m nestedMemo) buildMap(n *nested) error {
	kc, _, ok := converterFor(n.typ.Key())
	if !ok {
		return fmt.Errorf("unsupported map key type %s", n.typ.Key())
	}
	n.keyConv = kc
	return m.setElem(n, n.typ.Elem())
}

// setElem fills the element part of a Slice or Map: a converter if the
// element has one, else a nested type.
func (m nestedMemo) setElem(n *nested, et reflect.Type) error {
	if c, all, ok := converterFor(et); ok {
		n.conv, n.wantsAll = c, all
		return nil
	}
	e, err := m.build(et)
	n.elem = e
	return err
}

// buildStruct fills n.fields from the exported fields of n.typ, named by the
// json rules. Embedded structs are flattened the same way as at the top level.
func (m nestedMemo) buildStruct(n *nested) error {
	n.fields = map[string]*inner{}
	return walkFields(n.typ, nil, func(f reflect.StructField, index []int) error {
		return m.addInner(n, f, index)
	})
}

func (m nestedMemo) addInner(n *nested, f reflect.StructField, index []int) error {
	if _, ok := f.Tag.Lookup(tagName); ok {
		return fmt.Errorf("%s.%s: peel tag inside a nested type; use json tags", n.typ, f.Name)
	}
	name, skip := jsonName(f)
	if skip {
		return nil
	}
	if _, dup := n.fields[name]; dup {
		return fmt.Errorf("%s: two fields with key %q", n.typ, name)
	}

	in, err := m.innerOf(f, index)
	if err != nil {
		return fmt.Errorf("%s.%s: %w", n.typ, f.Name, err)
	}
	n.fields[name] = in
	return nil
}

// innerOf builds the inner field: a converter if the type has one, else a
// nested type.
func (m nestedMemo) innerOf(f reflect.StructField, index []int) (*inner, error) {
	in := &inner{index: index, typ: f.Type}
	if c, all, ok := converterFor(f.Type); ok {
		in.conv, in.wantsAll = c, all
		return in, nil
	}
	e, err := m.build(f.Type)
	in.nested = e
	return in, err
}
