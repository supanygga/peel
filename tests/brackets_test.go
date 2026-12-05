package tests

import (
	"strconv"
	"testing"

	"github.com/supanygga/peel"
)

// Node is a recursive type.
type Node struct {
	Name     string `json:"name"`
	Children []Node `json:"children"`
}

// Group has a slice of scalars inside a structured value.
type Group struct {
	Tags []string `json:"tags"`
}

type bracketFields struct {
	Items  []Item       `peel:"query=items"`
	ByID   map[int]Item `peel:"query=byId"`
	Tree   Node         `peel:"query=tree"`
	Groups []Group      `peel:"query=groups"`
}

func testDecodeBrackets(t *testing.T) {
	t.Parallel()

	type args struct {
		query string
	}
	type want struct {
		value bracketFields
		err   error
	}

	tests := []struct {
		name string
		args args
		want want
	}{
		// Values.
		{
			name: "slice of structs",
			args: args{query: "items[0][name]=pen&items[1][name]=cup&items[1][qty]=2"},
			want: want{value: bracketFields{Items: []Item{{Name: "pen"}, {Name: "cup", Qty: 2}}}},
		},
		{
			name: "map with converted keys",
			args: args{query: "byId[7][name]=pen&byId[9][qty]=1"},
			want: want{value: bracketFields{ByID: map[int]Item{7: {Name: "pen"}, 9: {Qty: 1}}}},
		},
		{
			name: "recursive type",
			args: args{query: "tree[name]=root&tree[children][0][children][0][name]=leaf"},
			want: want{value: bracketFields{Tree: Node{
				Name:     "root",
				Children: []Node{{Children: []Node{{Name: "leaf"}}}},
			}}},
		},
		{
			name: "unknown inner key is ignored",
			args: args{query: "items[0][color]=red"},
			want: want{value: bracketFields{Items: []Item{{}}}},
		},
		{
			name: "inner keys are case-sensitive",
			args: args{query: "items[0][Name]=pen"},
			want: want{value: bracketFields{Items: []Item{{}}}},
		},

		// Slices of scalars inside: three forms.
		{
			name: "inner slice as repeated key",
			args: args{query: "groups[0][tags]=a&groups[0][tags]=b"},
			want: want{value: bracketFields{Groups: []Group{{Tags: []string{"a", "b"}}}}},
		},
		{
			name: "inner slice with empty brackets",
			args: args{query: "groups[0][tags][]=a&groups[0][tags][]=b"},
			want: want{value: bracketFields{Groups: []Group{{Tags: []string{"a", "b"}}}}},
		},
		{
			name: "inner slice with indices",
			args: args{query: "groups[0][tags][1]=b&groups[0][tags][0]=a"},
			want: want{value: bracketFields{Groups: []Group{{Tags: []string{"a", "b"}}}}},
		},

		// Form errors.
		{
			name: "structured value without brackets",
			args: args{query: "items=x"},
			want: want{err: peel.ErrWrongForm},
		},
		{
			name: "structured value with empty brackets",
			args: args{query: "items[]=x"},
			want: want{err: peel.ErrWrongForm},
		},
		{
			name: "empty brackets in the middle",
			args: args{query: "items[][name]=x"},
			want: want{err: peel.ErrWrongForm},
		},
		{
			name: "leaf and branch at the same node",
			args: args{query: "items[0]=x&items[0][name]=y"},
			want: want{err: peel.ErrWrongForm},
		},
		{
			name: "single value with deeper brackets",
			args: args{query: "tree[name][x]=1"},
			want: want{err: peel.ErrWrongForm},
		},
		{
			name: "inner slice forms mixed",
			args: args{query: "groups[0][tags]=a&groups[0][tags][]=b"},
			want: want{err: peel.ErrWrongForm},
		},

		// Index and key errors.
		{
			name: "field name instead of slice index",
			args: args{query: "items[name]=x"},
			want: want{err: peel.ErrBadIndex},
		},
		{
			name: "slice index gap",
			args: args{query: "items[0][name]=a&items[2][name]=c"},
			want: want{err: peel.ErrBadIndex},
		},
		{
			name: "map keys collide after conversion",
			args: args{query: "byId[1][name]=a&byId[01][name]=b"},
			want: want{err: peel.ErrMultipleValues},
		},
		{
			name: "map key doesn't convert",
			args: args{query: "byId[x][name]=a"},
			want: want{err: strconv.ErrSyntax},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := decode[bracketFields](t, request{target: "/?" + tt.args.query})
			assertDecoded(t, got, err, tt.want.value, tt.want.err)
		})
	}
}
