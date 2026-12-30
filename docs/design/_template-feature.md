# Feature: <name>

| | |
|---|---|
| Status | Draft / Accepted / Implemented / Superseded |
| Owner | <GitHub handle> |
| Verified against | `<commit sha>` (the commit this document was last checked against the code) |
| Issues | <links> |
| Related | <links to ADRs, reference pages, other features> |

## 1. Summary

Two or three sentences: what this is and who it is for.

## 2. Goals and non-goals

## 3. Decision

What we chose. Link the ADR for the reasoning rather than repeating it.

## 4. Flow

```mermaid
sequenceDiagram
    participant B as Browser
    participant A as Castrarium
    B->>A: request
    A-->>B: response
```

*Caption: what the diagram shows.*

## 5. Data

Link to [`reference/data-model.md`](../reference/data-model.md) for tables. Describe only what is specific to this feature.

## 6. API

Link to the reference. List only the routes this feature adds, with who may call them.

## 7. Security

## 8. Configuration

Link to the configuration reference. Do not restate defaults here.

## 9. Tests

## 10. Open questions
