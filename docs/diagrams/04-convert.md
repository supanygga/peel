# Diagram 4 · Converting strings into a value

Used for `query`, `header` and `path` values (body values are decoded by `encoding/json` instead).
The converter is **chosen** while building the plan (diagram 2) and **run** at request time (diagram 3).

```mermaid
flowchart TD
    T["field type T<br/>pointer *T: allocate, then convert into the element"] --> I{"*T implements<br/>UnmarshalValues(values ...string) error?"}
    I -->|yes| OWN["call it with ALL values, at least one<br/>the type decides what several values mean"]
    I -->|no| TU{"*T implements<br/>encoding.TextUnmarshaler?"}
    TU -->|yes| TXT["UnmarshalText(the one value)<br/>time.Time, netip.Addr, uuid.UUID, …"]
    TU -->|no| D{"T is exactly<br/>time.Duration?"}
    D -->|yes| DUR["time.ParseDuration<br/>5s, 1h30m, 300ms"]
    D -->|no| K{"reflect.Kind of T<br/>so type UserID int64 works"}

    K -->|String| S["value as is"]
    K -->|Bool| BO["strconv.ParseBool<br/>1 t true TRUE 0 f false …"]
    K -->|"Int, Int8 … Int64"| IN["strconv.ParseInt, base 10<br/>bit size of the kind, overflow → error"]
    K -->|"Uint … Uint64"| UI["strconv.ParseUint, base 10"]
    K -->|"Float32, Float64"| FL["strconv.ParseFloat"]
    K -->|Slice| SL{"[]byte?"}
    SL -->|yes| BY["raw bytes of the value, not base64"]
    SL -->|no| EL["each value → one element<br/>element type goes through this same chain"]
    K -->|"anything else: complex, chan, func,<br/>interface, map, array"| ERR["unsupported → ErrInvalidType at plan time"]
```

A type that has any of these converters counts as a scalar, even if it's a struct like `time.Time` or an array like `uuid.UUID`.
The order is: your own code first, then the standard library's text interface, then plain kinds. There is no registry anywhere.
Matching by kind, not by exact type, is what makes named types like `type UserID int64` work without methods.
`time.Duration` is the one exception to "by kind": `5s` here, but nanoseconds in a JSON body, as `encoding/json` does. A named type based on it (`type Timeout time.Duration`) is a plain `int64`.
Every converter except `UnmarshalValues` takes exactly one value; several values for a scalar are an error.
