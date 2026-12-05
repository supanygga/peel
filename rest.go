package peel

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"
)

// Collecting unknown keys into Rest.

// collectRest gathers query keys whose root matches no query entry of p, and
// top-level body keys that match no body entry of p. A map is nil when it has
// no keys, so Decode can skip setting an empty Rest.
func collectRest(p *plan, d *requestData) Rest {
	return Rest{
		Query: restQuery(p.keys(sourceQuery), d.query),
		Body:  restBody(p.keys(sourceBody), d.bodyRaw),
	}
}

// restQuery returns the keys of q whose root is not in known, values as sent.
func restQuery(known []string, q url.Values) url.Values {
	var rest url.Values
	for k, vs := range q {
		if slices.Contains(known, queryRoot(k)) {
			continue
		}
		if rest == nil {
			rest = url.Values{}
		}
		rest[k] = vs
	}
	return rest
}

// restBody returns the keys of raw that no body entry reads. Like
// encoding/json, a body key matches an entry case-insensitively.
func restBody(known []string, raw map[string]json.RawMessage) map[string]json.RawMessage {
	var rest map[string]json.RawMessage
	for k, v := range raw {
		if slices.ContainsFunc(known, func(s string) bool { return strings.EqualFold(s, k) }) {
			continue
		}
		if rest == nil {
			rest = map[string]json.RawMessage{}
		}
		rest[k] = v
	}
	return rest
}

func (p *plan) keys(src source) []string {
	var keys []string
	for _, fp := range p.fields {
		for _, e := range fp.entries {
			if e.src == src {
				keys = append(keys, e.key)
			}
		}
	}
	return keys
}
