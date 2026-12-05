// Package chitest checks that peel works behind a chi v5 router with no glue
// code: chi fills r.PathValue, and peel reads it.
package chitest

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/supanygga/peel"
)

func TestChi(t *testing.T) {
	t.Parallel()

	t.Run("Routing", routing)
	t.Run("Escaping", escaping)
	t.Run("Everything", everything)
}

// route registers h on r, the way a test case needs.
type route func(r chi.Router, h http.HandlerFunc)

// serve routes req through a chi router set up by setup, and returns what
// peel.Decode[T] returned in the handler.
func serve[T any](t *testing.T, setup route, req *http.Request) (T, error) {
	t.Helper()

	var (
		got    T
		err    error
		called bool
	)
	r := chi.NewRouter()
	setup(r, func(w http.ResponseWriter, req *http.Request) {
		called = true
		got, err = peel.Decode[T](req)
	})
	r.ServeHTTP(httptest.NewRecorder(), req)

	require.True(t, called, "no route matched %s %s", req.Method, req.URL)
	return got, err
}

// pathParams has a field for every path param the routing cases use.
type pathParams struct {
	UserID  int64  `peel:"path=userID"`
	OrderID string `peel:"path=orderID"`
	Rest    string `peel:"path=*"` // chi's catch-all
}

// ctxKey is a context key for the middleware cases.
type ctxKey struct{}

// withContext is a middleware that passes on a copy of the request, as many
// real ones do (auth, tracing).
func withContext(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, "v")))
	})
}

// routing: every way chi can produce path params.
func routing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		route   route
		target  string
		want    pathParams
		wantErr error
	}{
		{
			name: "plain param",
			route: func(r chi.Router, h http.HandlerFunc) {
				r.Get("/users/{userID}", h)
			},
			target: "/users/42",
			want:   pathParams{UserID: 42},
		},
		{
			name: "regexp param: the key has no pattern",
			route: func(r chi.Router, h http.HandlerFunc) {
				r.Get("/users/{userID:[0-9]+}", h)
			},
			target: "/users/42",
			want:   pathParams{UserID: 42},
		},
		{
			name: "two params",
			route: func(r chi.Router, h http.HandlerFunc) {
				r.Get("/users/{userID}/orders/{orderID}", h)
			},
			target: "/users/42/orders/7",
			want:   pathParams{UserID: 42, OrderID: "7"},
		},
		{
			name: "catch-all",
			route: func(r chi.Router, h http.HandlerFunc) {
				r.Get("/files/*", h)
			},
			target: "/files/a/b/c.txt",
			want:   pathParams{Rest: "a/b/c.txt"},
		},
		{
			name: "params from Route and the subroute",
			route: func(r chi.Router, h http.HandlerFunc) {
				r.Route("/users/{userID}", func(r chi.Router) {
					r.Get("/orders/{orderID}", h)
				})
			},
			target: "/users/42/orders/7",
			want:   pathParams{UserID: 42, OrderID: "7"},
		},
		{
			name: "params from Mount and the mounted router; the mount's * is reset",
			route: func(r chi.Router, h http.HandlerFunc) {
				sub := chi.NewRouter()
				sub.Get("/orders/{orderID}", h)
				r.Mount("/users/{userID}", sub)
			},
			target: "/users/42/orders/7",
			want:   pathParams{UserID: 42, OrderID: "7"},
		},
		{
			name: "Use middleware that copies the request",
			route: func(r chi.Router, h http.HandlerFunc) {
				r.Use(withContext)
				r.Get("/users/{userID}", h)
			},
			target: "/users/42",
			want:   pathParams{UserID: 42},
		},
		{
			name: "inline With middleware that copies the request after routing",
			route: func(r chi.Router, h http.HandlerFunc) {
				r.With(withContext).Get("/users/{userID}", h)
			},
			target: "/users/42",
			want:   pathParams{UserID: 42},
		},
		{
			name: "invalid value",
			route: func(r chi.Router, h http.HandlerFunc) {
				r.Get("/users/{userID}", h)
			},
			target:  "/users/abc",
			wantErr: peel.ErrInvalidRequest,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := serve[pathParams](t, tt.route, httptest.NewRequest(http.MethodGet, tt.target, nil))

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// escaping: chi matches on the raw path when it has one, so an escaped "/"
// stays escaped in the value. ServeMux would give "a/b" here. peel passes on
// whatever the router put into PathValue.
func escaping(t *testing.T) {
	t.Parallel()

	type params struct {
		Name string `peel:"path=name"`
	}
	setup := func(r chi.Router, h http.HandlerFunc) {
		r.Get("/files/{name}", h)
	}

	tests := []struct {
		name   string
		target string
		want   string
	}{
		{name: "plain", target: "/files/report", want: "report"},
		{name: "escaped space is unescaped", target: "/files/my%20report", want: "my report"},
		{name: "escaped slash stays escaped", target: "/files/a%2Fb", want: "a%2Fb"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := serve[params](t, setup, httptest.NewRequest(http.MethodGet, tt.target, nil))

			require.NoError(t, err)
			assert.Equal(t, tt.want, got.Name)
		})
	}
}

// everything: path params from a subroute, plus query, header and body, as a
// real chi handler would see them.
func everything(t *testing.T) {
	t.Parallel()

	type updateOrder struct {
		UserID  int64     `peel:"path=userID"`
		OrderID uuid.UUID `peel:"path=orderID"`
		DryRun  bool      `peel:"query=dry_run"`
		Reason  string    `peel:"query=reason|header=X-Reason"`
		Status  *string   `json:"status"`
		Rest    peel.Rest `peel:"rest"`
	}
	setup := func(r chi.Router, h http.HandlerFunc) {
		r.Route("/users/{userID}", func(r chi.Router) {
			r.With(withContext).Patch("/orders/{orderID}", h)
		})
	}
	orderID := uuid.MustParse("6f1c2a3e-4b5d-4e6f-8a7b-9c0d1e2f3a4b")

	req := httptest.NewRequest(http.MethodPatch,
		"/users/42/orders/"+orderID.String()+"?dry_run=1",
		strings.NewReader(`{"status": "paid", "extra": 1}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Reason", "customer request")

	got, err := serve[updateOrder](t, setup, req)

	require.NoError(t, err)
	assert.Equal(t, int64(42), got.UserID)
	assert.Equal(t, orderID, got.OrderID)
	assert.True(t, got.DryRun)
	assert.Equal(t, "customer request", got.Reason)
	assert.Equal(t, new("paid"), got.Status)
	assert.Empty(t, got.Rest.Query)
	assert.Equal(t, map[string]json.RawMessage{"extra": json.RawMessage("1")}, got.Rest.Body)
}
