---
name: maintain-formal-verification
description: >-
  Bring go-sqllexer's formal verification tests and formal-verify skill back in
  sync after merges, refactors, or feature additions. Use for
  /maintain-formal-verification or after covered files change without rechecking.
disable-model-invocation: true
---

# Maintain formal verification

A verification test only proves properties of the code it covers. When `go-sqllexer` adds a DBMS dialect, lexer branch, option, or normalizer state field without updating `formal_verify_test.go`, a passing run can miss the new code.

This skill works with any agent runner and depends only on files in this repository and `go >= 1.25`.

## Outcomes

Assign each check in `formal_verify_test.go` one outcome:

- **in sync.** No change since the sync commit alters what the check covers, and the result matches the baseline.
- **updated.** The code changed, the test file covers the new code or updated promise, and the check passes after proving it can fail.
- **bug.** The check matches the current code's promise, and the code breaks it.
- **blocked.** The check could not be updated or run. State why.

A check can be both **updated** and **bug** when covering new code exposes a product bug.

## Edit scope

- Edit only `formal_verify_test.go`, `.agents/skills/formal-verify/SKILL.md`, and this file.
- Do not edit product code unless the user asks for fixes.
- Do not weaken a property or shrink a bound to make a failing check pass.
- Put verification updates in a separate commit from product fixes.

## Procedure

### 1. Read the current verification state

Read `.agents/skills/formal-verify/SKILL.md` to get the sync commit, covered files, bounds, and baseline. Read `formal_verify_test.go` to inspect `allDBMS`, alphabets, option matrices, and assertions.

If no sync commit is recorded, run this command and report that you used it as fallback:

```sh
	git log -n 1 --format=%H -- formal_verify_test.go .agents/skills/formal-verify/SKILL.md
```

### 2. Run the current suite before editing

```sh
	go test -race ./...
	go test -tags=formalverify -v -run '^TestFormalVerify' .
```

Record the pass or fail state of each check without classifying failures yet.

### 3. Audit every change since the sync commit

Run these commands:

```sh
	git log --oneline <sync-commit>..HEAD -- '*.go' ':!*_test.go'
	git diff --name-status <sync-commit>..HEAD -- '*.go' ':!*_test.go'
	git diff <sync-commit>..HEAD -- \
		sqllexer.go sqllexer_utils.go obfuscator.go normalizer.go \
		obfuscate_and_normalize.go is_predicate.go
```

Classify each code change into one of four buckets:

1. **No effect.** Formatting, comments, or refactoring that does not alter verified behavior.
2. **Verification drift.** A new `DBMSType`, `TokenType`, scanner branch, option, or stateful struct field that `formal_verify_test.go` does not exercise yet.
3. **Intentional promise change.** A documented behavior change backed by commit messages, `CHANGELOG.md`, doc comments, and unit tests.
4. **Bug candidate.** A behavior change with no evidence of an intentional promise change, or a previously open bug that was fixed.

### 4. Update `formal_verify_test.go` from the code

Update `formal_verify_test.go` for every drift item and intentional promise change before rerunning. Keep `//go:build formalverify` on line 1 and keep all bounds at least as strong as before. If you must shrink a bound to keep runtime short, state the old bound, the new bound, and the reason.

### 5. Rerun, classify failures, and prove passing checks can fail

Run:

```sh
	go test -tags=formalverify -v -run '^TestFormalVerify' .
```

- For each failure, replay the counterexample directly against the Go API. If the test assumption is wrong, fix `formal_verify_test.go` and explain why. If the violation is real, classify it as **bug** with a realizability tier:
  - Tier 1 (Real SQL bug). Fails on `testdata/` or lifts to valid SQL that a database executes.
  - Tier 2 (Defensive robustness bug). Panics, stalls, drops bytes, leaks memory, or over-advances on raw, malformed, or truncated input.
  - Tier 3 (Internal invariant smell). Internal state divergence on non-SQL input that does not lift to valid SQL today.
- For each updated passing check, introduce a temporary break in product code that removes the guarded check, confirm the test fails, and revert the product file with `git checkout -- <file>`. Confirm `git diff -- '*.go' ':!formal_verify_test.go'` is empty.

### 6. Update `.agents/skills/formal-verify/SKILL.md`

Update the covered files, bounds, and baseline status. Advance the sync commit to `git rev-parse HEAD` only if no check is **blocked**. Re-run the commands in `.agents/skills/formal-verify/SKILL.md` once end to end.

## Report format

For each check, report:

1. Outcome (`in sync`, `updated`, `bug`, or `blocked`) and commits reviewed.
2. What changed in `formal_verify_test.go` and why.
3. Rerun result and the temporary break used to prove updated passing checks can fail.
4. Bugs with minimal counterexample, realizability tier, one-sentence harm, and introducing commit.
5. Remaining gaps outside the verified bounds.
