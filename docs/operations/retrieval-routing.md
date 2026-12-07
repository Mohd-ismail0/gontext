# Bounded adaptive retrieval routing (ADR 0015)

Planning stays in the **agent harness**, not an LLM inside Context Fabric. The server AuthZ-gates every tool call and enforces absolute caps.

## Deterministic routing (max 3 retrieval rounds)

1. **Known resource ID** → `context.get` (or `context.brief` when a summary is enough).
2. **Relationship question with a seed** → `context.graph` with `depth=1`, `max_nodes≤50`.
3. **Unknown seed** → ranked `context.search` (Postgres FTS on thin projection).
4. **Insufficient evidence** → one query refinement **or** one depth-2 graph call (not both in the same round unless citations are empty).
5. **Stop** or call `context.request_access` after at most **three** retrieval rounds.

## Absolute server caps (not overridable by skills)

| Cap | Value |
|-----|-------|
| Graph depth | 0–4 (default 1) |
| Graph max_nodes | 1–200 (default 50; seed retained) |
| Search max_items | ≤50 |
| Dense/hybrid fusion | Disabled until held-out eval gate |

## Truncation

When `truncated=true`, `next_cursor` is a **signal only**. Resume pagination is not guaranteed in v1—re-query with adjusted `depth` / `max_nodes` / `predicates` / query text.

## Security non-negotiables

- Skills and prompts are **not** an authorization boundary.
- Tags/filters AND-narrow only; they never grant access.
- AuthZ `can_read` BatchCheck runs before ledger hydration.
- Graph edges require **both** endpoints to survive AuthZ + purpose policy.
- Tenant scope comes from validated identity context. Any explicitly supplied tenant selector must not supersede it.

## Backend and evaluation notes

MCP `context.search` and REST `context:search` share the application search path. V1 uses PostgreSQL full-text search (FTS) over a thin projection; it is lexical retrieval, not vector or hybrid search. Do not change per-tenant text-search configuration or query parser merely to improve harness compatibility. Evaluate those separately on a representative multilingual corpus and query set, measuring recall@k, precision@k, MRR/nDCG, latency, and authorization leakage. Compare alternatives such as `websearch_to_tsquery` against the existing parser, preserve tenant and OpenFGA filters, and require a migration/backfill plus rollback plan for index changes. Record measured results under `eval/retrieval/` before changing routing or ranking.

MCP retrieval tools are for interactive, read-only context. Use authenticated REST for explicit ingestion and source management. CloudEvents intake remains authenticated, source-bound, idempotent, and HMAC-checked where configured. A context packet, skill, or graph edge is never an access grant or authority for an agent to take external action. `context.request_access` creates a pending audited request only; this compatibility work adds no approval or delegation-grant lifecycle.

For browser-based clients, set `MCP_ALLOWED_ORIGINS` to exact origins; leave it unset for native/headless clients. Never enable wildcard CORS on the authenticated tenant-aware endpoint.
