package peel

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Parsing of the `peel` struct tag.
//
//	peel:"query=page|header=X-Page|body=page"  → three entries, in priority order
//	peel:"rest"                                → the Rest catch-all

// Tag syntax.
const (
	tagName     = "peel" // the struct tag key read by the library
	tagRest     = "rest" // the whole tag of a Rest field
	tagEntrySep = "|"    // between entries
	tagKeySep   = "="    // between source and key
)

// source is where a value can come from. Its value is the name used in tags,
// so it prints as is with %s.
type source string

const (
	sourceInvalid source = ""       // zero value: not set
	sourcePath    source = "path"
	sourceQuery   source = "query"
	sourceHeader  source = "header"
	sourceBody    source = "body"
)

// parseSource maps a tag source name to a source; sourceInvalid if unknown.
func parseSource(name string) source {
	switch s := source(name); s {
	case sourcePath, sourceQuery, sourceHeader, sourceBody:
		return s
	}
	return sourceInvalid
}

// entry is one "source=key" pair from a tag.
type entry struct {
	src source
	key string
}

// fieldTag is the parsed form of one field's `peel` tag.
type fieldTag struct {
	entries []entry // in priority order
	rest    bool    // peel:"rest"
}

// parseTag parses the value of a `peel` tag. Spaces around parts are trimmed.
// Errors: empty tag, a bad entry, the same entry twice, "rest" mixed with
// other entries. Errors are not prefixed; buildPlan adds the field name.
func parseTag(tag string) (fieldTag, error) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return fieldTag{}, errors.New("empty peel tag")
	}

	var ft fieldTag
	for part := range strings.SplitSeq(tag, tagEntrySep) {
		part = strings.TrimSpace(part)
		if part == tagRest {
			ft.rest = true
			continue
		}
		e, err := parseEntry(part)
		if err != nil {
			return fieldTag{}, err
		}
		if slices.Contains(ft.entries, e) {
			return fieldTag{}, fmt.Errorf("peel tag part %q: repeated", part)
		}
		ft.entries = append(ft.entries, e)
	}

	if ft.rest && len(ft.entries) > 0 {
		return fieldTag{}, fmt.Errorf("peel tag %q can't be combined with sources", tagRest)
	}
	return ft, nil
}

// parseEntry parses one "source=key" part.
// Errors: no "=", unknown source, empty key.
func parseEntry(part string) (entry, error) {
	name, key, ok := strings.Cut(part, tagKeySep)
	if !ok {
		return entry{}, fmt.Errorf("peel tag part %q: want source%skey", part, tagKeySep)
	}
	name, key = strings.TrimSpace(name), strings.TrimSpace(key)

	src := parseSource(name)
	if src == sourceInvalid {
		return entry{}, fmt.Errorf("peel tag part %q: unknown source %q", part, name)
	}
	if key == "" {
		return entry{}, fmt.Errorf("peel tag part %q: empty key", part)
	}
	return entry{src: src, key: key}, nil
}
