package peel

import (
	"reflect"
	"strings"
	"unicode"
)

// JSON naming rules, shared by body fields and inner keys of bracket notation,
// the same as encoding/json: the json tag name, else the Go field name;
// json:"-" skips; an invalid tag name falls back to the Go field name;
// other options (omitempty, string, …) are ignored.

// json tag syntax.
const (
	jsonTagName  = "json"
	jsonSkip     = "-"  // the whole tag of a skipped field
	jsonOptSep   = ","  // between the name and options
	jsonDashKey  = "-," // the tag that names a key "-"
	jsonKeyPunct = "!#$%&()*+-./:;<=>?@[]^_{|}~ " // punctuation allowed in a key
)

// jsonName returns the JSON key for f and whether f is skipped (json:"-").
// json:"-," names the key "-", as in encoding/json.
func jsonName(f reflect.StructField) (name string, skip bool) {
	tag, ok := f.Tag.Lookup(jsonTagName)
	if !ok {
		return f.Name, false
	}
	if tag == jsonSkip {
		return "", true
	}
	if name := jsonTagKey(tag); validJSONKey(name) {
		return name, false
	}
	return f.Name, false
}

func jsonTagKey(tag string) string {
	name, _, _ := strings.Cut(tag, jsonOptSep)
	return name
}

// hasJSONTag reports whether f has a json tag other than json:"-".
// Such a field without a peel tag is read from the body. This includes
// json:",omitempty": the key is then the Go field name.
func hasJSONTag(f reflect.StructField) bool {
	tag, ok := f.Tag.Lookup(jsonTagName)
	return ok && tag != jsonSkip
}

// validJSONKey mirrors encoding/json's check of a tag name: non-empty,
// letters, digits and most punctuation; backslash and quotes are reserved.
func validJSONKey(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !unicode.IsLetter(c) && !unicode.IsDigit(c) && !strings.ContainsRune(jsonKeyPunct, c) {
			return false
		}
	}
	return true
}
