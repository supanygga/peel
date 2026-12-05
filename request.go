package peel

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
)

// Reading the request: every source is read once per Decode call
// (docs/diagrams/01-overview.md, block "Read sources once").

const (
	headerContentType = "Content-Type"
	mediaTypeJSON     = "application/json"
	mediaSuffixJSON   = "+json" // application/problem+json, application/vnd.x+json, …
)

// requestData is everything Decode needs from the request.
type requestData struct {
	query  url.Values    // parsed once, not once per field; nil if no field reads it
	header http.Header
	req    *http.Request // for r.PathValue, which ServeMux or chi fills when routing

	// shadow is plan.body; body is an instance of shadow.typ filled by
	// encoding/json. body is invalid when the plan has no body fields or the
	// body is empty.
	shadow *shadowType
	body   reflect.Value
	// bodyRaw holds top-level body keys; decoded only when T has a Rest field.
	bodyRaw map[string]json.RawMessage
}

// readRequest reads the sources that p actually needs.
// Errors wrap ErrInvalidRequest: a malformed query string, a body that can't
// be read or decoded, a non-JSON body when fields read the body.
func readRequest(r *http.Request, p *plan) (*requestData, error) {
	d := &requestData{header: r.Header, req: r, shadow: p.body}

	if p.rest != nil || p.uses(sourceQuery) {
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			return nil, fmt.Errorf("%w: query: %w", ErrInvalidRequest, err)
		}
		d.query = q
	}

	if err := d.readJSON(r, p); err != nil {
		return nil, fmt.Errorf("%w: body: %w", ErrInvalidRequest, err)
	}
	return d, nil
}

func (p *plan) uses(src source) bool {
	return slices.ContainsFunc(p.fields, func(fp fieldPlan) bool {
		return slices.ContainsFunc(fp.entries, func(e entry) bool { return e.src == src })
	})
}

// readJSON reads and decodes the body when the plan needs it.
//
// With body fields, a non-empty body must be JSON. With only a Rest field, a
// non-JSON body is left unread and Rest.Body stays nil.
func (d *requestData) readJSON(r *http.Request, p *plan) error {
	contentType := r.Header.Get(headerContentType)
	if p.body == nil && (p.rest == nil || !isJSON(contentType)) {
		return nil
	}

	body, err := readBody(r)
	if err != nil || body == nil {
		return err
	}
	if !isJSON(contentType) {
		return fmt.Errorf("content type %q is not JSON", contentType)
	}

	if p.body != nil {
		if d.body, err = p.body.decode(body); err != nil {
			return err
		}
	}
	if p.rest != nil {
		return json.Unmarshal(body, &d.bodyRaw)
	}
	return nil
}

// readBody reads the whole body into memory. It returns nil for an empty or
// whitespace-only body. The body is consumed and not restored.
func readBody(r *http.Request) ([]byte, error) {
	if r.Body == nil || r.Body == http.NoBody {
		return nil, nil
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, nil
	}
	return body, nil
}

// isJSON reports whether a Content-Type header value is JSON:
// application/json or any …+json type, with or without parameters.
func isJSON(contentType string) bool {
	mt, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	return mt == mediaTypeJSON || strings.HasSuffix(mt, mediaSuffixJSON)
}
