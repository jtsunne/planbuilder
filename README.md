# PlanBuilder

Go CLI tool that creates comprehensive implementation plans using Claude Code, then verifies them with Codex in a quality/feasibility review loop.

PlanBuilder runs Claude Code and Codex as external binaries via CLI, reusing your existing Anthropic subscription. It orchestrates a create-review-fix cycle: Claude generates the plan, Codex reviews it for issues, and Claude fixes any problems found.

## Installation

```bash
git clone https://github.com/jtsunne/planbuilder.git
cd planbuilder
make build
```

The binary is built to `.bin/planbuilder`. Add it to your PATH or copy it to a location in your PATH:

```bash
cp .bin/planbuilder /usr/local/bin/
```

### Requirements

- Go 1.26+
- `claude` CLI (Claude Code) installed and authenticated
- `codex` CLI (OpenAI Codex) installed and authenticated
- `fzf` (optional) - enhances interactive selection; falls back to numbered prompts if unavailable

## Usage

```bash
# Pass description as a positional argument
planbuilder "Add user authentication with JWT tokens"

# Or use the --description flag
planbuilder --description "Add user authentication with JWT tokens"
```

### How It Works

1. Claude explores the codebase and asks clarifying questions (you answer interactively)
2. Claude generates a plan draft, which you can accept, revise (provide text feedback or edit in `$EDITOR`), or reject
3. Once accepted, Codex reviews the plan for ambiguity, missing steps, and feasibility
4. If Codex finds issues, Claude fixes the plan and Codex re-reviews
5. The final plan is written to the output directory

### CLI Flags

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--description` | `-d` | Plan description | (positional arg) |
| `--config-dir` | `-c` | Path to config directory | auto-detected |
| `--output-dir` | `-o` | Output directory for plans | `docs/plans` |
| `--max-iterations` | | Max creation loop iterations | `10` |
| `--max-verify-iterations` | | Max verification loop iterations | `5` |
| `--verbose` | `-v` | Enable verbose output (stream Claude responses) | `false` |
| `--version` | | Print version and exit | |
| `--init` | | Create local `.planbuilder/` config with defaults | |
| `--reset` | | Restore local `.planbuilder/` config to defaults | |

## Configuration

PlanBuilder uses a layered configuration system. Settings are loaded in order, with later sources overriding earlier ones:

1. Embedded defaults (compiled into the binary)
2. Global config: `~/.config/planbuilder/config`
3. Local config: `.planbuilder/config` (in current directory)
4. CLI flags

### Initializing Local Config

```bash
planbuilder --init
```

This creates a `.planbuilder/` directory with commented-out defaults. Uncomment and edit the settings you want to change.

### Config File Format

The config file uses INI format:

```ini
[planbuilder]
max_iterations = 10
max_verify_iterations = 5
output_dir = docs/plans
claude_command = claude
codex_command = codex
claude_args =
codex_args =
iteration_delay = 2s
```

### Configuration Options

| Option | Description | Default |
|--------|-------------|---------|
| `max_iterations` | Maximum plan creation loop iterations | `10` |
| `max_verify_iterations` | Maximum Codex verification iterations | `5` |
| `output_dir` | Directory where plans are saved | `docs/plans` |
| `claude_command` | Path or name of Claude CLI binary | `claude` |
| `codex_command` | Path or name of Codex CLI binary | `codex` |
| `claude_args` | Extra arguments passed to Claude CLI | (empty) |
| `codex_args` | Extra arguments passed to Codex CLI | (empty) |
| `iteration_delay` | Delay between loop iterations | `2s` |

## Customization

### Custom Prompts

PlanBuilder uses three prompt templates that control how Claude and Codex behave. You can customize them by placing modified versions in your config directory.

Prompt files are loaded with the same fallback chain as config:
local (`.planbuilder/prompts/`) -> global (`~/.config/planbuilder/prompts/`) -> embedded defaults.

After running `planbuilder --init`, edit the files in `.planbuilder/prompts/`:

| File | Used By | Purpose |
|------|---------|---------|
| `create_plan.txt` | Claude | Plan creation prompt. Instructs Claude to explore the codebase, ask questions, and generate the plan. |
| `verify_plan.txt` | Codex | Verification prompt. Instructs Codex to review the plan for quality and feasibility. |
| `fix_plan.txt` | Claude | Fix prompt. Instructs Claude to address issues found by Codex. |

### Template Variables

Prompts support these variables, replaced at runtime:

| Variable | Description |
|----------|-------------|
| `{{PLAN_DESCRIPTION}}` | The plan description provided by the user |
| `{{PROGRESS_FILE}}` | Path to the progress log file |
| `{{OUTPUT_DIR}}` | Configured output directory |
| `{{PLAN_CONTENT}}` | Current plan content (used in verify and fix prompts) |
| `{{CODEX_FINDINGS}}` | Codex review findings (used in fix prompt) |
| `{{REVISION_FEEDBACK}}` | User's revision feedback (injected when revising) |

### Signal Protocol

Claude communicates with PlanBuilder using signal markers in its output:

- `<<<PLANBUILDER:QUESTION>>>` ... `<<<PLANBUILDER:END>>>` - Ask the user a question (JSON payload with question and options)
- `<<<PLANBUILDER:PLAN_DRAFT>>>` ... `<<<PLANBUILDER:END>>>` - Present a plan draft for review
- `<<<PLANBUILDER:PLAN_READY>>>` - Signal that the plan is finalized
- `<<<PLANBUILDER:FAILED>>>` - Signal a failure

## Development

```bash
make build    # Build to .bin/planbuilder
make test     # Run all tests
make lint     # Run golangci-lint
make fmt      # Format code with gofmt
make clean    # Remove build artifacts
```

## License

MIT
