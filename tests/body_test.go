package tests

import (
	"cmp"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/supanygga/peel"
)

// bodyFields covers the JSON body: values are decoded by encoding/json, not
// by peel's converters.
type bodyFields struct {
	Note   string        `peel:"body=note|query=note"`
	Count  int           `json:"count"`
	Wait   time.Duration `json:"wait"` // nanoseconds, as encoding/json does
	Filter *Filter       `json:"filter"`
	Any    any           `json:"any"` // body-only fields may use any type encoding/json takes
	Rest   peel.Rest     `peel:"rest"`
}

func testDecodeBody(t *testing.T) {
	t.Parallel()

	type args struct {
		body        string
		contentType string // default application/json
		query       string
	}
	type want struct {
		value bodyFields
		err   error
	}

	tests := []struct {
		name string
		args args
		want want
	}{
		// Empty bodies.
		{
			name: "empty body: keys absent, no Content-Type check",
			args: args{body: "", contentType: "text/plain"},
			want: want{value: bodyFields{}},
		},
		{
			name: "whitespace-only body counts as empty",
			args: args{body: " \n\t "},
			want: want{value: bodyFields{}},
		},

		// Values.
		{
			name: "values of every kind",
			args: args{body: `{"note": "hi", "count": 2, "wait": 5000000000, "filter": {"status": ["open"]}}`},
			want: want{value: bodyFields{
				Note:   "hi",
				Count:  2,
				Wait:   5 * time.Second,
				Filter: &Filter{Status: []string{"open"}},
			}},
		},
		{
			name: "interface field takes any JSON",
			args: args{body: `{"any": {"k": [1, "x"]}}`},
			want: want{value: bodyFields{Any: map[string]any{"k": []any{float64(1), "x"}}}},
		},
		{
			name: "keys match case-insensitively, like encoding/json",
			args: args{body: `{"COUNT": 3}`},
			want: want{value: bodyFields{Count: 3}},
		},

		// Priority with other sources.
		{
			name: "body key present wins over query",
			args: args{body: `{"note": "b"}`, query: "note=q"},
			want: want{value: bodyFields{Note: "b"}},
		},
		{
			name: "null counts as absent, next source wins",
			args: args{body: `{"note": null}`, query: "note=q"},
			want: want{value: bodyFields{Note: "q"}},
		},

		// Rest.
		{
			name: "unknown keys go to Rest",
			args: args{body: `{"x": 1, "count": 2}`},
			want: want{value: bodyFields{
				Count: 2,
				Rest:  peel.Rest{Body: map[string]json.RawMessage{"x": json.RawMessage("1")}},
			}},
		},

		// Content-Type.
		{
			name: "+json media type",
			args: args{body: `{"count": 1}`, contentType: "application/problem+json"},
			want: want{value: bodyFields{Count: 1}},
		},
		{
			name: "parameters are allowed",
			args: args{body: `{"count": 1}`, contentType: "application/json; charset=utf-8"},
			want: want{value: bodyFields{Count: 1}},
		},
		{
			name: "not JSON with body fields",
			args: args{body: "count=1", contentType: "application/x-www-form-urlencoded"},
			want: want{err: peel.ErrInvalidRequest},
		},

		// Bad JSON.
		{
			name: "malformed JSON",
			args: args{body: `{"count": `},
			want: want{err: peel.ErrInvalidRequest},
		},
		{
			name: "wrong JSON type",
			args: args{body: `{"count": "x"}`},
			want: want{err: peel.ErrInvalidRequest},
		},
		{
			name: "body is not an object",
			args: args{body: `[1, 2]`},
			want: want{err: peel.ErrInvalidRequest},
		},
		{
			name: "duration in the body isn't parsed from a string",
			args: args{body: `{"wait": "5s"}`},
			want: want{err: peel.ErrInvalidRequest},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := decode[bodyFields](t, request{
				method: http.MethodPost,
				target: "/?" + tt.args.query,
				header: http.Header{"Content-Type": {cmp.Or(tt.args.contentType, "application/json")}},
				body:   tt.args.body,
			})
			assertDecoded(t, got, err, tt.want.value, tt.want.err)
		})
	}

	// These check the request after Decode, not the decoded value.
	t.Run("body is consumed", bodyIsConsumed)
	t.Run("rest-only struct leaves a non-JSON body unread", restOnlyLeavesNonJSONBodyUnread)
}

// bodyIsConsumed: with body fields the body is read and not restored.
func bodyIsConsumed(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"count": 1}`))
	req.Header.Set("Content-Type", "application/json")

	got, err := peel.Decode[bodyFields](req)
	require.NoError(t, err)
	assert.Equal(t, 1, got.Count)

	rest, err := io.ReadAll(req.Body)
	require.NoError(t, err)
	assert.Empty(t, rest, "the body must be consumed")
}

// restOnlyLeavesNonJSONBodyUnread: with only a Rest field, a non-JSON body
// isn't read at all.
func restOnlyLeavesNonJSONBodyUnread(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodPost, "/?x=1", strings.NewReader("a=1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	got, err := peel.Decode[struct {
		Rest peel.Rest `peel:"rest"`
	}](req)
	require.NoError(t, err)
	assert.Equal(t, url.Values{"x": {"1"}}, got.Rest.Query)
	assert.Nil(t, got.Rest.Body)

	rest, err := io.ReadAll(req.Body)
	require.NoError(t, err)
	assert.Equal(t, "a=1", string(rest), "the body must stay unread")
}
