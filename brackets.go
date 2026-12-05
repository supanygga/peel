package peel

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Bracket notation, step 1: query keys → tree (docs/diagrams/05-brackets.md).
// Keys are matched by the root name from the tag only; nothing is inferred.

// node is one level of a bracket key: items → 0 → name.
type node struct {
	values   []string         // leaf: the values sent for this exact key
	children map[string]*node // branch: next segment → node
}

// form is how a slice of scalars was sent. Only one form per request.
// Unlike source and shape, form is only ever returned, never stored, so its
// zero value is a real answer ("absent") rather than "not set".
type form int

const (
	formAbsent   form = iota // root not present at all
	formRepeated             // tags=a&tags=b
	formEmpty                // tags[]=a&tags[]=b
	formIndexed              // tags[0]=a&tags[1]=b
)

const (
	bracketOpen  = '['
	bracketClose = ']'
	emptyIndex   = "[]" // tags[]=a
)

// splitKey splits "items[0][name]" into root "items" and segments ["0", "name"].
// A key without brackets has no segments.
// Errors: unclosed '[', '[' inside a segment, text between or after segments.
func splitKey(key string) (root string, segs []string, err error) {
	i := strings.IndexByte(key, bracketOpen)
	if i < 0 {
		return key, nil, nil
	}
	root, rest := key[:i], key[i:]

	for rest != "" {
		if rest[0] != bracketOpen {
			return "", nil, fmt.Errorf("%w: key %q: text after ']'", ErrWrongForm, key)
		}
		j := strings.IndexByte(rest, bracketClose)
		if j < 0 {
			return "", nil, fmt.Errorf("%w: key %q: unclosed '['", ErrWrongForm, key)
		}
		seg := rest[1:j]
		if strings.IndexByte(seg, bracketOpen) >= 0 {
			return "", nil, fmt.Errorf("%w: key %q: '[' inside brackets", ErrWrongForm, key)
		}
		segs = append(segs, seg)
		rest = rest[j+1:]
	}
	return root, segs, nil
}

// hasRoot reports whether q has root in any form: root, root[], root[…].
func hasRoot(q url.Values, root string) bool {
	prefix := root + string(bracketOpen)
	for k := range q {
		if k == root || strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

// scalarSliceValues collects a slice of scalars sent in one of the three forms
// and returns its values in order. Mixing forms is an error: url.Values loses
// the order between different keys.
func scalarSliceValues(q url.Values, root string) (values []string, f form, err error) {
	var found []form

	if v, ok := q[root]; ok {
		found, values = append(found, formRepeated), v
	}
	if v, ok := q[root+emptyIndex]; ok {
		found, values = append(found, formEmpty), v
	}
	indexed, err := indexedValues(q, root)
	if err != nil {
		return nil, formAbsent, err
	}
	if indexed != nil {
		found, values = append(found, formIndexed), indexed
	}

	switch len(found) {
	case 0:
		return nil, formAbsent, nil
	case 1:
		return values, found[0], nil
	}
	return nil, formAbsent, fmt.Errorf("%w: %s is sent in more than one form: %[2]s, %[2]s[] or %[2]s[i]", ErrWrongForm, root)
}

// indexedValues collects root[0], root[1], … into a slice; nil if there are
// none. The indices must be canonical and without gaps, and each sent once.
// The slice is as long as the number of keys, so memory is bounded by the
// request, not by the indices in it.
func indexedValues(q url.Values, root string) ([]string, error) {
	prefix := root + string(bracketOpen)
	byIndex := map[int]string{}

	for k, vs := range q {
		if !strings.HasPrefix(k, prefix) || k == root+emptyIndex {
			continue
		}
		i, err := scalarIndex(k)
		if err != nil {
			return nil, err
		}
		if len(vs) != 1 {
			return nil, fmt.Errorf("%w: key %q is sent %d times", ErrMultipleValues, k, len(vs))
		}
		byIndex[i] = vs[0]
	}

	if len(byIndex) == 0 {
		return nil, nil
	}
	values := make([]string, len(byIndex))
	for i, v := range byIndex {
		if i >= len(values) {
			return nil, fmt.Errorf("%w: %s: index %d leaves a gap", ErrBadIndex, root, i)
		}
		values[i] = v
	}
	return values, nil
}

func scalarIndex(key string) (int, error) {
	_, segs, err := splitKey(key)
	if err != nil {
		return 0, err
	}
	if len(segs) != 1 {
		return 0, fmt.Errorf("%w: key %q: a slice of scalars takes one index", ErrWrongForm, key)
	}
	i, ok := parseIndex(segs[0])
	if !ok {
		return 0, fmt.Errorf("%w: key %q: %q is not an index", ErrBadIndex, key, segs[0])
	}
	return i, nil
}

// parseIndex parses a canonical slice index: "0", "1", "42"; not "01", "+1",
// "-1" or "1e3".
func parseIndex(s string) (int, bool) {
	i, err := strconv.Atoi(s)
	if err != nil || i < 0 || strconv.Itoa(i) != s {
		return 0, false
	}
	return i, true
}

// buildTree collects every key under root into a tree.
//
// A trailing [] is dropped, so a slice of scalars inside a structured value
// takes the same three forms as at the top level: items[0][tags]=a,
// items[0][tags][]=a or items[0][tags][0]=a.
//
// Errors: plain root or root[] for a structured field, [] anywhere but at the
// end, one leaf sent as both k and k[], a node that is both a leaf and a branch.
func buildTree(q url.Values, root string) (*node, error) {
	tree := &node{}
	prefix := root + string(bracketOpen)

	for k, vs := range q {
		if k != root && !strings.HasPrefix(k, prefix) {
			continue
		}
		segs, err := treeSegs(k)
		if err != nil {
			return nil, err
		}
		if len(segs) == 0 {
			return nil, fmt.Errorf("%w: key %q: a structured value needs indices or field names, e.g. %s[0]", ErrWrongForm, k, root)
		}
		if err := tree.insert(k, segs, vs); err != nil {
			return nil, err
		}
	}
	return tree, nil
}

// treeSegs returns the segments of key with a trailing [] dropped.
func treeSegs(key string) ([]string, error) {
	_, segs, err := splitKey(key)
	if err != nil {
		return nil, err
	}
	if n := len(segs); n > 0 && segs[n-1] == "" {
		segs = segs[:n-1]
	}
	if slices.Contains(segs, "") {
		return nil, fmt.Errorf("%w: key %q: [] is allowed only at the end", ErrWrongForm, key)
	}
	return segs, nil
}

func (t *node) insert(key string, segs []string, values []string) error {
	for _, seg := range segs {
		if t.values != nil {
			return fmt.Errorf("%w: key %q: a value is also sent without the deeper brackets", ErrWrongForm, key)
		}
		if t.children == nil {
			t.children = map[string]*node{}
		}
		child := t.children[seg]
		if child == nil {
			child = &node{}
			t.children[seg] = child
		}
		t = child
	}

	switch {
	case t.children != nil:
		return fmt.Errorf("%w: key %q: a value is also sent with deeper brackets", ErrWrongForm, key)
	case t.values != nil:
		return fmt.Errorf("%w: key %q: sent both with and without a trailing []", ErrWrongForm, key)
	}
	t.values = values
	return nil
}

func queryRoot(key string) string {
	if i := strings.IndexByte(key, bracketOpen); i >= 0 {
		return key[:i]
	}
	return key
}
