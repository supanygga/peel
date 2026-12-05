package peel

import (
	"fmt"
	"reflect"
	"strconv"
)

// Bracket notation, step 2: tree + type → value (docs/diagrams/05-brackets.md).
//
// Errors name the path below the field: "query=items: [0]: [name]: …".
// When several keys are wrong, which one is reported depends on map order.

// fillNested expects dst to be settable and not a pointer.
func fillNested(dst reflect.Value, n *nested, t *node) error {
	switch n.kind {
	case reflect.Slice:
		return fillSlice(dst, n, t)
	case reflect.Map:
		return fillMap(dst, n, t)
	case reflect.Struct:
		return fillStruct(dst, n, t)
	}
	return fmt.Errorf("%s can't be filled from brackets", n.typ)
}

// fillSlice checks that the children are exactly 0..n-1 in canonical form
// before allocating, then fills each element. Memory is bounded by the number
// of keys sent.
//
// A leaf is a slice of scalars sent as k=a&k=b or k[]=a&k[]=b.
func fillSlice(dst reflect.Value, n *nested, t *node) error {
	if t.children == nil {
		if n.conv == nil {
			return fmt.Errorf("%w: a slice of structured values needs indices", ErrWrongForm)
		}
		return setSlice(dst, n.conv, t.values)
	}

	l, err := sliceLen(t.children)
	if err != nil {
		return err
	}
	s := reflect.MakeSlice(n.typ, l, l)
	for i := range l {
		if err := fillElem(s.Index(i), n.conv, n.elem, t.children[strconv.Itoa(i)]); err != nil {
			return fmt.Errorf("[%d]: %w", i, err)
		}
	}
	dst.Set(s)
	return nil
}

// fillMap converts each child key with n.keyConv and fills the values.
// Two keys that convert to the same map key ("1" and "01" for int) are an error.
func fillMap(dst reflect.Value, n *nested, t *node) error {
	if t.children == nil {
		return fmt.Errorf("%w: a map needs keys in brackets", ErrWrongForm)
	}

	m := reflect.MakeMapWithSize(n.typ, len(t.children))
	for key, child := range t.children {
		if err := fillMapEntry(m, n, key, child); err != nil {
			return fmt.Errorf("[%s]: %w", key, err)
		}
	}
	dst.Set(m)
	return nil
}

func fillMapEntry(m reflect.Value, n *nested, key string, t *node) error {
	k := reflect.New(n.typ.Key()).Elem()
	if err := n.keyConv(k, []string{key}); err != nil {
		return fmt.Errorf("key: %w", err)
	}
	if m.MapIndex(k).IsValid() {
		return fmt.Errorf("%w: another key converts to the same map key", ErrMultipleValues)
	}

	v := reflect.New(n.typ.Elem()).Elem()
	if err := fillElem(v, n.conv, n.elem, t); err != nil {
		return err
	}
	m.SetMapIndex(k, v)
	return nil
}

// fillStruct matches children to inner fields by JSON name, exact case.
// Unknown children are ignored.
func fillStruct(dst reflect.Value, n *nested, t *node) error {
	if t.children == nil {
		return fmt.Errorf("%w: a struct needs field names in brackets", ErrWrongForm)
	}

	for name, child := range t.children {
		in := n.fields[name]
		if in == nil {
			continue
		}
		f := fieldByIndex(dst, in.index)
		if err := fillElem(f, in.conv, in.nested, child); err != nil {
			return fmt.Errorf("[%s]: %w", name, err)
		}
	}
	return nil
}

// fillElem fills one element, map value or struct field: with conv when the
// type has a converter (t must be a leaf), else as the nested type n.
func fillElem(dst reflect.Value, conv converter, n *nested, t *node) error {
	if conv == nil {
		return fillNested(derefAlloc(dst), n, t)
	}
	if t.children != nil {
		return fmt.Errorf("%w: a single value can't have deeper brackets", ErrWrongForm)
	}
	return conv(dst, t.values)
}

// sliceLen returns n for children keyed exactly "0".."n-1".
// Errors: non-canonical index ("01", "+1", "-1"), gaps.
func sliceLen(children map[string]*node) (int, error) {
	for k := range children {
		i, ok := parseIndex(k)
		if !ok {
			return 0, fmt.Errorf("%w: %q is not an index", ErrBadIndex, k)
		}
		if i >= len(children) {
			return 0, fmt.Errorf("%w: index %d leaves a gap", ErrBadIndex, i)
		}
	}
	return len(children), nil
}
