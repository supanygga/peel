# peel

[![CI](https://github.com/supanygga/peel/actions/workflows/ci.yml/badge.svg)](https://github.com/supanygga/peel/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/supanygga/peel.svg)](https://pkg.go.dev/github.com/supanygga/peel)

*Peel values off an HTTP request.*

`peel` decodes an `*http.Request` into a struct: path params, query, headers and a JSON body, described by struct tags on one flat struct. Go 1.27, no dependencies outside the standard library, works with [chi](https://github.com/go-chi/chi) and `net/http.ServeMux`.

```go
type ListOrders struct {
	UserID int64    `peel:"path=userID"`
	Page   int      `peel:"query=page|header=X-Page"` // query first, then the header
	Status []string `peel:"query=status"`             // ?status=open&status=paid
	Note   string   `json:"note"`                     // json tag only: from the body
}

req, err := peel.Decode[ListOrders](r)
```

## How to use it

```sh
go get github.com/supanygga/peel
```

- Give each field a `peel` tag with its sources, `source=key` joined by `|`: `path`, `query`, `header`, `body`. The order is the priority. A field with only a `json` tag is read from the body.
- Call `Decode` in the handler. Path params come from `r.PathValue`, which the router fills when it reaches the handler, so they are still empty in a router-level middleware.
- Check the error: `errors.Is(err, peel.ErrInvalidRequest)` is the client's fault (400), anything else is `peel.ErrInvalidType`, a mistake in the struct (500).

## What it does

- **One struct for every source**, the JSON body included: no separate body field.
- **The first present source wins**, even with `0`, `false` or `""`. A bad value is an error, never a silent fallback to the next source.
- **Named types just work**: `type UserID int64` needs no methods. Types with `UnmarshalText` (`uuid.UUID`, `time.Time`, `netip.Addr`) work without registration; `UnmarshalValues(values ...string)` gives a type every value sent for its key.
- **Structured query**: slices, structs and maps as `items[0][name]=pen`, `filter[status]=open`. Slices of scalars as `tags=a&tags=b`, `tags[]=a` or `tags[0]=a`.
- **Unknown keys** can be collected into a `peel.Rest` field instead of being ignored.
- **Nothing global**: no registry, no error handler, no response writing. `Decode` returns a value and an error.

## Limits

- The body must be JSON (`application/json` or `…+json`). It is consumed and not restored, and its size isn't limited: use `http.MaxBytesReader` or a middleware.
- Path params and headers fill only scalars and slices of scalars. Structured values come from the query or the body.
- Body keys follow `encoding/json` and match case-insensitively; query keys, including inner bracket keys, match exactly.
- `time.Duration` is written as `5s` in path, query and headers, but as nanoseconds in a JSON body, as `encoding/json` does.
- Headers and path params are not collected into `Rest`.
- Out of scope: validation, defaults, form, multipart and XML bodies, building requests from structs. The struct type is analysed on every call; there is no cache yet.

## More

- **Full rules**: the package documentation, `go doc -all github.com/supanygga/peel`.
- **Examples** in code, all shown under `Decode` by `go doc` and pkg.go.dev: one struct with every rule, brackets, errors, `Rest`, and a custom `ValuesUnmarshaler`. See [example_test.go](example_test.go) and [example_valuesunmarshaler_test.go](example_valuesunmarshaler_test.go).
- **How it works inside**, as diagrams:
  1. [Overview](docs/diagrams/01-overview.md): one `Decode` call from start to end.
  2. [Type plan](docs/diagrams/02-type-plan.md): how a struct type is analysed, and which mistakes are caught there.
  3. [Field fill](docs/diagrams/03-field-fill.md): which source wins for one field.
  4. [Conversion](docs/diagrams/04-convert.md): how strings become typed values.
  5. [Brackets](docs/diagrams/05-brackets.md): how `items[0][name]` becomes slices, maps and structs.

## License

MIT, see [LICENSE](LICENSE).
