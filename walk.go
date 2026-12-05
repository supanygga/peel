package peel

import (
	"fmt"
	"reflect"
	"slices"
)

// Walking struct fields with encoding/json-style embedding. Used for T itself
// and for nested structs in bracket notation.

// visitFunc is called for each field walkFields doesn't flatten or skip.
type visitFunc func(f reflect.StructField, index []int) error

// walkFields visits the exported fields of t depth-first, flattening embedded
// structs like encoding/json: an embedded struct (or pointer to struct) is
// flattened unless it has a peel tag or a json tag that names it.
// An embedded json:"-" is skipped with everything in it.
//
// Not visited: unexported fields (an error if they have a peel tag), and
// unexported embedded pointers, which reflect can't allocate.
// An embedded type already on the current path is skipped, so embedding
// cycles through pointers terminate.
func walkFields(t reflect.Type, index []int, visit visitFunc) error {
	w := walker{visit: visit, onPath: map[reflect.Type]bool{t: true}}
	return w.walk(t, index)
}

type walker struct {
	visit  visitFunc
	onPath map[reflect.Type]bool // embedded types on the current path
}

func (w *walker) walk(t reflect.Type, index []int) error {
	for i := range t.NumField() {
		f := t.Field(i)
		idx := append(slices.Clip(index), i)

		var err error
		switch st, skip := embedded(f); {
		case skip:
		case st != nil:
			err = w.walkEmbedded(st, idx)
		default:
			err = w.field(f, idx)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// walkEmbedded flattens the embedded struct type st, unless it is already
// on the path.
func (w *walker) walkEmbedded(st reflect.Type, index []int) error {
	if w.onPath[st] {
		return nil
	}
	w.onPath[st] = true
	defer delete(w.onPath, st)
	return w.walk(st, index)
}

// field visits an ordinary field. Unexported fields are skipped; with a peel
// tag that's an error, since the tag can't work.
func (w *walker) field(f reflect.StructField, index []int) error {
	if f.IsExported() {
		return w.visit(f, index)
	}
	if _, tagged := f.Tag.Lookup(tagName); tagged {
		return fmt.Errorf("field %s: unexported field with a peel tag", f.Name)
	}
	return nil
}

// embedded decides what walkFields does with f: flatten the struct type
// it returns, skip f with everything in it, or, when it returns neither,
// treat f as an ordinary field.
func embedded(f reflect.StructField) (flatten reflect.Type, skip bool) {
	if !f.Anonymous {
		return nil, false
	}
	if _, tagged := f.Tag.Lookup(tagName); tagged {
		return nil, false
	}
	jtag := f.Tag.Get(jsonTagName)
	if jtag == jsonSkip {
		return nil, true
	}
	if validJSONKey(jsonTagKey(jtag)) {
		return nil, false // named by json: an ordinary field
	}

	st, isPtr := f.Type, f.Type.Kind() == reflect.Pointer
	if isPtr {
		st = st.Elem()
	}
	if st.Kind() != reflect.Struct {
		return nil, false
	}
	if isPtr && !f.IsExported() {
		return nil, true
	}
	return st, false
}
