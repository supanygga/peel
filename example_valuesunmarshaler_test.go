package peel_test

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/supanygga/peel"
)

// IDs is a list of ids a client may send either way: ?ids=1&ids=2,
// ?ids=1,2, or both at once.
type IDs []int64

// UnmarshalValues gets every value sent for the key, not just one.
func (ids *IDs) UnmarshalValues(values ...string) error {
	for _, v := range values {
		for s := range strings.SplitSeq(v, ",") {
			id, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				return fmt.Errorf("id %q: %w", s, err)
			}
			*ids = append(*ids, id)
		}
	}
	return nil
}

// A custom type that parses all the values of a key itself, by implementing
// peel.ValuesUnmarshaler.
func ExampleDecode_valuesUnmarshaler() {
	type DeleteUsers struct {
		IDs IDs `peel:"query=ids|header=X-Ids"`
	}

	http.HandleFunc("DELETE /users", func(w http.ResponseWriter, r *http.Request) {
		// DELETE /users?ids=1,2&ids=3
		req, err := peel.Decode[DeleteUsers](r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// req.IDs == IDs{1, 2, 3}

		deleteUsers(r.Context(), req.IDs)
	})
}

// deleteUsers stands in for the application code.
func deleteUsers(ctx context.Context, ids []int64) {}
