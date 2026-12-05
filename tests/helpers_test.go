// Package tests holds black-box tests of peel: they use only the public API.
//
// Most tests are tables: when every case is checked the same way, it's a row,
// however complex its data. Separate tests are for checks that aren't about
// the decoded value, e.g. the state of the request after Decode.
package tests

import (
	"cmp"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/supanygga/peel"
)

// UserID is a named type with no methods: it must work by its Kind.
type UserID int64

// Item is a simple struct for bracket notation and the body.
type Item struct {
	Name string `json:"name"`
	Qty  int    `json:"qty"`
}

// Filter is a struct read from the body.
type Filter struct {
	Status []string `json:"status"`
}

// request describes a test request. Zero fields get defaults.
type request struct {
	method  string      // default GET
	pattern string      // ServeMux pattern; default "/" (matches any path)
	target  string      // path and query, e.g. "/?page=2"
	header  http.Header // every value is added, so a key can have several lines
	body    string
}

// decode builds the request, routes it through http.ServeMux so r.PathValue
// works as with chi, and returns what peel.Decode[T] returned.
func decode[T any](t *testing.T, r request) (T, error) {
	t.Helper()

	req := httptest.NewRequest(cmp.Or(r.method, http.MethodGet), r.target, strings.NewReader(r.body))
	for k, vs := range r.header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}

	var (
		got    T
		err    error
		called bool
	)
	mux := http.NewServeMux()
	mux.HandleFunc(cmp.Or(r.pattern, "/"), func(w http.ResponseWriter, req *http.Request) {
		called = true
		got, err = peel.Decode[T](req)
	})
	mux.ServeHTTP(httptest.NewRecorder(), req)

	require.True(t, called, "pattern %q doesn't match %s %s", r.pattern, req.Method, r.target)
	return got, err
}

// assertDecoded is the common check of a request table row: with wantErr,
// err must match it and ErrInvalidRequest; otherwise there's no error and
// got equals want.
func assertDecoded[T any](t *testing.T, got T, err error, want T, wantErr error) {
	t.Helper()

	if wantErr != nil {
		require.ErrorIs(t, err, wantErr)
		require.ErrorIs(t, err, peel.ErrInvalidRequest, "a request error must match ErrInvalidRequest")
		return
	}
	require.NoError(t, err)
	assert.Equal(t, want, got)
}
