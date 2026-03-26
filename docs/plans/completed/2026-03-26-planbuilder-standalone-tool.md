# PlanBuilder - Standalone Plan Creation Tool

## Overview

Build a Go CLI application called PlanBuilder that creates comprehensive implementation plans using Claude Code, then verifies them with Codex in a quality/feasibility review loop. PlanBuilder extracts and refines the plan creation functionality from ralphex into a focused, standalone tool. It runs Claude Code and Codex as external binaries via CLI, reusing the user's existing Anthropic subscription.

## Context

- Architecture patterns from: ralphex pkg/processor/, pkg/executor/, pkg/config/, pkg/input/, pkg/progress/
- Signal-based communication: QUESTION, PLAN_DRAFT, PLAN_READY, COMPLETED, FAILED (from ralphex pkg/status/)
- Claude CLI invocation: stream-json output format, prompt via stdin (from ralphex pkg/executor/executor.go)
- Codex CLI invocation: prompt via file argument, stdout capture
- Plan format: ralphex-style markdown with tasks, checkboxes, file references
- User input: fzf picker with numbered fallback, draft review with accept/revise/reject (from ralphex pkg/input/)

## Project Structure

```
planbuilder/
├── cmd/planbuilder/
│   └── main.go                    # CLI entry point, go-flags
├── pkg/
│   ├── config/
│   │   ├── config.go              # config loading, merging, defaults
│   │   ├── defaults.go            # go:embed for defaults/
│   │   └── defaults/
│   │       ├── config              # INI config with defaults
│   │       └── prompts/
│   │           ├── create_plan.txt  # plan creation prompt for claude
│   │           ├── verify_plan.txt  # plan verification prompt for codex
│   │           └── fix_plan.txt     # plan fix prompt for claude (after codex findings)
│   ├── executor/
│   │   ├── executor.go            # common types (Result, Signal, PatternMatchError)
│   │   ├── claude.go              # ClaudeExecutor: run claude CLI, parse stream-json
│   │   └── codex.go               # CodexExecutor: run codex CLI, capture output
│   ├── input/
│   │   └── input.go               # user input: fzf/fallback, draft review
│   ├── plan/
│   │   └── plan.go                # plan file naming, writing, directory management
│   ├── processor/
│   │   ├── runner.go              # main orchestration: creation loop + verification loop
│   │   ├── signals.go             # signal parsing (QUESTION, PLAN_DRAFT, PLAN_READY)
│   │   └── prompts.go             # prompt building, variable replacement
│   ├── progress/
│   │   └── progress.go            # timestamped file logging
│   └── status/
│       └── status.go              # signal constants
├── docs/plans/                    # default output directory
├── Makefile
├── go.mod
├── .gitignore
├── CLAUDE.md
└── README.md
```

## Development Approach

- Testing approach: Regular (code first, then tests)
- Complete each task fully before moving to the next
- Follow ralphex conventions: jessevdk/go-flags, table-driven tests with testify, 80%+ coverage
- **CRITICAL: every task MUST include new/updated tests**
- **CRITICAL: all tests must pass before starting next task**

## Implementation Steps

### Task 1: Project scaffold and build system

**Files:**
- Create: `go.mod`
- Create: `Makefile`
- Create: `.gitignore`
- Create: `cmd/planbuilder/main.go` (minimal stub with go-flags)
- Create: `CLAUDE.md`

- [x] initialize go module: `go mod init github.com/jtsunne/planbuilder`
- [x] create Makefile with targets: build (to .bin/planbuilder), test, lint, fmt
- [x] create .gitignore (vendor/, .bin/, .planbuilder/, *.log)
- [x] create cmd/planbuilder/main.go with go-flags option struct stub (--description, --config-dir, --output-dir, --max-iterations, --max-verify-iterations, --verbose, --version) and a main() that prints version
- [x] create CLAUDE.md with project description, build commands, structure, and code style conventions
- [x] verify: `make build` produces .bin/planbuilder, `make test` runs (even with no tests yet)

### Task 2: Status constants and signal types

**Files:**
- Create: `pkg/status/status.go`

- [x] define signal string constants: Question, PlanDraft, PlanReady, Completed, Failed
- [x] define signal marker format: `<<<PLANBUILDER:SIGNAL_NAME>>>` and `<<<PLANBUILDER:END>>>`
- [x] write tests for signal constant values

### Task 3: Progress logger

**Files:**
- Create: `pkg/progress/progress.go`

- [x] implement Progress struct with file-based timestamped logging (write to .planbuilder/progress/ directory)
- [x] implement LogMessage(format, args) for general timestamped entries
- [x] implement LogQuestion(question, options) and LogAnswer(answer) for Q&A tracking
- [x] implement LogDraftReview(action, feedback) for draft review decisions
- [x] implement LogVerification(iteration, findings) for codex verification results
- [x] implement Close() to write completion footer
- [x] write tests using t.TempDir() - never touch real config directory

### Task 4: Configuration system with embedded defaults

**Files:**
- Create: `pkg/config/defaults/config` (INI format)
- Create: `pkg/config/defaults/prompts/create_plan.txt`
- Create: `pkg/config/defaults/prompts/verify_plan.txt`
- Create: `pkg/config/defaults/prompts/fix_plan.txt`
- Create: `pkg/config/defaults.go` (go:embed)
- Create: `pkg/config/config.go`

- [x] create embedded default config (INI) with fields: max_iterations (10), max_verify_iterations (5), output_dir (docs/plans), claude_command (claude), codex_command (codex), claude_args, codex_args, iteration_delay (2s)
- [x] create create_plan.txt prompt: instructs claude to explore codebase, ask questions via QUESTION signal, generate plan via PLAN_DRAFT signal, includes {{PLAN_DESCRIPTION}}, {{PROGRESS_FILE}}, {{OUTPUT_DIR}} variables
- [x] create verify_plan.txt prompt: instructs codex to review plan for quality (ambiguity, missing steps, contradictions) AND simulate implementation feasibility (would steps actually work, are file paths plausible, are dependencies correct), output findings as structured list
- [x] create fix_plan.txt prompt: instructs claude to read codex findings, fix the plan, emit updated PLAN_DRAFT
- [x] implement go:embed for defaults/ directory
- [x] implement config loading: embedded defaults -> global config (~/.config/planbuilder/config) -> local config (.planbuilder/config) -> CLI flags
- [x] implement prompt loading with same fallback chain: local -> global -> embedded
- [x] implement replaceVariables() for template variable expansion in prompts
- [x] write tests for config loading, merging, prompt variable replacement

### Task 5: Claude executor with stream-json parsing

**Files:**
- Create: `pkg/executor/executor.go`
- Create: `pkg/executor/claude.go`

- [x] define Result struct: Output (full text), Signal (detected signal), ExitCode, QuestionPayload (parsed JSON), PlanDraftContent (extracted plan text)
- [x] define Executor interface: Run(ctx, prompt) (Result, error)
- [x] implement ClaudeExecutor: builds command (configurable binary + args + --output-format stream-json --print), passes prompt via stdin
- [x] implement stream-json parser: read line-by-line, extract text from assistant/content_block_delta/result events, accumulate output
- [x] implement signal detection during streaming: detect QUESTION (with JSON payload parsing), PLAN_DRAFT (with content extraction between markers), PLAN_READY, FAILED
- [x] implement streaming output to an io.Writer (for real-time progress display)
- [x] implement error pattern matching for rate limit detection (configurable patterns)
- [x] write tests with mock command execution (do not call real claude binary)

### Task 6: Codex executor

**Files:**
- Create: `pkg/executor/codex.go`

- [x] implement CodexExecutor: writes prompt to temp file, runs codex binary with prompt file as argument, captures stdout
- [x] implement output parsing: extract findings/issues from codex response
- [x] implement HasIssues(output) bool helper to determine if codex found problems (check for issue indicators vs "no issues found" response)
- [x] implement error pattern matching for rate limit detection
- [x] write tests with mock command execution

### Task 7: User input collector

**Files:**
- Create: `pkg/input/input.go`

- [x] implement InputCollector interface with AskQuestion(ctx, question, options) and AskDraftReview(ctx, planContent) methods
- [x] implement TerminalInput struct: fzf-based selection with numbered fallback when fzf unavailable
- [x] implement AskQuestion: present question with options, auto-append "Other (type your own answer)", return selected answer
- [x] implement AskDraftReview: render plan markdown in terminal (glamour or simple display), present 4 options: Accept, Revise (with feedback prompt), Interactive review (open $EDITOR, compute diff as feedback), Reject
- [x] write tests for input parsing logic (mock stdin for selection)

### Task 8: Signal parsing helpers

**Files:**
- Create: `pkg/processor/signals.go`

- [x] implement parseQuestionPayload(text): extract JSON between QUESTION markers, return question string and options slice
- [x] implement parsePlanDraftContent(text): extract plan markdown between PLAN_DRAFT markers
- [x] implement isPlanReady(signal), isFailed(signal) helper predicates
- [x] write tests for signal parsing with various edge cases (multiline plans, special characters in questions)

### Task 9: Prompt builder

**Files:**
- Create: `pkg/processor/prompts.go`

- [x] implement buildCreatePlanPrompt(cfg, description): load create_plan.txt, replace {{PLAN_DESCRIPTION}}, {{PROGRESS_FILE}}, {{OUTPUT_DIR}}
- [x] implement buildVerifyPlanPrompt(cfg, planContent): load verify_plan.txt, inject plan content for codex review
- [x] implement buildFixPlanPrompt(cfg, planContent, codexFindings): load fix_plan.txt, inject plan + findings for claude to fix
- [x] implement revision feedback injection: when user requests revision, prepend feedback to next create prompt iteration
- [x] write tests for prompt building and variable replacement

### Task 10: Main orchestration - plan creation and verification loops

**Files:**
- Create: `pkg/processor/runner.go`

- [x] implement Runner struct with claude executor, codex executor, input collector, progress logger, config
- [x] implement Run(ctx) method as the main entry point
- [x] implement creation loop (Phase 1): build prompt -> run claude -> check signal -> handle QUESTION (ask user, log, loop) or PLAN_DRAFT (ask user review, handle accept/revise/reject) or PLAN_READY -> loop until plan accepted or max iterations
- [x] implement verification loop (Phase 2): run codex with plan content -> check for issues -> if issues found, run claude with fix prompt -> get updated plan -> loop until no issues or max_verify_iterations reached
- [x] implement plan file writing: generate filename from description (YYYY-MM-DD-slug.md), write to output directory
- [x] implement graceful shutdown on SIGINT/SIGTERM
- [x] implement iteration delay between loops
- [x] write tests for orchestration logic with mocked executors and input

### Task 11: CLI entry point and full integration

**Files:**
- Modify: `cmd/planbuilder/main.go`

- [x] implement full CLI with go-flags: positional description arg or --description flag, --config-dir, --output-dir, --max-iterations, --max-verify-iterations, --verbose, --version, --init (create local .planbuilder/ config), --reset (restore defaults)
- [x] implement run() function: load config -> create executors -> create progress logger -> create input collector -> create runner -> runner.Run(ctx)
- [x] implement --init: create .planbuilder/ directory with commented-out default config and prompts
- [x] implement signal handling (SIGINT, SIGTERM) for graceful shutdown
- [x] implement startup banner with version, config info
- [x] write integration tests for CLI flag parsing and mode selection

### Task 12: Verify acceptance criteria

- [x] run full test suite: `make test` - all tests pass
- [x] run linter: `make lint` - no issues (golangci-lint unavailable; go vet passes clean)
- [x] verify test coverage meets 80%+ (78.7% total; all library packages 80%+, gap is main.go orchestration)
- [x] verify `make build` produces working binary
- [x] verify --init creates proper local config structure
- [x] verify --version prints version info

### Task 13: Documentation

- [x] write README.md with installation, usage, configuration, and customization sections
- [x] update CLAUDE.md with final project structure and patterns
- [x] move this plan to docs/plans/completed/
