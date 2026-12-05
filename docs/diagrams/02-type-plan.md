# Diagram 2 · Type analysis: from `T` to a plan

```mermaid
flowchart TD
    S{"T is a struct?"} -->|no| ERR["ErrInvalidType"]
    S -->|yes| F["next field, depth-first"]

    F --> EMB{"embedded struct, no peel tag,<br/>no json name?"}
    EMB -->|"yes (json:- → skip it)"| FL["flatten: walk its fields"] --> F
    EMB -->|no| EXP{"exported?"}
    EXP -->|"no, with peel tag"| ERR
    EXP -->|"no, without"| F
    EXP -->|yes| TAG{"which tag?"}

    TAG -->|"peel:rest"| R{"type is Rest<br/>and the only one?"}
    R -->|yes| RP["remember Rest field"]
    R -->|no| ERR
    TAG -->|"peel with entries"| P["parse entries in tag order<br/>source = path, query, header or body"]
    TAG -->|"json tag only"| JB["one entry: body = json name"]
    TAG -->|"no tag or json:-"| SKIP["not filled"]
    P -->|"bad tag"| ERR

    P --> EN{"for each entry"}
    JB --> EN
    EN -->|body| SH["add *FieldType with json key<br/>to shadow struct"]
    EN -->|"path, header"| PH{"scalar or<br/>slice of scalars?"}
    EN -->|query| Q{"field type"}

    PH -->|yes| CONV["pick string converter (diagram 4):<br/>UnmarshalValues → TextUnmarshaler<br/>→ time.Duration → kind"]
    PH -->|no| ERR
    Q -->|"scalar or slice of scalars"| CONV
    Q -->|"other struct, slice, map"| BR["bracket notation items[0][name]<br/>inner keys by json rules"]
    Q -->|unsupported| ERR
    BR --> IN{"peel tag inside nested type,<br/>duplicate key, unsupported type?"}
    IN -->|yes| ERR
    IN -->|no| CONV

    RP --> F
    SKIP --> F
    SH --> F
    CONV --> F

    F -->|no more fields| BS["build shadow type via reflect.StructOf<br/>(only if there are body entries)"]
    BS -->|"same body key, two types"| ERR
    BS --> PLAN["Plan: per field — index path, entries in order, converter<br/>+ shadow body type + Rest field"]
```

The plan depends only on the type: every "this can't work" problem (unknown source, a structured type from path or header, a `peel` tag inside a nested type, a second `Rest`) is found here, before any request data is touched, and wraps `ErrInvalidType`.
"Scalar" means any type with a string converter, checked first: so `time.Time` (a struct with `UnmarshalText`) is a scalar, not a bracketed struct.
Body entries skip the string converters entirely: `encoding/json` decodes them into the shadow struct, so a body-only field may have any type `encoding/json` accepts.
Embedding follows `encoding/json`: an unexported embedded struct is flattened, an unexported embedded pointer is skipped (reflect can't allocate it), and a type already on the current path is skipped, so embedding cycles terminate.
