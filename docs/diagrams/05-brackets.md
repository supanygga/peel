# Diagram 5 · Parsing `items[0][name]` into slices and maps

Example: ``Items []Item `peel:"query=items"` `` with `?items[0][name]=pen&items[0][qty]=2&items[1][name]=ink`

```mermaid
flowchart TD
    subgraph parse["1 · Keys → tree (query is already parsed once)"]
        A["take keys whose root is the tag key items:<br/>items · items[] · items[…] — nothing inferred"] --> B{"key syntax ok?<br/>structured value needs brackets: items[0][name]<br/>[] only at the end, nothing after ]"}
        B -->|no| ERR["ErrWrongForm"]
        B -->|yes| C["drop a trailing [], insert path into tree<br/>items → 0 → name = [pen]<br/>items → 0 → qty = [2]<br/>items → 1 → name = [ink]"]
        C --> CF{"node is both a leaf and a branch,<br/>or sent as both k and k[]?"}
        CF -->|yes| ERR
    end

    CF -->|no| FILL

    subgraph fill["2 · Tree + field type → value (recursive)"]
        FILL{"type of this node"}
        FILL -->|slice| S0{"leaf?"}
        S0 -->|"yes: tags=a&tags=b or tags[]=a"| LS["elements must have a converter<br/>one value per element"]
        S0 -->|no| S1{"children are plain<br/>integers 0, 1, 2 …?"}
        S1 -->|no| ERR2["ErrBadIndex"]
        S1 -->|yes| S2{"exactly 0..n-1,<br/>no gaps?"}
        S2 -->|no| ERR2
        S2 -->|yes| S3["make slice of n<br/>n ≤ number of keys, checked before allocating"] --> REC["recurse into each child"]
        FILL -->|map| M1["each child key → map key type<br/>via string converter (diagram 4)<br/>two keys → one map key: ErrMultipleValues"] --> REC
        FILL -->|struct| ST["child key → inner field by json name<br/>exact case; unknown inner key → ignored"] --> REC
        FILL -->|"leaf: scalar"| LF["values → diagram 4<br/>several values for a scalar → ErrMultipleValues"]
        FILL -->|"key deeper than the type"| ERR3["ErrWrongForm"]
        REC --> FILL
    end
```

Two passes: first the keys are turned into a tree, then the tree is walked together with the field type. Nothing is allocated until the indices of a slice are known to be exactly `0..n-1`, so the size of the request bounds memory.
A slice of scalars takes one of three forms, `tags=a&tags=b`, `tags[]=a&tags[]=b` or `tags[0]=a&tags[1]=b`, and only one per request. Inside a structured value it's the same: `items[0][tags]=a`, `items[0][tags][]=a` or `items[0][tags][0]=a`.
Structs, slices of structs and maps always need explicit indices or keys: `items=x`, `items[]=x` and `items[][name]=x` are errors.
All these errors wrap `ErrInvalidRequest`.
