---
name: formal-verify
description: >-
  Run bounded exhaustive formal verification against go-sqllexer's lexer,
  obfuscator, normalizer, and ObfuscateAndNormalize pipeline. Use when editing
  sqllexer.go, sqllexer_utils.go, obfuscator.go, normalizer.go,
  obfuscate_and_normalize.go, or is_predicate.go.
---

# Formal verify `go-sqllexer`

This skill runs the bounded exhaustive verification tests in `formal_verify_test.go` (build tag `formalverify`) directly against the Go package.

`go-sqllexer` is a single-threaded string and token transformer with byte-level UTF-8 rules. Go has no production code-level verifier for Go 1.25 standard library packages. Running exhaustive byte sweeps, automatic byte equivalence-class discovery, an explicit-state BFS explorer, and an exhaustive specification oracle directly on the compiled Go code avoids model drift and runs in under one second with only `go >= 1.25`.

## Coverage record

- Sync commit: `2677103dd0cabdc3b62bbaf2464a460bd6218126` (v0.2.7)
- Covered files:
  - `sqllexer.go`: `Lexer.Scan`, `lookAhead`, `peek`, `nextBy`, `next`, `matchAt`, `scanNumberWithLeadingSign`, `scanNumber`, `scanNumberic`, `scanDecimalNumber`, `scanHexNumber`, `scanBinaryNumber`, `scanPrefixedOctalNumber`, `scanOctalNumber`, `scanStringWithDelimiter`, `stringBackslashEscapes`, `hasPostgresEscapeStringPrefix`, `isOracleQuotedStringStart`, `scanOracleQuotedString`, `scanIdentifier`, `scanIdentifierRest`, `skipQuotedIdentifierPart`, `scanDoubleQuotedIdentifier`, `scanDoubleQuotedIdentifierComponent`, `scanMySQLQualifiedIdentifierComponent`, `checkForSpacesInIdentifier`, `compactMySQLQualifiedIdentifier`, `scanOperator`, `scanSingleLineComment`, `scanMultiLineComment`, `scanDollarQuotedString`, `scanPositionalParameter`, `scanBindParameter`, `scanSystemVariable`, `scanUnknown`, `emit`
  - `sqllexer_utils.go`: `getDBMSFromAlias`, `buildCombinedTrie`, `extractContext`, `replaceDigits`, `trimQuotes`, `isEOF`, `isIdentifier`, `isUnquotedIdentifier`, `isOperator`, `isPunctuation`, `isValueToken`
  - `obfuscator.go`: `Obfuscator.Obfuscate`, `Obfuscator.ObfuscateTokenValue`
  - `normalizer.go`: `Normalizer.Normalize`, `normalize`, `normalizeToken`, `collectMetadata`, `normalizeSQL`, `headState`, `trackCastParens`, `isObfuscatedValueGroupable`, `shouldStripIdentifierQuotes`, `appendSpace`, `metadataSet.addMetadata`
  - `obfuscate_and_normalize.go`: `ObfuscateAndNormalize`
  - `is_predicate.go`: `isPredicateContext.keep`, `isPredicateContext.advance`, `canonicalizeISLiteral`

### Check whether a change touches verified code

Run this command:

```sh
	git diff --name-only 2677103dd0cabdc3b62bbaf2464a460bd6218126 -- \
		sqllexer.go sqllexer_utils.go obfuscator.go normalizer.go \
		obfuscate_and_normalize.go is_predicate.go
```

If git prints any of those files, run the verification commands below.

## Run the checks

Run the full formal verification suite:

```sh
	go test -tags=formalverify -v -run '^TestFormalVerify' .
```

Run a single check:

```sh
	go test -tags=formalverify -v -run '^TestFormalVerifyExhaustiveBytes$' .
	go test -tags=formalverify -v -run '^TestFormalVerifyTokenComposition$' .
	go test -tags=formalverify -v -run '^TestFormalVerifyNormalizerBFS$' .
	go test -tags=formalverify -v -run '^TestFormalVerifyISPredicateOracle$' .
	go test -tags=formalverify -v -run '^TestFormalVerifyPipelineLaws$' .
```

Normal `go test ./...` does not compile `formal_verify_test.go`. Concurrency and consumer contract tests live in regular `*_test.go` files and run under `go test -race ./...`.

## Properties and bounds

1. `TestFormalVerifyExhaustiveBytes` checks termination, cursor bounds, lossless byte partitioning, `hasQuotes` hygiene, and UTF-8 rune integrity across all 256 single bytes (including NUL `0x00`), all 65,536 2-byte pairs across 7 DBMS modes (458,752 runs), all length-3 strings over 23 auto-discovered byte equivalence classes (85,169 runs), all length 1 to 4 strings over 15 core delimiter symbols (354,375 runs), all length 1 to 3 strings over 20 symbols including NUL (58,940 runs), 24 Unicode categories across 9 SQL contexts, and 12 malformed UTF-8 inputs.
2. `TestFormalVerifyNormalizerBFS` runs an explicit-state BFS explorer over `Normalizer`'s real internal control state (`headState`, `groupablePlaceholder`, `colonCtx`, `castParens`, `pendingAlias`, `inTableList`, `lastValueToken`, output tail) to fixpoint up to depth 10, verifying metadata-collection purity, `StatementMetadata.Size` accounting, `headState` buffer routing, placeholder grouping invariants, `castParens` nesting across depths 61 to 70, and `$func$` DBMS propagation.
3. `TestFormalVerifyISPredicateOracle` checks all 37,448 length 1 to 5 PostgreSQL token sequences against an independent 3-state specification oracle and checks that non-PostgreSQL dialects ignore `WithKeepISPredicate(true)`.
4. `TestFormalVerifyPipelineLaws` verifies universal laws (lexer soundness, obfuscate idempotence, single-pass vs two-pass equivalence, metadata-collection purity, metadata accounting, multi-CTE exclusion, balanced delimiter conservation, backing-array non-pinning, and prefix truncation safety) across all 373 `testdata/` queries plus every-byte-offset secret non-leakage on 19 multi-dialect queries.
5. `TestFormalVerifyTokenComposition` checks the algebraic law `Scan(A + B) == Scan(A) ++ Scan(B)`, literal non-leakage, and comment stripping across the full Cartesian product of 38 canonical SQL token classes (keywords, identifiers, MySQL introducers, literals, signed and scientific numbers, bind and positional parameters, bare `?`, operators, JSON operators, punctuation, and comments) across all 7 DBMS modes, plus nested multiline comment depth invariance for PostgreSQL, SQL Server, and IBM Db2.

## Triage failures

1. Replay the minimal counterexample directly against the Go API.
2. Classify each real violation into one of three tiers. Never weaken a property to silence a failure.
   - Tier 1 (Real SQL bug). Fails on `testdata/` or lifts from a minimal token sequence to valid SQL that a database executes.
   - Tier 2 (Defensive robustness bug). Panics, stalls, drops bytes, leaks memory, or over-advances on raw, malformed, or truncated input.
   - Tier 3 (Internal invariant smell). Real internal state divergence on non-SQL input that does not lift to valid SQL today.
3. Update `formal_verify_test.go` only when a promise changed on purpose and is backed by commit history, doc comments, changelog notes, and unit tests.
4. Move the sync commit forward only after reviewing every diff to covered files and confirming the suite passes. When commits land without rechecking, run `/maintain-formal-verification` (`.agents/skills/maintain-formal-verification/SKILL.md`).

## What is not covered

- Unbounded proofs for arbitrary input sizes. Go has no deductive verifier for Go 1.25 standard library code.
- Full SQL parser AST equivalence. `go-sqllexer` is a streaming lexer that handles truncated queries parsers reject and uses 1-token table indicators.
- Downstream wrapper code in `datadog-agent/pkg/obfuscate` or `opentelemetry-collector-contrib`. Circular Go module dependencies prevent importing those packages here.
