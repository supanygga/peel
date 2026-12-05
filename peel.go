package peel

import (
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
)

// Decode returns a new T filled from r, as its struct tags say. T must be a
// struct type; see the package documentation for the rules.
//
// On error Decode returns the zero T and an error that matches either
// [ErrInvalidType] (T is wrong) or [ErrInvalidRequest] (r doesn't fit T).
// If T reads the body, Decode consumes it.
//
// Decode is safe for concurrent use. It analyses T on every call; nothing is
// cached.
func Decode[T any](r *http.Request) (T, error) {
	// Flow (see docs/diagrams/01-overview.md):
	//  1. buildPlan: analyse T into a per-field plan; type mistakes fail here.
	//  2. readRequest: read every source once (query, headers, path, body).
	//  3. fillField for each planned field: first present source wins.
	//  4. collectRest if T has a Rest field.
	var zero T

	p, err := buildPlan(reflect.TypeFor[T]())
	if err != nil {
		return zero, err
	}

	d, err := readRequest(r, p)
	if err != nil {
		return zero, err
	}

	var out T
	v := reflect.ValueOf(&out).Elem()

	for _, fp := range p.fields {
		// The field is fetched lazily: only a source that actually has a value
		// calls field(), so nil embedded pointers stay nil when nothing is set.
		field := func() reflect.Value { return fieldByIndex(v, fp.index) }
		if err := fillField(field, &fp, d); err != nil {
			return zero, err
		}
	}

	if p.rest != nil {
		// collectRest returns nil maps when there is nothing unknown; then the
		// Rest field (and any embedded pointer around it) is left untouched.
		if rest := collectRest(p, d); rest.Query != nil || rest.Body != nil {
			fieldByIndex(v, p.rest).Set(reflect.ValueOf(rest))
		}
	}

	return out, nil
}

// fieldByIndex returns the field of v at the given index path, allocating
// nil embedded pointer structs on the way. Unlike reflect.Value.FieldByIndex
// it never panics on a nil embedded pointer. Call it only when a value is
// about to be set, so embedded pointers aren't allocated for nothing.
//
// The plan only contains paths through exported or settable embedded fields,
// so every step here can be set.
func fieldByIndex(v reflect.Value, index []int) reflect.Value {
	for i, x := range index {
		if i > 0 && v.Kind() == reflect.Pointer {
			if v.IsNil() {
				v.Set(reflect.New(v.Type().Elem()))
			}
			v = v.Elem()
		}
		v = v.Field(x)
	}
	return v
}

// Rest holds the keys of a request that no field reads. To get them, add one
// field of type Rest tagged peel:"rest"; without it they are ignored:
//
//	type Params struct {
//		Page int       `peel:"query=page"`
//		Rest peel.Rest `peel:"rest"`
//	}
//
// Headers, path params and unknown keys inside structured values are not
// collected. When nothing is unknown, the field keeps its zero value.
type Rest struct {
	// Query holds unknown query keys exactly as sent, brackets included,
	// e.g. "debug" or "sort[0][field]". Nil if there are none.
	Query url.Values
	// Body holds unknown top-level keys of a JSON body as raw JSON.
	// Nil if there are none.
	Body map[string]json.RawMessage
}

// ValuesUnmarshaler is implemented by types that parse themselves from path,
// query or header values. Decode checks for it before
// [encoding.TextUnmarshaler] and the built-in kinds, usually on a pointer
// receiver.
//
// Unlike UnmarshalText, UnmarshalValues gets every value sent for the key,
// e.g. both values of ?ids=1&ids=2, or every line of a header. It is always
// called with at least one value and must not modify them.
type ValuesUnmarshaler interface {
	UnmarshalValues(values ...string) error
}