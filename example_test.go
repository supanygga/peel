package peel_test

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"
	"uuid"

	"github.com/supanygga/peel"
)

// These examples show how peel is meant to be used, not that it works: the
// tests in tests/ do that. They have no Output, so go test compiles them but
// doesn't run them. The request each handler expects, and what Decode returns
// for it, are shown in comments.

// One struct says where every value comes from; Decode fills it. Each field
// below shows one rule.
func ExampleDecode() {
	type (
		UserID int64 // named types need no methods
		Status string
	)

	type UpdateOrder struct {
		// Path params.
		UserID  UserID    `peel:"path=userID"`
		OrderID uuid.UUID `peel:"path=orderID"` // types with UnmarshalText work as is

		// Query and headers.
		DryRun bool          `peel:"query=dry_run"`
		Reason string        `peel:"query=reason|header=X-Reason"` // query first, then the header
		Wait   time.Duration `peel:"query=wait"`                   // ?wait=5s

		// JSON body: a json tag is enough.
		// A pointer tells "not sent" (nil) from a zero value.
		Status *Status   `json:"status"`
		Note   *string   `json:"note"`
		Tags   []string  `json:"tags"`
		Due    time.Time `json:"due"`

		// Not from the request: no tag, json:"-", or unexported.
		Actor   string
		Version int `json:"-"`
	}

	mux := http.NewServeMux() // a chi router works the same way
	mux.HandleFunc("PATCH /users/{userID}/orders/{orderID}", func(w http.ResponseWriter, r *http.Request) {
		// PATCH /users/42/orders/6f1c2a3e-4b5d-4e6f-8a7b-9c0d1e2f3a4b?dry_run=1&wait=5s
		// X-Reason: customer request
		// Content-Type: application/json
		//
		// {"status": "paid", "note": null, "due": "2026-12-31T00:00:00Z", "Actor": "mallory"}
		req, err := peel.Decode[UpdateOrder](r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// req.UserID  == 42
		// req.OrderID == uuid.MustParse("6f1c2a3e-4b5d-4e6f-8a7b-9c0d1e2f3a4b")
		// req.DryRun  == true
		// req.Reason  == "customer request" (no ?reason, so the header)
		// req.Wait    == 5 * time.Second
		// req.Status  == pointer to "paid"
		// req.Note    == nil: null counts as not sent
		// req.Tags    == nil: not sent
		// req.Due     == 2026-12-31 00:00 UTC
		// req.Actor   == "": never read, whatever the body says

		req.Actor = currentUser(r)
		changes := map[string]any{}
		if req.Status != nil {
			changes["status"] = string(*req.Status)
		}
		if req.Note != nil {
			changes["note"] = *req.Note
		}
		if req.Tags != nil {
			changes["tags"] = req.Tags
		}
		if !req.Due.IsZero() {
			changes["due"] = req.Due
		}
		if req.DryRun {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		updateOrder(r.Context(), int64(req.UserID), req.OrderID, req.Actor, changes)
	})

	log.Fatal(http.ListenAndServe(":8080", mux))
}

// Structured values in the query, written with brackets: a map of filters
// and a list of sort orders. An embedded struct shares fields between
// request types.
func ExampleDecode_brackets() {
	// Paging can be embedded into every list request: its tags are written once.
	type Paging struct {
		Page  int `peel:"query=page"`
		Limit int `peel:"query=limit"`
	}
	type Sort struct {
		Field string `json:"field"` // inner keys use json names
		Desc  bool   `json:"desc"`
	}
	type Search struct {
		*Paging // nil when neither page nor limit is sent
		Filter  map[string][]string `peel:"query=filter"`
		Sort    []Sort              `peel:"query=sort"`
	}

	http.HandleFunc("GET /products", func(w http.ResponseWriter, r *http.Request) {
		// GET /products
		//     ?filter[color]=red&filter[color]=blue&filter[size]=M
		//     &sort[0][field]=price&sort[0][desc]=true
		//     &sort[1][field]=name
		//     &page=2
		s, err := peel.Decode[Search](r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// s.Paging == &Paging{Page: 2}
		// s.Filter == map[string][]string{"color": {"red", "blue"}, "size": {"M"}}
		// s.Sort   == []Sort{{Field: "price", Desc: true}, {Field: "name"}}

		page, limit := 1, 20
		if s.Paging != nil {
			page, limit = max(s.Page, 1), cmp.Or(s.Limit, limit)
		}
		order := make([]string, 0, len(s.Sort))
		for _, o := range s.Sort {
			if o.Desc {
				order = append(order, "-"+o.Field)
			} else {
				order = append(order, o.Field)
			}
		}
		searchProducts(w, s.Filter, order, page, limit)
	})
}

// Telling a bad request (400) from a mistake in the struct (500).
func ExampleDecode_errors() {
	type Params struct {
		Page int `peel:"query=page"`
	}

	http.HandleFunc("GET /items", func(w http.ResponseWriter, r *http.Request) {
		p, err := peel.Decode[Params](r)
		switch {
		case errors.Is(err, peel.ErrMultipleValues):
			// ?page=1&page=2: a narrower request error, if the handler cares
			http.Error(w, "send page once", http.StatusBadRequest)
			return
		case errors.Is(err, peel.ErrInvalidRequest):
			// ?page=abc and any other request the struct can't take
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		case err != nil:
			// peel.ErrInvalidType: the struct itself is wrong, a bug on our side
			log.Printf("decode params: %v", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		listItems(w, p.Page)
	})
}

// Keeping the keys no field reads in a peel.Rest field, e.g. to log them or
// pass them on.
func ExampleDecode_rest() {
	type Webhook struct {
		Event string    `json:"event"`
		ID    string    `json:"id"`
		Rest  peel.Rest `peel:"rest"`
	}

	http.HandleFunc("POST /webhooks", func(w http.ResponseWriter, r *http.Request) {
		// POST /webhooks?source=github
		// Content-Type: application/json
		//
		// {"event": "push", "id": "d41d", "ref": "main", "commits": [{"id": "a1"}]}
		h, err := peel.Decode[Webhook](r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// h.Event == "push", h.ID == "d41d"
		// h.Rest.Query == url.Values{"source": {"github"}}
		// h.Rest.Body  == map[string]json.RawMessage{
		//     "ref":     json.RawMessage(`"main"`),
		//     "commits": json.RawMessage(`[{"id": "a1"}]`),
		// }

		for key := range h.Rest.Body {
			log.Printf("webhook %s: field %q is not handled yet", h.ID, key)
		}
		storeWebhook(h.Event, h.ID, h.Rest.Body)
	})
}

// Stand-ins for the application code the examples call.

func currentUser(r *http.Request) string { return "" }

func updateOrder(ctx context.Context, userID int64, orderID uuid.UUID, actor string, changes map[string]any) {
}

func searchProducts(w http.ResponseWriter, filter map[string][]string, order []string, page, limit int) {
}

func listItems(w http.ResponseWriter, page int) {}

func storeWebhook(event, id string, extra map[string]json.RawMessage) {}
