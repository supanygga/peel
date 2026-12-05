# Diagram 1 · Overall flow of `Decode[T](r)`

```mermaid
flowchart LR
    A["Decode[T](r)"] --> B["Plan for T<br/>fields · sources from tag<br/>flattened embedded structs<br/>shadow body type"]
    B --> C["Read sources once<br/>query parsed once · headers<br/>r.PathValue · body → shadow struct"]
    C --> D["Each field: sources in tag order<br/>first present → convert → set"]
    D --> E["Rest: collect unknown keys<br/>(only if T has a Rest field)"]
    E --> F["T, nil"]

    B -. "unsupported type, bad tag" .-> XT["zero T, ErrInvalidType"]
    C -. "bad query string / bad JSON / not JSON" .-> XR["zero T, ErrInvalidRequest"]
    D -. "value doesn't convert / wrong form / bad index" .-> XR
```

The plan describes **what** to fill and from where. It's built from the type alone, before any request data is read, and is rebuilt on every call (there is no cache yet).
Sources are read **once per request**, not once per field: the query string is parsed once, and the body is decoded as a whole into the shadow struct.
Any failure ends the call. Mistakes in `T` wrap `ErrInvalidType`; everything about the request wraps `ErrInvalidRequest`, together with its cause.
