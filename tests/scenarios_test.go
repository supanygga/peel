package tests

import (
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/supanygga/peel"
)

// Realistic endpoints that combine features. One table per endpoint type.
func testDecodeScenarios(t *testing.T) {
	t.Parallel()

	t.Run("PartialUpdate", scenarioPartialUpdate)
	t.Run("Search", scenarioSearch)
}

// PATCH /users/{id}: a partial update. Pointer fields tell "not sent" (nil)
// from "set to the zero value".
type updateUser struct {
	ID      UserID    `peel:"path=id"`
	IfMatch string    `peel:"header=If-Match"`
	Name    *string   `json:"name"`
	Email   *string   `json:"email"`
	Tags    *[]string `json:"tags"`
}

func scenarioPartialUpdate(t *testing.T) {
	t.Parallel()

	type args struct {
		target string
		header http.Header
		body   string
	}
	type want struct {
		value updateUser
		err   error
	}

	tests := []struct {
		name string
		args args
		want want
	}{
		{
			name: "one field changed",
			args: args{target: "/users/7", body: `{"name": "Ann"}`},
			want: want{value: updateUser{ID: 7, Name: new("Ann")}},
		},
		{
			name: "empty string is a change",
			args: args{target: "/users/7", body: `{"email": ""}`},
			want: want{value: updateUser{ID: 7, Email: new("")}},
		},
		{
			name: "empty array is a change",
			args: args{target: "/users/7", body: `{"tags": []}`},
			want: want{value: updateUser{ID: 7, Tags: new([]string{})}},
		},
		{
			name: "null is the same as not sent",
			args: args{target: "/users/7", body: `{"name": null, "email": "a@b.c"}`},
			want: want{value: updateUser{ID: 7, Email: new("a@b.c")}},
		},
		{
			name: "no body: only path and header",
			args: args{target: "/users/7", header: http.Header{"If-Match": {`"v3"`}}},
			want: want{value: updateUser{ID: 7, IfMatch: `"v3"`}},
		},
		{
			name: "bad id",
			args: args{target: "/users/seven", body: `{"name": "Ann"}`},
			want: want{err: strconv.ErrSyntax},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			header := http.Header{"Content-Type": {"application/json"}}
			for k, vs := range tt.args.header {
				header[k] = vs
			}

			got, err := decode[updateUser](t, request{
				method:  http.MethodPatch,
				pattern: "PATCH /users/{id}",
				target:  tt.args.target,
				header:  header,
				body:    tt.args.body,
			})
			assertDecoded(t, got, err, tt.want.value, tt.want.err)
		})
	}
}

// GET /orders: a search with paging, filters, sorting and unknown keys.

type SortBy struct {
	Field string `json:"field"`
	Desc  bool   `json:"desc"`
}

type searchRequest struct {
	*Paging                     // page, from embedded_test.go
	Limit  int                 `peel:"query=limit|header=X-Limit"`
	Filter map[string][]string `peel:"query=filter"`
	Sort   []SortBy            `peel:"query=sort"`
	Since  *time.Time          `peel:"query=since"`
	Rest   peel.Rest           `peel:"rest"`
}

func scenarioSearch(t *testing.T) {
	t.Parallel()

	type args struct {
		query  string
		header http.Header
	}
	type want struct {
		value searchRequest
		err   error
	}

	tests := []struct {
		name string
		args args
		want want
	}{
		{
			name: "nothing sent: defaults",
			args: args{},
			want: want{value: searchRequest{}},
		},
		{
			name: "everything at once",
			args: args{query: "page=2&limit=10" +
				"&filter[status]=open&filter[status]=closed&filter[tag][]=x" +
				"&sort[0][field]=created&sort[0][desc]=true&sort[1][field]=id" +
				"&since=2026-01-01T00:00:00Z" +
				"&debug=1"},
			want: want{value: searchRequest{
				Paging: &Paging{Page: 2},
				Limit:  10,
				Filter: map[string][]string{"status": {"open", "closed"}, "tag": {"x"}},
				Sort:   []SortBy{{Field: "created", Desc: true}, {Field: "id"}},
				Since:  new(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)),
				Rest:   peel.Rest{Query: url.Values{"debug": {"1"}}},
			}},
		},
		{
			name: "limit from header when not in query",
			args: args{header: http.Header{"X-Limit": {"50"}}},
			want: want{value: searchRequest{Limit: 50}},
		},
		{
			name: "filter values with indices",
			args: args{query: "filter[status][1]=b&filter[status][0]=a"},
			want: want{value: searchRequest{Filter: map[string][]string{"status": {"a", "b"}}}},
		},
		{
			name: "sort without indices",
			args: args{query: "sort[field]=id"},
			want: want{err: peel.ErrBadIndex},
		},
		{
			name: "filter without keys",
			args: args{query: "filter=x"},
			want: want{err: peel.ErrWrongForm},
		},
		{
			name: "filter value both plain and indexed",
			args: args{query: "filter[s]=a&filter[s][0]=b"},
			want: want{err: peel.ErrWrongForm},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := decode[searchRequest](t, request{
				pattern: "GET /orders",
				target:  "/orders?" + tt.args.query,
				header:  tt.args.header,
			})
			assertDecoded(t, got, err, tt.want.value, tt.want.err)
		})
	}
}
