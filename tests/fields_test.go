package tests

import (
	"net/http"
	"testing"
)

// Which fields are filled, and how embedding is walked: the rules shared
// with encoding/json.

// inner is unexported and embedded by value: its exported fields are
// flattened and settable, as in encoding/json.
type inner struct {
	X int `peel:"query=x"`
}

// hidden is unexported and embedded by pointer: reflect can't allocate it,
// so it's skipped, tags and all.
type hidden struct {
	H int `peel:"query=h"`
}

// JSONNamed is embedded with a json name: it's a body field, not flattened.
type JSONNamed struct {
	N int `json:"n"`
}

// Ignored is embedded with json:"-": skipped with everything in it.
type Ignored struct {
	I int `peel:"query=i"`
}

type selectionFields struct {
	Plain    int // no tag: never filled
	Skipped  int `json:"-"`
	BodyOnly int `json:"bodyOnly"`   // json tag only: body, never query
	Opt      int `json:",omitempty"` // json tag without a name: body key "Opt"
	Dash     int `json:"-,"`         // body key "-"
	inner
	*hidden
	JSONNamed `json:"named"`
	Ignored   `json:"-"`
}

func testDecodeFieldSelection(t *testing.T) {
	t.Parallel()

	type args struct {
		query string
		body  string
	}
	type want struct {
		value selectionFields
		err   error
	}

	tests := []struct {
		name string
		args args
		want want
	}{
		{
			name: "query keys never reach fields without a query entry",
			args: args{query: "Plain=1&Skipped=1&bodyOnly=1&Opt=1"},
			want: want{value: selectionFields{}},
		},
		{
			name: "body fills only json-tagged fields",
			args: args{body: `{"Plain": 1, "Skipped": 1, "bodyOnly": 2, "Opt": 3, "-": 4, "named": {"n": 5}}`},
			want: want{value: selectionFields{BodyOnly: 2, Opt: 3, Dash: 4, JSONNamed: JSONNamed{N: 5}}},
		},
		{
			name: "unexported embedded value is flattened",
			args: args{query: "x=1"},
			want: want{value: selectionFields{inner: inner{X: 1}}},
		},
		{
			name: "unexported embedded pointer is skipped",
			args: args{query: "h=1"},
			want: want{value: selectionFields{}},
		},
		{
			name: "embedded json:\"-\" is skipped",
			args: args{query: "i=1"},
			want: want{value: selectionFields{}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := decode[selectionFields](t, request{
				method: http.MethodPost,
				target: "/?" + tt.args.query,
				header: http.Header{"Content-Type": {"application/json"}},
				body:   tt.args.body,
			})
			assertDecoded(t, got, err, tt.want.value, tt.want.err)
		})
	}
}
