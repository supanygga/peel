package peel

import (
	"encoding/json"
	"fmt"
	"reflect"
)

// The shadow struct for the body.
//
// For every field with a body entry, the shadow struct has a pointer field
// with the same JSON key:
//
//	Note   string `peel:"body=note"`   →  F0 *string `json:"note"`
//	Filter Filter `json:"filter"`      →  F1 *Filter `json:"filter"`
//
// encoding/json decodes the body into it; nil means "key absent".
// Fields from other sources are not in it, so nothing leaks into them.
//
// One shadow field per distinct key: encoding/json ignores both fields when two
// have the same JSON name. Two body entries with the same key and different
// types are a plan error; with the same type they share the shadow field.

// shadowType is the generated type and where each body key lives in it.
type shadowType struct {
	typ   reflect.Type   // built with reflect.StructOf
	byKey map[string]int // JSON key → field index in typ
}

// buildShadow creates the shadow type for all body entries in fields.
// It returns nil when there are none.
// Errors: a key encoding/json can't use as a tag name, one key with two types.
func buildShadow(fields []fieldPlan) (*shadowType, error) {
	b := shadowBuilder{byKey: map[string]int{}}
	for _, fp := range fields {
		if err := b.addField(fp); err != nil {
			return nil, fmt.Errorf("field %s: %w", fp.name, err)
		}
	}
	if len(b.fields) == 0 {
		return nil, nil
	}
	return &shadowType{typ: reflect.StructOf(b.fields), byKey: b.byKey}, nil
}

type shadowBuilder struct {
	fields []reflect.StructField
	byKey  map[string]int
}

func (b *shadowBuilder) addField(fp fieldPlan) error {
	for _, e := range fp.entries {
		if e.src != sourceBody {
			continue
		}
		if err := b.addKey(e.key, fp.typ); err != nil {
			return err
		}
	}
	return nil
}

// addKey adds a shadow field for key, or checks that the existing one has the
// same type.
func (b *shadowBuilder) addKey(key string, typ reflect.Type) error {
	if j, ok := b.byKey[key]; ok {
		if have := b.fields[j].Type.Elem(); have != typ {
			return fmt.Errorf("body key %q is already read as %s, not %s", key, have, typ)
		}
		return nil
	}
	if !validJSONKey(key) {
		return fmt.Errorf("body key %q can't be a JSON tag name (quote, backslash or control character)", key)
	}

	tag := key
	if tag == jsonSkip {
		tag = jsonDashKey // json:"-" would skip the field
	}
	b.byKey[key] = len(b.fields)
	b.fields = append(b.fields, reflect.StructField{
		Name: fmt.Sprintf("F%d", len(b.fields)),
		Type: reflect.PointerTo(typ),
		Tag:  reflect.StructTag(fmt.Sprintf("%s:%q", jsonTagName, tag)),
	})
	return nil
}

// decode matches keys like encoding/json: exact first, then
// case-insensitive; unknown keys are ignored.
func (s *shadowType) decode(body []byte) (reflect.Value, error) {
	v := reflect.New(s.typ)
	if err := json.Unmarshal(body, v.Interface()); err != nil {
		return reflect.Value{}, err
	}
	return v.Elem(), nil
}

// lookup returns the decoded value for key (the pointee of field
// s.byKey[key]) and whether it was present, i.e. the pointer is not nil.
// A JSON null leaves the pointer nil, so null counts as absent.
// v may be invalid (no body was decoded): then nothing is present.
func (s *shadowType) lookup(v reflect.Value, key string) (reflect.Value, bool) {
	i, ok := s.byKey[key]
	if !ok || !v.IsValid() {
		return reflect.Value{}, false
	}
	f := v.Field(i)
	if f.IsNil() {
		return reflect.Value{}, false
	}
	return f.Elem(), true
}
