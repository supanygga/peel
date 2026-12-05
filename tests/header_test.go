package tests

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/supanygga/peel"
)

// headerFields covers what is specific to headers; conversion is covered by
// the Query group.
type headerFields struct {
	ID    string   `peel:"header=X-Request-ID"`
	Lower string   `peel:"header=x-lower"` // tag key in lower case
	Page  int      `peel:"header=X-Page"`
	Tags  []string `peel:"header=X-Tag"`
}

func testDecodeHeader(t *testing.T) {
	t.Parallel()

	type args struct {
		header http.Header
	}
	type want struct {
		value headerFields
		err   error
	}

	tests := []struct {
		name string
		args args
		want want
	}{
		{
			name: "absent headers leave zero values",
			args: args{header: nil},
			want: want{value: headerFields{}},
		},
		{
			name: "single value",
			args: args{header: http.Header{"X-Request-ID": {"req-1"}}},
			want: want{value: headerFields{ID: "req-1"}},
		},
		{
			name: "tag key matches case-insensitively",
			args: args{header: http.Header{"X-Lower": {"v"}}},
			want: want{value: headerFields{Lower: "v"}},
		},
		{
			name: "empty value counts as absent",
			args: args{header: http.Header{"X-Page": {""}}},
			want: want{value: headerFields{}},
		},
		{
			name: "each line is one slice element",
			args: args{header: http.Header{"X-Tag": {"a", "b"}}},
			want: want{value: headerFields{Tags: []string{"a", "b"}}},
		},
		{
			name: "commas are not split",
			args: args{header: http.Header{"X-Tag": {"a,b"}}},
			want: want{value: headerFields{Tags: []string{"a,b"}}},
		},
		{
			name: "empty lines are dropped",
			args: args{header: http.Header{"X-Tag": {"", "a", ""}}},
			want: want{value: headerFields{Tags: []string{"a"}}},
		},
		{
			name: "several lines for a single value",
			args: args{header: http.Header{"X-Page": {"1", "2"}}},
			want: want{err: peel.ErrMultipleValues},
		},
		{
			name: "conversion error",
			args: args{header: http.Header{"X-Page": {"abc"}}},
			want: want{err: strconv.ErrSyntax},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := decode[headerFields](t, request{target: "/", header: tt.args.header})
			assertDecoded(t, got, err, tt.want.value, tt.want.err)
		})
	}
}
