package tests

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/supanygga/peel"
)

// What goes into Rest together with other fields: unknown query roots as sent,
// unknown top-level body keys as raw JSON; nothing else.

type restFields struct {
	Page  int       `peel:"query=page"`
	Items []Item    `peel:"query=items"`
	Note  string    `peel:"body=note"`
	Rest  peel.Rest `peel:"rest"`
}

func testDecodeRest(t *testing.T) {
	t.Parallel()

	type args struct {
		query  string
		header http.Header
		body   string
	}
	type want struct {
		value restFields
		err   error
	}

	tests := []struct {
		name string
		args args
		want want
	}{
		{
			name: "nothing unknown: Rest stays zero",
			args: args{query: "page=1", body: `{"note": "n"}`},
			want: want{value: restFields{Page: 1, Note: "n"}},
		},

		// Query.
		{
			name: "unknown key",
			args: args{query: "debug=1"},
			want: want{value: restFields{Rest: peel.Rest{Query: url.Values{"debug": {"1"}}}}},
		},
		{
			name: "repeated unknown key keeps every value",
			args: args{query: "x=1&x=2"},
			want: want{value: restFields{Rest: peel.Rest{Query: url.Values{"x": {"1", "2"}}}}},
		},
		{
			name: "unknown bracket key is kept as sent",
			args: args{query: "sort[0][field]=name"},
			want: want{value: restFields{Rest: peel.Rest{Query: url.Values{"sort[0][field]": {"name"}}}}},
		},
		{
			name: "known root with unknown inner key is not Rest",
			args: args{query: "items[0][color]=red"},
			want: want{value: restFields{Items: []Item{{}}}},
		},
		{
			name: "query keys are case-sensitive",
			args: args{query: "Page=2"},
			want: want{value: restFields{Rest: peel.Rest{Query: url.Values{"Page": {"2"}}}}},
		},

		// Body.
		{
			name: "unknown body key as raw JSON",
			args: args{body: `{"x":{"y":[1,2]}}`},
			want: want{value: restFields{Rest: peel.Rest{Body: map[string]json.RawMessage{"x": json.RawMessage(`{"y":[1,2]}`)}}}},
		},
		{
			name: "body key that matches case-insensitively is known",
			args: args{body: `{"NOTE": "n"}`},
			want: want{value: restFields{Note: "n"}},
		},

		// Not collected.
		{
			name: "headers are never collected",
			args: args{header: http.Header{"X-Unknown": {"1"}}},
			want: want{value: restFields{}},
		},

		// Both.
		{
			name: "query and body together",
			args: args{query: "page=1&debug=1", body: `{"note": "n", "x": true}`},
			want: want{value: restFields{
				Page: 1,
				Note: "n",
				Rest: peel.Rest{
					Query: url.Values{"debug": {"1"}},
					Body:  map[string]json.RawMessage{"x": json.RawMessage("true")},
				},
			}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			header := http.Header{"Content-Type": {"application/json"}}
			for k, vs := range tt.args.header {
				header[k] = vs
			}

			got, err := decode[restFields](t, request{
				method: http.MethodPost,
				target: "/?" + tt.args.query,
				header: header,
				body:   tt.args.body,
			})
			assertDecoded(t, got, err, tt.want.value, tt.want.err)
		})
	}
}
