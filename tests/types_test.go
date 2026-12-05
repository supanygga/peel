package tests

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/supanygga/peel"
)

// Types with a mistake in them: Decode must fail with ErrInvalidType,
// whatever the request.
type (
	notStructType int

	unknownSource struct {
		F int `peel:"cookie=f"`
	}
	emptyKey struct {
		F int `peel:"query="`
	}
	entryWithoutKey struct {
		F int `peel:"query"`
	}
	repeatedEntry struct {
		F int `peel:"query=f|query=f"`
	}
	restWithSources struct {
		R peel.Rest `peel:"rest|query=r"`
	}
	restWrongType struct {
		R map[string]string `peel:"rest"`
	}
	twoRests struct {
		A peel.Rest `peel:"rest"`
		B peel.Rest `peel:"rest"`
	}
	unexportedTagged struct {
		f int `peel:"query=f"`
	}
	unsupportedType struct {
		F chan int `peel:"query=f"`
	}
	structuredFromHeader struct {
		F Item `peel:"header=X-F"`
	}
	structuredFromPath struct {
		F []Item `peel:"path=f"`
	}
	peelTagInsideNested struct {
		F struct {
			X int `peel:"query=x"`
		} `peel:"query=f"`
	}
	duplicateInnerKey struct {
		F struct {
			A int `json:"k"`
			B int `json:"k"`
		} `peel:"query=f"`
	}
	unsupportedMapKey struct {
		F map[Item]int `peel:"query=f"`
	}
	bodyKeyTwoTypes struct {
		A int    `peel:"body=x"`
		B string `peel:"body=x"`
	}
	invalidBodyKey struct {
		F int `peel:"body=a\"b"`
	}
)

// decodeErr returns a function that decodes an empty request into T and
// returns only the error, so rows with different types fit one table.
func decodeErr[T any]() func(t *testing.T) error {
	return func(t *testing.T) error {
		_, err := decode[T](t, request{target: "/"})
		return err
	}
}

func testDecodeInvalidType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		decode func(t *testing.T) error
	}{
		{name: "not a struct", decode: decodeErr[notStructType]()},
		{name: "unknown source", decode: decodeErr[unknownSource]()},
		{name: "empty key", decode: decodeErr[emptyKey]()},
		{name: "entry without key", decode: decodeErr[entryWithoutKey]()},
		{name: "repeated entry", decode: decodeErr[repeatedEntry]()},
		{name: "rest with sources", decode: decodeErr[restWithSources]()},
		{name: "rest of wrong type", decode: decodeErr[restWrongType]()},
		{name: "two rest fields", decode: decodeErr[twoRests]()},
		{name: "unexported field with peel tag", decode: decodeErr[unexportedTagged]()},
		{name: "unsupported type", decode: decodeErr[unsupportedType]()},
		{name: "structured value from header", decode: decodeErr[structuredFromHeader]()},
		{name: "structured value from path", decode: decodeErr[structuredFromPath]()},
		{name: "peel tag inside nested type", decode: decodeErr[peelTagInsideNested]()},
		{name: "duplicate inner key", decode: decodeErr[duplicateInnerKey]()},
		{name: "unsupported map key", decode: decodeErr[unsupportedMapKey]()},
		{name: "body key with two types", decode: decodeErr[bodyKeyTwoTypes]()},
		{name: "body key json can't use", decode: decodeErr[invalidBodyKey]()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.decode(t)
			require.ErrorIs(t, err, peel.ErrInvalidType)
			require.NotErrorIs(t, err, peel.ErrInvalidRequest, "a type error must not look like a request error")
		})
	}
}
