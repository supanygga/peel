package tests

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/supanygga/peel"
)

// Fuzz tests feed Decode client input it was never written for. They don't
// know the right result, so they check what must hold for any input:
//
//   - no panic
//   - for a valid struct, every error is the client's: ErrInvalidRequest,
//     never ErrInvalidType
//   - the same request decodes the same way twice
//   - slices and maps are never longer than the number of keys sent
//   - Rest never holds a key that a field reads
//
// The seeds run with go test. To fuzz:
//
//	go test ./tests -run=^$ -fuzz=FuzzQuery -fuzztime=1m
//	go test ./tests -run=^$ -fuzz=FuzzBody -fuzztime=1m

// PageLimit is embedded by pointer, to fuzz allocation of embedded structs.
// Exported: like encoding/json, peel skips an embedded pointer to an
// unexported type, since reflect can't allocate it.
type PageLimit struct {
	Limit uint8 `peel:"query=limit"`
}

// fuzzItem nests a slice and a pointer to a struct inside brackets.
type fuzzItem struct {
	Name string   `json:"name"`
	Tags []string `json:"tags"`
	Sub  *Item    `json:"sub"`
}

// fuzzQuery has a field of every shape the query can fill. No floats: NaN
// isn't equal to itself, which would break the determinism check.
type fuzzQuery struct {
	*PageLimit
	ID    uuid.UUID           `peel:"query=id"`
	User   *UserID             `peel:"query=user"`
	Wait   time.Duration       `peel:"query=wait"`
	On     bool                `peel:"query=on"`
	Tags   []string            `peel:"query=tags"`
	Nums   []int8              `peel:"query=nums"`
	Items  []fuzzItem          `peel:"query=items"`
	Filter map[string][]string `peel:"query=filter"`
	ByID   map[int]Item        `peel:"query=by_id"`
	Rest   peel.Rest           `peel:"rest"`
}

// fuzzQueryKeys are the query keys fuzzQuery reads.
var fuzzQueryKeys = []string{"limit", "id", "user", "wait", "on", "tags", "nums", "items", "filter", "by_id"}

// fuzzBody has body fields of several shapes, one shared with the query.
type fuzzBody struct {
	Page  int           `peel:"query=page|body=page"`
	Name  *string       `json:"name"`
	Items []fuzzItem    `json:"items"`
	Wait  time.Duration `json:"wait"`
	ID    uuid.UUID     `json:"id"`
	Rest  peel.Rest     `peel:"rest"`
}

// fuzzBodyKeys are the body keys fuzzBody reads.
var fuzzBodyKeys = []string{"page", "name", "items", "wait", "id"}

func FuzzQuery(f *testing.F) {
	for _, seed := range []string{
		"",
		"limit=10&limit=",
		"limit=300",
		"id=6f1c2a3e-4b5d-4e6f-8a7b-9c0d1e2f3a4b&user=42&wait=1h30m&on=true",
		"tags=a&tags=b",
		"tags[]=a&tags[]=b",
		"tags[0]=a&tags[1]=b",
		"tags=a&tags[]=b",
		"nums[0]=1&nums[1]=-128&nums[2]=128",
		"nums[99999999999999999999]=1",
		"nums[1]=1",
		"nums[01]=1",
		"items[0][name]=pen&items[0][tags][]=a&items[0][sub][name]=ink",
		"items[0][tags][0]=a&items[0][tags][1]=b",
		"items[0]=x",
		"items[][name]=x",
		"items[0]]=x",
		"items[0][name][x]=y",
		"filter[color]=red&filter[color]=blue&filter[size][]=M",
		"by_id[42][name]=pen&by_id[042][name]=cup",
		"unknown=1&unknown[a]=2",
		"a[[[=1&]]]=2&[]=3",
		"%zz=1",
		"items%5B0%5D%5Bname%5D=pen",
	} {
		f.Add(seed)
	}

	newReq := func(rawQuery string) func() *http.Request {
		return func() *http.Request { return rawRequest(rawQuery, "", "") }
	}
	_, err := peel.Decode[fuzzQuery](newReq("")())
	require.NoError(f, err, "the fuzz struct itself must be valid")

	f.Fuzz(func(t *testing.T, rawQuery string) {
		got, err := fuzzDecode[fuzzQuery](t, newReq(rawQuery))
		if err != nil {
			return
		}

		keys := strings.Count(rawQuery, "&") + 1
		assert.LessOrEqual(t, len(got.Tags), keys)
		assert.LessOrEqual(t, len(got.Nums), keys)
		assert.LessOrEqual(t, len(got.Items), keys)
		assert.LessOrEqual(t, len(got.Filter), keys)
		assert.LessOrEqual(t, len(got.ByID), keys)

		for key := range got.Rest.Query {
			root, _, _ := strings.Cut(key, "[")
			assert.NotContains(t, fuzzQueryKeys, root, "Rest.Query has %q, which a field reads", key)
		}
	})
}

func FuzzBody(f *testing.F) {
	const jsonType = "application/json"
	for _, seed := range []struct{ contentType, body string }{
		{jsonType, ""},
		{jsonType, "   "},
		{jsonType, `{}`},
		{jsonType, `null`},
		{jsonType, `[]`},
		{jsonType, `{"page": 2, "name": "pen", "wait": 1000, "id": "6f1c2a3e-4b5d-4e6f-8a7b-9c0d1e2f3a4b"}`},
		{jsonType, `{"page": null, "name": null}`},
		{jsonType, `{"PAGE": 2, "Name": "x", "extra": {"a": [1, 2]}}`},
		{jsonType, `{"items": [{"name": "pen", "tags": ["a"], "sub": {"name": "ink", "qty": 1}}]}`},
		{jsonType, `{"page": "2"}`},
		{jsonType, `{"page": 1e400}`},
		{jsonType, `{"id": "not a uuid"}`},
		{jsonType, `{"page": 1, "page": 2}`},
		{jsonType, `{"a": 1`},
		{jsonType, `{} {}`},
		{"application/problem+json; charset=utf-8", `{"name": "x"}`},
		{"text/plain", `{"name": "x"}`},
		{"application/json; charset", `{}`},
		{"", `{"name": "x"}`},
	} {
		f.Add(seed.contentType, seed.body)
	}

	newReq := func(contentType, body string) func() *http.Request {
		return func() *http.Request { return rawRequest("", contentType, body) }
	}
	_, err := peel.Decode[fuzzBody](newReq(jsonType, "")())
	require.NoError(f, err, "the fuzz struct itself must be valid")

	f.Fuzz(func(t *testing.T, contentType, body string) {
		got, err := fuzzDecode[fuzzBody](t, newReq(contentType, body))
		if err != nil {
			return
		}

		for key := range got.Rest.Body {
			for _, known := range fuzzBodyKeys {
				assert.False(t, strings.EqualFold(key, known), "Rest.Body has %q, which a field reads", key)
			}
		}
	})
}

// rawRequest builds a request by hand: httptest.NewRequest panics on a URL
// it can't parse, and fuzzed queries are often like that.
func rawRequest(rawQuery, contentType, body string) *http.Request {
	r := &http.Request{
		Method: http.MethodPost,
		URL:    &url.URL{Path: "/", RawQuery: rawQuery},
		Header: http.Header{},
		Body:   io.NopCloser(strings.NewReader(body)),
	}
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	return r
}

// fuzzDecode decodes two copies of the same request and checks what must
// hold for any input: errors are the client's, and the result is the same
// both times.
func fuzzDecode[T any](t *testing.T, newReq func() *http.Request) (T, error) {
	t.Helper()

	got, err := peel.Decode[T](newReq())
	again, errAgain := peel.Decode[T](newReq())

	if err != nil {
		require.ErrorIs(t, err, peel.ErrInvalidRequest, "with a valid struct, every error is the client's")
		require.NotErrorIs(t, err, peel.ErrInvalidType)
		require.Error(t, errAgain, "the same request must fail again")
		return got, err
	}
	require.NoError(t, errAgain, "the same request must succeed again")
	require.Equal(t, got, again, "the same request must decode the same way")
	return got, nil
}
