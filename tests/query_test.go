package tests

import (
	"strconv"
	"testing"
	"time"

	"github.com/supanygga/peel"
)

// queryFields has one field per kind of value. This table also covers
// conversion for every string source: header and path use the same
// converters, so their tables only test what is specific to them.
type queryFields struct {
	Page    int           `peel:"query=page"`
	Name    string        `peel:"query=name"`
	User    UserID        `peel:"query=user"`
	Limit   *int          `peel:"query=limit"`
	Timeout time.Duration `peel:"query=timeout"`
	Tags    []string      `peel:"query=tags"`
}

func testDecodeQuery(t *testing.T) {
	t.Parallel()

	type args struct {
		query string // without the leading "?"
	}
	type want struct {
		value queryFields
		err   error // checked with ErrorIs; nil means no error
	}

	tests := []struct {
		name string
		args args
		want want
	}{
		// Single values.
		{
			name: "absent keys leave zero values",
			args: args{query: ""},
			want: want{value: queryFields{}},
		},
		{
			name: "int",
			args: args{query: "page=2"},
			want: want{value: queryFields{Page: 2}},
		},
		{
			name: "string",
			args: args{query: "name=bob"},
			want: want{value: queryFields{Name: "bob"}},
		},
		{
			name: "empty string is present and valid",
			args: args{query: "name="},
			want: want{value: queryFields{Name: ""}},
		},
		{
			name: "named int type without methods",
			args: args{query: "user=42"},
			want: want{value: queryFields{User: 42}},
		},
		{
			name: "pointer is allocated when present",
			args: args{query: "limit=10"},
			want: want{value: queryFields{Limit: new(10)}},
		},
		{
			name: "duration uses time.ParseDuration",
			args: args{query: "timeout=1m30s"},
			want: want{value: queryFields{Timeout: 90 * time.Second}},
		},

		// Slices of scalars: three forms.
		{
			name: "slice as repeated key",
			args: args{query: "tags=a&tags=b"},
			want: want{value: queryFields{Tags: []string{"a", "b"}}},
		},
		{
			name: "slice with empty brackets",
			args: args{query: "tags[]=a&tags[]=b"},
			want: want{value: queryFields{Tags: []string{"a", "b"}}},
		},
		{
			name: "slice with indices, any order",
			args: args{query: "tags[1]=b&tags[0]=a"},
			want: want{value: queryFields{Tags: []string{"a", "b"}}},
		},

		// Conversion errors.
		{
			name: "empty value for int",
			args: args{query: "page="},
			want: want{err: strconv.ErrSyntax},
		},
		{
			name: "not a number",
			args: args{query: "page=abc"},
			want: want{err: strconv.ErrSyntax},
		},
		{
			name: "int overflow",
			args: args{query: "page=99999999999999999999"},
			want: want{err: strconv.ErrRange},
		},

		// Form errors.
		{
			name: "single value sent twice",
			args: args{query: "page=1&page=2"},
			want: want{err: peel.ErrMultipleValues},
		},
		{
			name: "single value with brackets",
			args: args{query: "page[0]=1"},
			want: want{err: peel.ErrWrongForm},
		},
		{
			name: "slice forms mixed",
			args: args{query: "tags=a&tags[0]=b"},
			want: want{err: peel.ErrWrongForm},
		},
		{
			name: "slice index sent twice",
			args: args{query: "tags[0]=a&tags[0]=b"},
			want: want{err: peel.ErrMultipleValues},
		},
		{
			name: "slice index gap",
			args: args{query: "tags[0]=a&tags[2]=c"},
			want: want{err: peel.ErrBadIndex},
		},
		{
			name: "slice index not canonical",
			args: args{query: "tags[01]=a"},
			want: want{err: peel.ErrBadIndex},
		},
		{
			name: "slice index negative",
			args: args{query: "tags[-1]=a"},
			want: want{err: peel.ErrBadIndex},
		},
		{
			name: "slice index with plus sign",
			args: args{query: "tags[+0]=a"},
			want: want{err: peel.ErrBadIndex},
		},
		{
			name: "huge index is a gap, nothing is allocated for it",
			args: args{query: "tags[1000000000]=a"},
			want: want{err: peel.ErrBadIndex},
		},
		{
			name: "slice of scalars takes one index",
			args: args{query: "tags[0][1]=a"},
			want: want{err: peel.ErrWrongForm},
		},
		{
			name: "unclosed bracket",
			args: args{query: "tags[0=a"},
			want: want{err: peel.ErrWrongForm},
		},

		// Query string syntax.
		{
			name: "malformed escape",
			args: args{query: "page=%zz"},
			want: want{err: peel.ErrInvalidRequest},
		},
		{
			name: "semicolon separator",
			args: args{query: "page=1;name=x"},
			want: want{err: peel.ErrInvalidRequest},
		},
		{
			name: "escaped brackets work like plain ones",
			args: args{query: "tags%5B1%5D=b&tags%5B0%5D=a"},
			want: want{value: queryFields{Tags: []string{"a", "b"}}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := decode[queryFields](t, request{target: "/?" + tt.args.query})
			assertDecoded(t, got, err, tt.want.value, tt.want.err)
		})
	}
}
