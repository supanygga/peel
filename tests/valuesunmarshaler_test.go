package tests

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/supanygga/peel"
)

var errEmptyItem = errors.New("empty item")

// CSV takes every value sent and splits each on commas:
// tags=a,b&tags=c → [a b c].
type CSV []string

func (c *CSV) UnmarshalValues(values ...string) error {
	for _, v := range values {
		for item := range strings.SplitSeq(v, ",") {
			if item == "" {
				return errEmptyItem
			}
			*c = append(*c, item)
		}
	}
	return nil
}

// Both implements both interfaces: UnmarshalValues must win.
type Both string

func (b *Both) UnmarshalValues(values ...string) error {
	*b = Both("values:" + strings.Join(values, "+"))
	return nil
}

func (b *Both) UnmarshalText(text []byte) error {
	*b = Both("text:" + string(text))
	return nil
}

type valuesFields struct {
	Tags   CSV            `peel:"query=tags"`
	Header CSV            `peel:"header=X-Tags"`
	Ptr    *CSV           `peel:"query=ptr"`
	Both   Both           `peel:"query=both"`
	Groups []CSV          `peel:"query=groups"` // slice of them: one value per element
	ByKey  map[string]CSV `peel:"query=byKey"`  // inside brackets: a leaf gets all its values
}

func testDecodeValuesUnmarshaler(t *testing.T) {
	t.Parallel()

	type args struct {
		query  string
		header http.Header
	}
	type want struct {
		value valuesFields
		err   error
	}

	tests := []struct {
		name string
		args args
		want want
	}{
		{
			name: "gets every value of the key",
			args: args{query: "tags=a,b&tags=c"},
			want: want{value: valuesFields{Tags: CSV{"a", "b", "c"}}},
		},
		{
			name: "gets every header line",
			args: args{header: http.Header{"X-Tags": {"a,b", "c"}}},
			want: want{value: valuesFields{Header: CSV{"a", "b", "c"}}},
		},
		{
			name: "pointer is allocated",
			args: args{query: "ptr=a"},
			want: want{value: valuesFields{Ptr: &CSV{"a"}}},
		},
		{
			name: "wins over TextUnmarshaler",
			args: args{query: "both=x&both=y"},
			want: want{value: valuesFields{Both: "values:x+y"}},
		},
		{
			name: "slice of them: each element gets one value",
			args: args{query: "groups=a,b&groups=c"},
			want: want{value: valuesFields{Groups: []CSV{{"a", "b"}, {"c"}}}},
		},
		{
			name: "slice of them with indices",
			args: args{query: "groups[1]=c&groups[0]=a,b"},
			want: want{value: valuesFields{Groups: []CSV{{"a", "b"}, {"c"}}}},
		},
		{
			name: "map value gets every value of its leaf",
			args: args{query: "byKey[k]=a&byKey[k]=b,c"},
			want: want{value: valuesFields{ByKey: map[string]CSV{"k": {"a", "b", "c"}}}},
		},
		{
			name: "its own error comes through",
			args: args{query: "tags=a,,b"},
			want: want{err: errEmptyItem},
		},
		{
			name: "it decides about empty values",
			args: args{query: "tags="},
			want: want{err: errEmptyItem},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := decode[valuesFields](t, request{target: "/?" + tt.args.query, header: tt.args.header})
			assertDecoded(t, got, err, tt.want.value, tt.want.err)
		})
	}
}

// Compile-time checks that the test types implement the interface.
var (
	_ peel.ValuesUnmarshaler = (*CSV)(nil)
	_ peel.ValuesUnmarshaler = (*Both)(nil)
)
