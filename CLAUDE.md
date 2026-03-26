# PlanBuilder

Go CLI tool that creates implementation plans using Claude Code with Codex verification.

## Build Commands

- Build: `make build` (output: .bin/planbuilder)
- Test: `make test`
- Lint: `make lint`
- Format: `make fmt`
- Clean: `make clean`

## Project Structure

- `cmd/planbuilder/` - CLI entry point, go-flags option parsing, --init/--reset config scaffolding
- `pkg/config/` - Configuration loading with embedded defaults, layered merge (embedded -> global -> local -> CLI)
- `pkg/config/defaults/` - Embedded default config (INI) and prompt templates
- `pkg/executor/` - Claude and Codex CLI wrappers with stream-json parsing and rate limit detection
- `pkg/input/` - User input collection (fzf picker with numbered fallback, draft review with accept/revise/reject)
- `pkg/plan/` - Plan file naming (YYYY-MM-DD-slug.md) and writing
- `pkg/processor/` - Main orchestration (creation loop + verification loop), prompt building
- `pkg/progress/` - Timestamped file logging for Q&A, drafts, and verification
- `pkg/status/` - Signal constants (QUESTION, PLAN_DRAFT, PLAN_READY, FAILED)

## Code Style

- Use jessevdk/go-flags for CLI parsing
- Table-driven tests with testify
- 80%+ test coverage target
- Signal-based communication between components (<<<PLANBUILDER:SIGNAL>>> markers)
- Layered config: embedded defaults -> global (~/.config/planbuilder/) -> local (.planbuilder/) -> CLI flags
- Mock executors in tests - never call real Claude/Codex binaries

## Architecture

The tool runs two sequential loops:
1. Creation loop: Claude generates plan -> user reviews (accept/revise/reject) -> repeat until accepted
2. Verification loop: Codex reviews plan -> Claude fixes issues -> repeat until clean or max iterations
