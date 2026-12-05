package tests

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/supanygga/peel"
)

// TestDecode is the only top-level test: the table of contents. Each group
// lives in its own file and runs as a subtest, e.g.
//
//	go test ./tests -run 'TestDecode/Query'
//	go test ./tests -run 'TestDecode/Body/null'
func TestDecode(t *testing.T) {
	t.Parallel()

	// Everything at once.
	t.Run("Everything", testDecodeEverything)
	t.Run("Scenarios", testDecodeScenarios)

	// Values and conversion.
	t.Run("Query", testDecodeQuery)
	t.Run("Kinds", testDecodeKinds)
	t.Run("TextUnmarshaler", testDecodeTextUnmarshaler)
	t.Run("ValuesUnmarshaler", testDecodeValuesUnmarshaler)

	// Sources.
	t.Run("Header", testDecodeHeader)
	t.Run("Path", testDecodePath)
	t.Run("Body", testDecodeBody)
	t.Run("Priority", testDecodePriority)
	t.Run("SharedKeys", testDecodeSharedKeys)
	t.Run("Rest", testDecodeRest)

	// Structure of T.
	t.Run("Brackets", testDecodeBrackets)
	t.Run("Embedded", testDecodeEmbedded)
	t.Run("FieldSelection", testDecodeFieldSelection)
	t.Run("InvalidType", testDecodeInvalidType)
}

type SearchOrders struct {
	UserID    UserID        `peel:"path=userID"`
	Page      int           `peel:"query=page|header=X-Page"`   // query wins
	Limit     int           `peel:"query=limit|header=X-Limit"` // no query → header
	Tags      []string      `peel:"query=tags"`
	Items     []Item        `peel:"query=items"`
	Timeout   time.Duration `peel:"query=timeout"`
	RequestID string        `peel:"header=X-Request-ID"`
	Note      string        `peel:"body=note"`
	Filter    Filter        `json:"filter"`
	Rest      peel.Rest     `peel:"rest"`
}

// testDecodeEverything decodes one request that uses every source:
// path, query (scalar, slice, brackets, duration), headers, JSON body, Rest.
func testDecodeEverything(t *testing.T) {
	t.Parallel()

	got, err := decode[SearchOrders](t, request{
		method:  http.MethodPost,
		pattern: "POST /users/{userID}/orders",
		target: "/users/42/orders" +
			"?page=2&tags=a&tags=b&timeout=5s" +
			"&items[0][name]=pen&items[0][qty]=3&items[1][name]=cup" +
			"&debug=1",
		header: http.Header{
			"Content-Type": {"application/json"},
			"X-Page":       {"7"},
			"X-Limit":      {"50"},
			"X-Request-ID": {"req-1"},
		},
		body: `{"note": "hi", "filter": {"status": ["open"]}, "extra": true}`,
	})
	require.NoError(t, err)

	assert.Equal(t, SearchOrders{
		UserID:    42,
		Page:      2,
		Limit:     50,
		Tags:      []string{"a", "b"},
		Items:     []Item{{Name: "pen", Qty: 3}, {Name: "cup"}},
		Timeout:   5 * time.Second,
		RequestID: "req-1",
		Note:      "hi",
		Filter:    Filter{Status: []string{"open"}},
		Rest: peel.Rest{
			Query: url.Values{"debug": {"1"}},
			Body:  map[string]json.RawMessage{"extra": json.RawMessage("true")},
		},
	}, got)
}
