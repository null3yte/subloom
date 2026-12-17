# Project Agent Guidelines (`subloom`)

This repository is a Go library (`github.com/null3yte/subloom`). Follow these rules on every task.

---

## 1. Workflow & Tooling

### Git Worktrees
- **Substantial / multi-commit work** (features, refactors, multi-file bug fixes): create a dedicated Git worktree inside `.worktrees/<branch-name>` under the project root so the main working tree stays clean. Never create worktrees outside the repo (`../`).
- **Tiny, single-commit changes** (a few lines, config tweaks, docs): do **not** create a worktree — it is unnecessary overhead.

### End-of-Task Quality Pass
1. **Do NOT run `golangci-lint` repeatedly while developing** — it is slow and interrupts flow. Finish implementing the core logic and tests first.
2. When implementation is complete, run the final cleanup pass in order:
   - `go fix ./...` — modernizes code and applies `//go:fix` replacements for deprecated APIs.
   - **`gopls` diagnostics/hints** — review LSP/IDE hints carefully; `gopls` often suggests semantic or logic-level improvements (e.g., better standard-library functions) that neither `go fix` nor `golangci-lint` catches.
   - `golangci-lint fmt ./...` — applies the configured formatters (`gofumpt`, `goimports`) automatically.
   - `golangci-lint run --fix ./...` — runs once at the end, auto-fixing everything fixable before reporting any remaining manual issues.

---

## 2. Testing — Zero-Bug Confidence

- **Testing is critical in this repository.** Treat the test suite as a complete proof of correctness: once tests are written and pass, there should be high confidence that **no bugs remain** in the implementation. Superficial or happy-path-only tests are unacceptable.
- **Prioritize path coverage over line/statement coverage.** A high line-coverage percentage (e.g., 80% or even 100%) does **not** prove correctness: `go test -cover` only checks whether statements executed, not whether all branch combinations and interacting input paths were tested.
- **Be exhaustive with paths, boundaries, and failure modes** in table-driven tests:
  - Cover every meaningful branch combination, state transition, and error path.
  - Test boundary and degenerate inputs (`nil`, zero values, empty slices/strings, min/max limits, off-by-one values, malformed inputs, context cancellation/timeouts).
  - Assert exact outcomes and exact predefined errors (`errors.Is` / `errors.AsType` — never `errors.As`) — never settle for weak checks like `err != nil`.
- **Verify concurrency and resilience:** run tests with `-race` (`go test -race ./...`), check for goroutine leaks (`goleak`) when spawning goroutines, and use `Fuzz*` tests or mutation testing (`gremlins`) on non-trivial logic to prove that no hidden edge case or weak assertion slipped through.

---

## 3. Architecture & Code Standards

### Error Handling
- **Predefined errors are mandatory.** Because `subloom` is used as a library, callers depend on a stable, documented error contract (`errors.Is` / `errors.AsType` — never legacy `errors.As`).
- Never leak raw, unmapped errors from third-party packages or the Go standard library across package boundaries. Define package errors in `errors.go` and wrap/translate external errors into those predefined errors.

### Composition & Comments
- Break responsibilities into small, independent structs, compose them via embedding, and use interfaces for polymorphism.
- Keep comments clear, natural, and focused on explaining the non-obvious *why* rather than restating the *what*, with proper Go doc comments on exported APIs.

### Dependency Injection
- Wire dependencies explicitly via constructors (accept interfaces, inject stores, clients, etc.). Avoid package-level mutable state and `init()` side effects.

---

## 4. Package Documentation

- Every important/public package MUST include a `README.md` inside its directory covering:
  - Package purpose and overview
  - Public API (exported types, constructors, functions/methods) with concise usage examples
  - **All predefined errors** the package can return and when callers should expect them
