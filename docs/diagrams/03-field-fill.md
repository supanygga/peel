# Diagram 3 · Filling one field: which source wins

Example field: ``Page int `peel:"query=page|header=X-Page|body=page"` ``

```mermaid
flowchart TD
    A["field plan: entries in tag order"] --> N{"next entry"}
    N -->|none left| ZERO["leave zero value"]

    N -->|query| Q{"root key in query?<br/>page, page[], page[…]<br/>query parsed once per request"}
    Q -->|no| N
    Q -->|"yes, even ?page="| QK{"field shape"}

    N -->|header| H{"header has a<br/>non-empty value?"}
    H -->|"no / only empty lines"| N
    H -->|yes| HK{"field shape"}

    N -->|path| P{"r.PathValue(name)<br/>non-empty?"}
    P -->|no| N
    P -->|yes| CONV

    N -->|body| B{"shadow pointer non-nil?<br/>(key missing or null → nil)"}
    B -->|no| N
    B -->|yes| COPY["copy *ptr into field"] --> DONE["field set, stop"]

    QK -->|scalar| ONE{"exactly one value?<br/>skipped for UnmarshalValues"}
    HK -->|scalar| ONE
    ONE -->|no| ERR["ErrInvalidRequest, no fallback"]
    ONE -->|yes| CONV["convert string → value<br/>(diagram 4)"]
    QK -->|"slice of scalars"| FORM{"one form only?<br/>tags · tags[] · tags[i]"}
    FORM -->|no| ERR
    FORM -->|yes| CONVS["convert each value<br/>(diagram 4)"]
    HK -->|"slice of scalars"| CONVS
    QK -->|"struct, slice, map"| BR["bracket parsing<br/>(diagram 5)"]

    CONV -->|ok| DONE
    CONVS -->|ok| DONE
    BR -->|ok| DONE
    CONV -->|"fail, e.g. ?page= for int"| ERR
    CONVS -->|fail| ERR
    BR -->|"fail, e.g. index gap"| ERR
```

The first source where the key is present wins and the walk stops. Once a source is chosen there's no fallback: a bad value or several values for a scalar is an error.
"Present" differs by source: an empty query value is present, an empty header or path value is absent, and a body key set to `null` is absent.
Body values arrive already decoded by `encoding/json`, so they're copied, not converted. The body was decoded as a whole before any field is filled, so invalid JSON has already failed the request by this point.
A nil embedded pointer on the way to the field is allocated only at "set", when a value is actually present.
