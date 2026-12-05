package tests

import (
	"net/http"
	"net/netip"
	"testing"
	"time"
	"uuid"

	"github.com/supanygga/peel"
)

// Types from other packages that implement encoding.TextUnmarshaler work
// without any registration, in every source and inside brackets.
// uuid.UUID (standard library since Go 1.27) is a [16]byte: without
// UnmarshalText its Kind (Array) would be unsupported, so this also checks
// that the converter is found first.

var (
	id1 = uuid.MustParse("6f1c2a3e-4b5d-4e6f-8a7b-9c0d1e2f3a4b")
	id2 = uuid.MustParse("0b8e7d6c-5a4f-4321-9876-543210fedcba")
)

// Owner has a uuid inside a structured value.
type Owner struct {
	ID uuid.UUID `json:"id"`
}

type textFields struct {
	ID     uuid.UUID          `peel:"query=id"`
	Opt    *uuid.UUID         `peel:"query=opt"`
	IDs    []uuid.UUID        `peel:"query=ids"`
	Header uuid.UUID          `peel:"header=X-ID"`
	Path   uuid.UUID          `peel:"path=pid"`
	Body   uuid.UUID          `json:"bodyId"`
	ByID   map[uuid.UUID]Item `peel:"query=byId"`
	Owner  Owner              `peel:"query=owner"`
	At     time.Time          `peel:"query=at"`
	Addr   netip.Addr         `peel:"query=addr"`
}

func testDecodeTextUnmarshaler(t *testing.T) {
	t.Parallel()

	type args struct {
		path   string // path param pid; "" means absent
		query  string
		header http.Header
		body   string
	}
	type want struct {
		value textFields
		err   error
	}

	tests := []struct {
		name string
		args args
		want want
	}{
		// uuid.UUID in every place.
		{
			name: "query",
			args: args{query: "id=" + id1.String()},
			want: want{value: textFields{ID: id1}},
		},
		{
			name: "pointer is allocated",
			args: args{query: "opt=" + id1.String()},
			want: want{value: textFields{Opt: &id1}},
		},
		{
			name: "slice",
			args: args{query: "ids=" + id1.String() + "&ids=" + id2.String()},
			want: want{value: textFields{IDs: []uuid.UUID{id1, id2}}},
		},
		{
			name: "header",
			args: args{header: http.Header{"X-ID": {id1.String()}}},
			want: want{value: textFields{Header: id1}},
		},
		{
			name: "path",
			args: args{path: id1.String()},
			want: want{value: textFields{Path: id1}},
		},
		{
			name: "body, decoded by encoding/json via the same method",
			args: args{body: `{"bodyId": "` + id1.String() + `"}`},
			want: want{value: textFields{Body: id1}},
		},
		{
			name: "map key",
			args: args{query: "byId[" + id1.String() + "][name]=pen"},
			want: want{value: textFields{ByID: map[uuid.UUID]Item{id1: {Name: "pen"}}}},
		},
		{
			name: "inside a structured value",
			args: args{query: "owner[id]=" + id1.String()},
			want: want{value: textFields{Owner: Owner{ID: id1}}},
		},
		{
			name: "other spelling: no dashes",
			args: args{query: "id=6f1c2a3e4b5d4e6f8a7b9c0d1e2f3a4b"},
			want: want{value: textFields{ID: id1}},
		},
		{
			name: "other spelling: braces, upper case",
			args: args{query: "id={6F1C2A3E-4B5D-4E6F-8A7B-9C0D1E2F3A4B}"},
			want: want{value: textFields{ID: id1}},
		},
		{
			name: "other spelling: urn",
			args: args{query: "id=urn:uuid:" + id1.String()},
			want: want{value: textFields{ID: id1}},
		},

		// Standard library types.
		{
			name: "time.Time as RFC 3339",
			args: args{query: "at=2026-12-05T10:00:00Z"},
			want: want{value: textFields{At: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}},
		},
		{
			name: "netip.Addr",
			args: args{query: "addr=10.0.0.1"},
			want: want{value: textFields{Addr: netip.MustParseAddr("10.0.0.1")}},
		},

		// Errors: the type's own error, wrapped as a request error.
		{
			name: "bad uuid in query",
			args: args{query: "id=not-a-uuid"},
			want: want{err: peel.ErrInvalidRequest},
		},
		{
			name: "bad uuid in body",
			args: args{body: `{"bodyId": "not-a-uuid"}`},
			want: want{err: peel.ErrInvalidRequest},
		},
		{
			name: "bad uuid as map key",
			args: args{query: "byId[x][name]=pen"},
			want: want{err: peel.ErrInvalidRequest},
		},
		{
			name: "uuid sent twice",
			args: args{query: "id=" + id1.String() + "&id=" + id2.String()},
			want: want{err: peel.ErrMultipleValues},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			header := http.Header{"Content-Type": {"application/json"}}
			for k, vs := range tt.args.header {
				header[k] = vs
			}

			got, err := decode[textFields](t, request{
				method:  http.MethodPost,
				pattern: "POST /{pid...}",
				target:  "/" + tt.args.path + "?" + tt.args.query,
				header:  header,
				body:    tt.args.body,
			})
			assertDecoded(t, got, err, tt.want.value, tt.want.err)
		})
	}
}
