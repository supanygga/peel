package peel

import "errors"

// Errors returned by [Decode]; check them with [errors.Is].
//
// Every error matches either [ErrInvalidType] or [ErrInvalidRequest]. A
// request error may also match one of the narrower errors below, and the
// error that caused it, e.g. [strconv.ErrSyntax].
var (
	// ErrInvalidType means the struct type can't be decoded, whatever the
	// request: a bad peel tag, an unsupported field type, a structured field
	// read from a header. It is a bug in the program, not in the request.
	ErrInvalidType = errors.New("peel: invalid type")

	// ErrInvalidRequest means the request doesn't fit the struct: a value
	// that doesn't convert, invalid JSON, a malformed query string.
	ErrInvalidRequest = errors.New("peel: invalid request")

	// ErrMultipleValues means several values were sent where one is
	// expected, e.g. ?page=1&page=2 for an int, or tags[0] sent twice.
	// It comes wrapped in [ErrInvalidRequest].
	ErrMultipleValues = errors.New("multiple values")

	// ErrWrongForm means a value was sent in a form its field can't take,
	// e.g. page[0]=1 for an int, tags=a&tags[0]=b, or items=x for []Item.
	// It comes wrapped in [ErrInvalidRequest].
	ErrWrongForm = errors.New("wrong form")

	// ErrBadIndex means a slice index isn't written plainly ("01", "-1") or
	// leaves a gap (tags[0] and tags[2]).
	// It comes wrapped in [ErrInvalidRequest].
	ErrBadIndex = errors.New("bad index")
)
