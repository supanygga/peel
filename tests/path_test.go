package tests

import (
	"strconv"
	"testing"
)

// pathFields covers what is specific to path params; conversion is covered by
// the Query group.
type pathFields struct {
	ID   UserID   `peel:"path=id"`
	Tags []string `peel:"path=tags"`
	Page int      `peel:"path=page|query=page"` // empty path value → query
}

func testDecodePath(t *testing.T) {
	t.Parallel()

	type args struct {
		pattern string
		target  string
	}
	type want struct {
		value pathFields
		err   error
	}

	tests := []struct {
		name string
		args args
		want want
	}{
		{
			name: "param",
			args: args{pattern: "/users/{id}", target: "/users/42"},
			want: want{value: pathFields{ID: 42}},
		},
		{
			name: "param is unescaped",
			args: args{pattern: "/users/{id}", target: "/users/%34%32"},
			want: want{value: pathFields{ID: 42}},
		},
		{
			name: "param not in the route stays absent",
			args: args{pattern: "/users", target: "/users"},
			want: want{value: pathFields{}},
		},
		{
			name: "slice gets one element, commas are not split",
			args: args{pattern: "/tags/{tags}", target: "/tags/a,b"},
			want: want{value: pathFields{Tags: []string{"a,b"}}},
		},
		{
			name: "empty param counts as absent, next source wins",
			args: args{pattern: "/p/{page...}", target: "/p/?page=3"},
			want: want{value: pathFields{Page: 3}},
		},
		{
			name: "non-empty param wins over query",
			args: args{pattern: "/p/{page...}", target: "/p/5?page=3"},
			want: want{value: pathFields{Page: 5}},
		},
		{
			name: "conversion error",
			args: args{pattern: "/users/{id}", target: "/users/abc"},
			want: want{err: strconv.ErrSyntax},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := decode[pathFields](t, request{pattern: tt.args.pattern, target: tt.args.target})
			assertDecoded(t, got, err, tt.want.value, tt.want.err)
		})
	}
}
