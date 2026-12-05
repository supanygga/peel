package tests

import (
	"strconv"
	"testing"
	"time"

	"github.com/supanygga/peel"
)

// Label is a named string type without methods.
type Label string

// Timeout is based on time.Duration but isn't it: only time.Duration itself
// is parsed with time.ParseDuration, Timeout follows int64 rules.
type Timeout time.Duration

// kindFields covers the kinds the Query group doesn't.
type kindFields struct {
	B       bool    `peel:"query=b"`
	U8      uint8   `peel:"query=u8"`
	I8      int8    `peel:"query=i8"`
	U       uint    `peel:"query=u"`
	F32     float32 `peel:"query=f32"`
	F64     float64 `peel:"query=f64"`
	Raw     []byte  `peel:"query=raw"`
	Label   Label   `peel:"query=label"`
	PP      **int   `peel:"query=pp"`
	Timeout Timeout `peel:"query=timeout"`
}

func testDecodeKinds(t *testing.T) {
	t.Parallel()

	type args struct {
		query string
	}
	type want struct {
		value kindFields
		err   error
	}

	tests := []struct {
		name string
		args args
		want want
	}{
		// bool: strconv.ParseBool.
		{name: "bool 1", args: args{query: "b=1"}, want: want{value: kindFields{B: true}}},
		{name: "bool TRUE", args: args{query: "b=TRUE"}, want: want{value: kindFields{B: true}}},
		{name: "bool f", args: args{query: "b=f"}, want: want{value: kindFields{B: false}}},
		{name: "bool yes is not a bool", args: args{query: "b=yes"}, want: want{err: strconv.ErrSyntax}},

		// Sized integers: the kind's bit size.
		{name: "uint8 max", args: args{query: "u8=255"}, want: want{value: kindFields{U8: 255}}},
		{name: "uint8 overflow", args: args{query: "u8=256"}, want: want{err: strconv.ErrRange}},
		{name: "uint negative", args: args{query: "u=-1"}, want: want{err: strconv.ErrSyntax}},
		{name: "int8 min", args: args{query: "i8=-128"}, want: want{value: kindFields{I8: -128}}},
		{name: "int8 overflow", args: args{query: "i8=128"}, want: want{err: strconv.ErrRange}},
		{name: "integers are base 10 only", args: args{query: "u=0x10"}, want: want{err: strconv.ErrSyntax}},

		// Floats.
		{name: "float64", args: args{query: "f64=1.5"}, want: want{value: kindFields{F64: 1.5}}},
		{name: "float64 exponent", args: args{query: "f64=1e3"}, want: want{value: kindFields{F64: 1000}}},
		{name: "float32 overflow", args: args{query: "f32=3.5e38"}, want: want{err: strconv.ErrRange}},

		// []byte: raw bytes, one value.
		{name: "bytes are raw, not base64", args: args{query: "raw=aGk="}, want: want{value: kindFields{Raw: []byte("aGk=")}}},
		{name: "bytes are one value, not a slice", args: args{query: "raw=a&raw=b"}, want: want{err: peel.ErrMultipleValues}},

		// Named types and pointers.
		{name: "named string type", args: args{query: "label=x"}, want: want{value: kindFields{Label: "x"}}},
		{name: "pointer to pointer", args: args{query: "pp=5"}, want: want{value: kindFields{PP: new(new(5))}}},

		// A type based on time.Duration is an int64.
		{name: "duration-based type takes nanoseconds", args: args{query: "timeout=5000"}, want: want{value: kindFields{Timeout: 5000}}},
		{name: "duration-based type doesn't parse 5s", args: args{query: "timeout=5s"}, want: want{err: strconv.ErrSyntax}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := decode[kindFields](t, request{target: "/?" + tt.args.query})
			assertDecoded(t, got, err, tt.want.value, tt.want.err)
		})
	}
}
