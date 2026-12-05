package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type Paging struct {
	Page int `peel:"query=page"`
}

type Sorting struct {
	Sort string `peel:"query=sort"`
}

// withEmbedded flattens an embedded pointer and an embedded value.
type withEmbedded struct {
	*Paging
	Sorting
	Name string `peel:"query=name"`
}

func testDecodeEmbedded(t *testing.T) {
	t.Parallel()

	type args struct {
		query string
	}
	type want struct {
		value withEmbedded
		err   error
	}

	tests := []struct {
		name string
		args args
		want want
	}{
		{
			name: "nothing for embedded pointer: stays nil",
			args: args{query: "name=x"},
			want: want{value: withEmbedded{Name: "x"}},
		},
		{
			name: "field of embedded pointer: allocated",
			args: args{query: "page=2"},
			want: want{value: withEmbedded{Paging: &Paging{Page: 2}}},
		},
		{
			name: "field of embedded value",
			args: args{query: "sort=asc"},
			want: want{value: withEmbedded{Sorting: Sorting{Sort: "asc"}}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := decode[withEmbedded](t, request{target: "/?" + tt.args.query})
			assertDecoded(t, got, err, tt.want.value, tt.want.err)
		})
	}

	// A single case with its own type, so not a table row.
	t.Run("embedding cycle", embeddingCycle)
}

// CycleA and CycleB embed each other through pointers. The walk must stop
// at a type already on its path instead of recursing forever.
type CycleA struct {
	*CycleB
	A int `peel:"query=a"`
}

type CycleB struct {
	*CycleA
	B int `peel:"query=b"`
}

func embeddingCycle(t *testing.T) {
	t.Parallel()

	got, err := decode[CycleA](t, request{target: "/?a=1&b=2"})
	require.NoError(t, err)
	assert.Equal(t, CycleA{A: 1, CycleB: &CycleB{B: 2}}, got)
}
