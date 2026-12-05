// Package peel decodes an [net/http.Request] into a struct. Each field says
// where its value comes from with a struct tag, and [Decode] fills it:
//
//	type SearchOrders struct {
//		UserID int64     `peel:"path=userID"`
//		Page   int       `peel:"query=page|header=X-Page"` // query first, then header
//		Tags   []string  `peel:"query=tags"`
//		Filter Filter    `json:"filter"`                   // json tag only: from the body
//		Rest   peel.Rest `peel:"rest"`                     // keys no field asked for
//	}
//
//	req, err := peel.Decode[SearchOrders](r)
//
// Decode only returns a value and an error. It never writes a response and
// has no global state or registry.
//
// # Tags
//
// A peel tag lists sources as source=key, separated by "|":
//
//	`peel:"path=id|query=id|header=X-Id|body=id"`
//
// The sources are path, query, header and body. The order is the priority:
// see the next section.
//
// A field with only a json tag is read from the body under its JSON name, by
// the same rules as encoding/json. A field with no tag, or with json:"-", is
// not filled. The tag peel:"rest" marks the field for unknown keys; see
// [Rest].
//
// # Which source wins
//
// The first source in the tag where the key is present wins. After that
// there is no fallback: if the value is invalid, Decode returns an error
// rather than trying the next source.
//
// What counts as present depends on the source:
//
//   - path: a non-empty value
//   - query: the key in any form (page, page[], page[0]), even ?page= with
//     an empty value
//   - header: at least one non-empty line
//   - body: the key with a value other than null
//
// So ?page= for an int field is an error, while an empty X-Page header lets
// the next source decide.
//
// # Query values
//
// A field with a single value takes exactly one: ?page=1&page=2 is an error.
// A slice of scalars can be sent in any one of three forms, but not a mix of
// them:
//
//	?tags=a&tags=b
//	?tags[]=a&tags[]=b
//	?tags[0]=a&tags[1]=b
//
// Indices start at 0, have no gaps and are written plainly: tags[01] and
// tags[-1] are errors.
//
// # Bracket notation
//
// Structs, slices and maps can be sent in the query with brackets:
//
//	?items[0][name]=pen&items[0][qty]=2&items[1][name]=cup
//	?filter[status]=open&filter[status]=closed
//	?byId[42][name]=pen
//
// Inner keys use the json names of the fields and match exactly, with case.
// Unknown inner keys are ignored. Map keys are converted like any other
// value, so map[int]Item and map[uuid.UUID]Item work. A slice of scalars
// inside takes the same three forms as at the top level.
//
// Structured values come only from the query or the body, never from a path
// param or a header.
//
// # Body
//
// The body is read only if a field needs it, and must be JSON: the
// Content-Type is application/json or any …+json type. An empty or
// whitespace-only body means no body keys, whatever its Content-Type.
//
// Body values are decoded by encoding/json, with its rules: keys match
// case-insensitively, and a [time.Duration] is a number of nanoseconds.
// The body is decoded as a whole before any field is filled, so invalid JSON
// fails the request even if another source would have won. The body is
// consumed and not restored.
//
// # Value conversion
//
// Path, query and header values are strings. They are converted by the first
// rule that fits the field type:
//
//  1. [ValuesUnmarshaler]: the type gets every value sent for the key
//  2. [encoding.TextUnmarshaler]: e.g. uuid.UUID, time.Time, netip.Addr
//  3. [time.Duration]: parsed with [time.ParseDuration], as in "1m30s"
//  4. by kind: string, bool ([strconv.ParseBool]), signed and unsigned
//     integers (base 10, overflow is an error), floats, and []byte as the
//     raw bytes of the value
//
// Named types work by their kind, so type UserID int64 needs no methods.
// Pointers are allocated when a value is present. There is nothing to
// register.
//
// If a type is also read from a JSON body, keep in mind that encoding/json
// calls UnmarshalText for JSON strings too. To parse request values
// differently from JSON, implement [ValuesUnmarshaler]: peel checks it
// first, and encoding/json ignores it.
//
// # Embedded structs
//
// Embedded structs are flattened like in encoding/json. A nil embedded
// pointer is allocated only when one of its fields gets a value.
//
// As in encoding/json, an embedded pointer to an unexported struct type is
// skipped with all its fields, peel tags included, since reflect can't
// allocate it. Export the type or embed it by value.
//
// # Unknown keys
//
// A field of type [Rest] tagged peel:"rest" collects query keys that no field
// reads, exactly as sent, and top-level body keys that no field reads, as raw
// JSON. Headers, path params and unknown keys inside structured values are
// not collected.
//
// # Errors
//
// Every error from Decode matches one of two errors with [errors.Is]:
//
//   - [ErrInvalidType]: the struct itself can't be decoded, whatever the
//     request: a bug on the server side
//   - [ErrInvalidRequest]: the request doesn't fit the struct: the client's
//     fault
//
// Request errors may also match a narrower error ([ErrMultipleValues],
// [ErrWrongForm], [ErrBadIndex]) and keep their cause, so
// errors.Is(err, strconv.ErrSyntax) works too.
//
// # Routers
//
// Path params come from [net/http.Request.PathValue]. Both chi v5 and
// [net/http.ServeMux] fill it, so either works without any glue code.
//
// A path value is used exactly as the router set it. Routers unescape
// differently: for /files/a%2Fb and the pattern /files/{name}, ServeMux gives
// "a/b" and chi gives "a%2Fb".
package peel
