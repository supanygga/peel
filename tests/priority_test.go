package tests

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/supanygga/peel"
)

// Which source wins when several are present: the first present entry in the
// tag, with no fallback after it.

type priorityFields struct {
	ID   int    `peel:"path=id|query=id|header=X-Id|body=id"`
	Name string `peel:"query=name|header=X-Name|body=name"`
}

func testDecodePriority(t *testing.T) {
	t.Parallel()

	type args struct {
		path   string // {id...}; "" counts as absent
		query  string
		header http.Header
		body   string
	}
	type want struct {
		value priorityFields
		err   error
	}

	tests := []struct {
		name string
		args args
		want want
	}{
		{
			name: "nothing sent",
			args: args{},
			want: want{value: priorityFields{}},
		},
		{
			name: "only the last source",
			args: args{body: `{"id": 4}`},
			want: want{value: priorityFields{ID: 4}},
		},
		{
			name: "header over body",
			args: args{header: http.Header{"X-Id": {"3"}}, body: `{"id": 4}`},
			want: want{value: priorityFields{ID: 3}},
		},
		{
			name: "query over header and body",
			args: args{query: "id=2", header: http.Header{"X-Id": {"3"}}, body: `{"id": 4}`},
			want: want{value: priorityFields{ID: 2}},
		},
		{
			name: "path over everything",
			args: args{path: "1", query: "id=2", header: http.Header{"X-Id": {"3"}}, body: `{"id": 4}`},
			want: want{value: priorityFields{ID: 1}},
		},

		// What counts as absent: the next source gets its turn.
		{
			name: "empty path value is absent",
			args: args{path: "", query: "id=2"},
			want: want{value: priorityFields{ID: 2}},
		},
		{
			name: "empty header is absent",
			args: args{header: http.Header{"X-Id": {""}}, body: `{"id": 4}`},
			want: want{value: priorityFields{ID: 4}},
		},
		{
			name: "body null is absent",
			args: args{body: `{"id": null}`},
			want: want{value: priorityFields{}},
		},

		// What counts as present: it wins, even when it's empty or wrong.
		{
			name: "empty query value is present for a string",
			args: args{query: "name=", header: http.Header{"X-Name": {"bob"}}},
			want: want{value: priorityFields{Name: ""}},
		},
		{
			name: "empty query value is present and invalid for an int: no fallback",
			args: args{query: "id=", header: http.Header{"X-Id": {"3"}}},
			want: want{err: strconv.ErrSyntax},
		},
		{
			name: "bad value in a higher source: no fallback",
			args: args{query: "id=abc", header: http.Header{"X-Id": {"3"}}},
			want: want{err: strconv.ErrSyntax},
		},
		{
			name: "two fields, each with its own winner",
			args: args{query: "id=2", header: http.Header{"X-Name": {"h"}}, body: `{"id": 4, "name": "b"}`},
			want: want{value: priorityFields{ID: 2, Name: "h"}},
		},

		// The body is decoded as a whole, before any field is filled.
		{
			name: "bad body fails even when a higher source has the value",
			args: args{query: "id=2", body: `{"id": "x"}`},
			want: want{err: peel.ErrInvalidRequest},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			header := http.Header{"Content-Type": {"application/json"}}
			for k, vs := range tt.args.header {
				header[k] = vs
			}

			got, err := decode[priorityFields](t, request{
				method:  http.MethodPost,
				pattern: "POST /{id...}",
				target:  "/" + tt.args.path + "?" + tt.args.query,
				header:  header,
				body:    tt.args.body,
			})
			assertDecoded(t, got, err, tt.want.value, tt.want.err)
		})
	}
}

// Several fields may read the same key: each gets the value.

type sharedKeyFields struct {
	A string `peel:"body=x"`
	B string `peel:"body=x"` // same body key and type: one shadow field serves both
	C string `peel:"query=q"`
	D string `peel:"query=q|body=x"`
}

func testDecodeSharedKeys(t *testing.T) {
	t.Parallel()

	type args struct {
		query string
		body  string
	}
	type want struct {
		value sharedKeyFields
		err   error
	}

	tests := []struct {
		name string
		args args
		want want
	}{
		{
			name: "only the body key",
			args: args{body: `{"x": "1"}`},
			want: want{value: sharedKeyFields{A: "1", B: "1", D: "1"}},
		},
		{
			name: "query key too: D takes it first",
			args: args{query: "q=2", body: `{"x": "1"}`},
			want: want{value: sharedKeyFields{A: "1", B: "1", C: "2", D: "2"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := decode[sharedKeyFields](t, request{
				method: http.MethodPost,
				target: "/?" + tt.args.query,
				header: http.Header{"Content-Type": {"application/json"}},
				body:   tt.args.body,
			})
			assertDecoded(t, got, err, tt.want.value, tt.want.err)
		})
	}
}
