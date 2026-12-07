# Context Fabric accuracy and cost review: Jev

Date: 2026-09-21

## Executive conclusion

Jev is a good fit as a bounded **System-1 decision service** in front of Context Fabric, not as the retrieval authority, answer generator, or authorization layer. The repository already has the right sparse-first direction: known IDs use direct reads, relational questions use bounded graph traversal, unknown seeds use PostgreSQL FTS, dense retrieval is gated, and AuthZ happens before hydration.

The highest-value integration is a **query/router and abstention gate** that decides:

- route: `get`, `brief`, `graph`, or `search`;
- whether a relationship question needs graph expansion;
- whether a search query is ambiguous or likely unsupported;
- whether the current packet is sufficient or needs one bounded refinement;
- whether to escalate to an expensive reranker/LLM or ask for access/clarification.

Keep the server's absolute caps and authorization path unchanged. Jev may recommend a narrower operation, never a broader scope, tenant, purpose, or permission.

## What the repository currently does well

- `internal/retrieval/retrieval.go` enforces organization matching, scope checks, delegation expiry/revocation, policy evaluation, mandatory filters, AuthZ `BatchCheck` before ledger hydration, tombstone checks, and graph endpoint filtering.
- ADR 0015 already specifies a bounded adaptive policy: three retrieval rounds maximum; direct get for known IDs; graph for seeded relational questions; FTS for unknown seeds; dense retrieval only after a held-out gate.
- `eval/retrieval/score.go` measures Recall@K, MRR, citation precision, abstention correctness, tool calls, approximate tokens, AuthZ checks, and latency percentiles.
- The canonical schema already carries `confidence` and `review_state` for derived records, and graph edges carry confidence.
- The graph report identifies `Server`, `mapping.go`, and `ApplicationService` as cross-community hubs, and recommends reviewing the large/low-cohesion server and mapping areas.

## Gaps that limit accuracy or cost efficiency

1. **The implemented search path is lexical-only.** `SearchCandidates` is called once and there is no visible query-intent classifier, reranker, or result-sufficiency scorer in the retrieval pipeline.
2. **The routing policy is documented but not represented as a typed runtime decision.** The harness must infer routes from prompts or caller behavior, which causes avoidable rounds and inconsistent behavior.
3. **The evaluation corpus is only five tasks.** It is useful as a smoke gate but insufficient for calibrating confidence thresholds or proving a material improvement.
4. **The evaluator records token estimates but not financial cost.** Add model/provider, input/output tokens, price-card version, and estimated cost per task/request.
5. **Confidence is mostly a data field, not an enforced decision contract.** Derived records and graph edges can carry confidence, but low-confidence derived knowledge needs explicit retrieval eligibility and abstention behavior.
6. **There is duplicated retrieval work in graph flows.** The seed is batch-authorized in `Graph`, then `visibleSubgraph` authorizes seeds again. Correctness is preserved, but this is a measurable latency/AuthZ cost opportunity.
7. **The graph report is stale relative to the checkout.** Its report says it was built from `eccf6fad`; current HEAD is `bb4f137d...`. Rebuild `graphify` before relying on its structural findings.

## Recommended Jev design

### 1. Add a `DecisionProvider` port

Keep the core provider-neutral:

```text
DecisionProvider.Decide(ctx, DecisionRequest) -> Decision

DecisionRequest:
  state: redacted query + bounded metadata
  questions:
    route: choice(get|brief|graph|search|clarify|abstain)
    relationship_question: noul
    known_identifier: noul
    needs_refinement: noul
    confidence/sufficiency: score or choice
```

The response must be typed, include probabilities/confidence, provider/model version, latency, usage, and a decision ID. Fail closed to the existing deterministic route; never fail open into broader retrieval.

### 2. Use Jev before retrieval, not after authorization

The safe order is:

```text
authenticate -> resolve org/purpose/delegation -> deterministic scope/policy gate
-> Jev route decision over redacted query + allowed metadata
-> server validates route and applies caps
-> scoped lexical/graph retrieval
-> exact AuthZ BatchCheck -> hydrate -> policy/redaction
```

Do not send raw evidence, unauthorized snippets, tenant-wide candidate lists, or hidden resource metadata to a third-party Jev endpoint. Prefer local deterministic route rules first; call Jev only when intent is ambiguous or the next round would otherwise invoke an expensive model.

### 3. Make Jev a gate, not a source of truth

- `route=graph` cannot change `Depth > 4`, `MaxNodes > 200`, predicates, organization, or purpose.
- `route=search` cannot widen filters.
- `abstain` must return an empty/clarification/access-request outcome, not a guessed answer.
- Low confidence or near-tied choice probabilities should trigger one clarification/refinement or abstention.
- Authorization, tombstones, policy, and provenance remain entirely inside Context Fabric.

### 4. Use typed choices rather than free-form prompts

A single Jev call can classify route, domain, urgency, and whether the user supplied an identifier. Only request fields needed for the current decision; omit branch-specific questions to reduce input/output tokens. Cache decisions by a privacy-safe hash plus model/prompt/profile version, with short TTL and no cache bypass for AuthZ.

### 5. Do not use Jev for every retrieval request

Recommended initial policy:

- deterministic known ID / explicit `context.get`: no Jev;
- explicit graph tool call with a seed: no Jev;
- simple lexical query with one clear intent: no Jev;
- ambiguous natural-language query, possible multi-hop question, or low-confidence first result: Jev;
- expensive answer synthesis/reranking: only after Jev says evidence is sufficient and a policy-approved expensive model is justified.

This preserves cost savings even if Jev is inexpensive: zero calls are cheaper than cheap calls.

## Accuracy improvements beyond Jev

1. Expand the held-out corpus to at least 100-300 labeled tasks across direct lookup, aliases, multi-hop relations, temporal questions, negative/abstention cases, cross-tenant denial, prompt injection, and low-quality derived facts.
2. Add route accuracy, clarification accuracy, unsupported-query detection, calibration error/Brier score, citation coverage, and task-completion judgment to the evaluator.
3. Add a cheap deterministic lexical score plus optional Jev intent score before any dense retrieval. Enable dense/reranking only when paired evaluation proves Recall@K/nDCG gain under cost and latency SLOs.
4. Add query/result deduplication and a candidate budget: retrieve a small scoped candidate set, then rerank only the top N rather than sending whole packets to a large model.
5. Treat `confidence` and `review_state` as retrieval metadata: unreviewed inferred facts may support discovery but should not outrank source-of-truth records for consequential briefs.
6. Add an explicit `sufficiency` decision after retrieval using only already-authorized, citation IDs and bounded snippets; if insufficient, allow exactly one refinement or depth-2 expansion.
7. Avoid duplicated AuthZ calls in graph execution by returning the seed authorization result to `visibleSubgraph`, while retaining a test that proves no unauthorized seed can enter the traversal.

## Cost controls

- Use Jev for one batched typed decision, not multiple binary calls.
- Send normalized query text and minimal allowed metadata, not full context.
- Cache deterministic route decisions and safe result metadata with versioned keys.
- Keep embeddings opt-in, hash-deduplicated, async, and limited to retrieval-safe summaries/chunks.
- Record actual input/output tokens and provider price-card version on every model decision.
- Set per-request and per-tenant budgets; stop after three retrieval rounds.
- Use a cheap model only for ambiguity/sufficiency; reserve frontier models for high-value synthesis or unresolved cases.
- Do not use Jev for authorization, deletion, compliance, or financial approval decisions.

## Rollout plan

1. Add the provider interface, deterministic fallback, decision audit metadata, and cost instrumentation without changing retrieval semantics.
2. Run Jev in shadow mode against the expanded corpus; compare route accuracy, abstention, Recall@K/MRR, latency, tokens, and cost against the deterministic harness.
3. Enable Jev only for ambiguous queries behind a feature flag and confidence thresholds selected from calibration data.
4. Add sufficiency/refinement gating after proving no regression in citation precision or abstention correctness.
5. Re-evaluate dense retrieval/reranking separately; do not attribute any gain to Jev unless the ablation isolates it.

## External references

- TypeSafe API reference: https://docs.typesafe.ai/api
- TypeSafe System One concept: https://docs.typesafe.ai/concepts/system-one
- TypeSafe choice primitive: https://docs.typesafe.ai/primitives/choice
- TypeSafe noul primitive: https://docs.typesafe.ai/primitives/noul
- Context Fabric ADR 0015: `docs/adr/0015-sparse-first-retrieval-and-portable-mcp.md`
- Context Fabric routing: `docs/operations/retrieval-routing.md`
- Context Fabric evaluation: `docs/operations/retrieval-evaluation.md`

## Verification notes

Repository inspection was performed at HEAD `bb4f137d78d4ff5e67a58f35a73f551bf2f5a030`. The working tree was clean at inspection time. Go tests could not be executed in this environment because `go` is not installed; this review therefore makes no claim about current test pass status.
