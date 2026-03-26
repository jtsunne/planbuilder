package main

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	flags "github.com/jessevdk/go-flags"

	"github.com/jtsunne/planbuilder/pkg/config"
	"github.com/jtsunne/planbuilder/pkg/executor"
	"github.com/jtsunne/planbuilder/pkg/input"
	"github.com/jtsunne/planbuilder/pkg/processor"
	"github.com/jtsunne/planbuilder/pkg/progress"
)

var version = "dev"

// Options holds all CLI flags and positional arguments.
type Options struct {
	Description   string `short:"d" long:"description" description:"Plan description"`
	ConfigDir     string `short:"c" long:"config-dir" description:"Path to config directory"`
	OutputDir     string `short:"o" long:"output-dir" description:"Output directory for plans"`
	MaxIterations int    `long:"max-iterations" description:"Maximum creation loop iterations"`
	MaxVerifyIter int    `long:"max-verify-iterations" description:"Maximum verification loop iterations"`
	Verbose       bool   `short:"v" long:"verbose" description:"Enable verbose output"`
	Version       bool   `long:"version" description:"Print version and exit"`
	Init          bool   `long:"init" description:"Create local .planbuilder/ config directory with defaults"`
	Reset         bool   `long:"reset" description:"Restore local .planbuilder/ config to defaults"`
	Positional    struct {
		Description string `positional-arg-name:"description"`
	} `positional-args:"yes"`
}

func main() {
	os.Exit(run())
}

func run() int {
	var opts Options
	parser := flags.NewParser(&opts, flags.Default)
	parser.Name = "planbuilder"
	parser.Usage = "[OPTIONS] [description]"

	_, err := parser.Parse()
	if err != nil {
		if flagsErr, ok := err.(*flags.Error); ok && flagsErr.Type == flags.ErrHelp {
			return 0
		}
		return 1
	}

	if opts.Version {
		fmt.Printf("planbuilder %s\n", version)
		return 0
	}

	if opts.Init || opts.Reset {
		if err := initLocalConfig(opts.Reset); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			return 1
		}
		return 0
	}

	description := opts.Description
	if description == "" {
		description = opts.Positional.Description
	}

	if description == "" {
		fmt.Fprintln(os.Stderr, "error: plan description is required (use --description or pass as argument)")
		return 1
	}

	overrides := config.CLIOverrides{
		ConfigDir:           opts.ConfigDir,
		OutputDir:           opts.OutputDir,
		MaxIterations:       opts.MaxIterations,
		MaxVerifyIterations: opts.MaxVerifyIter,
	}

	cfg, err := config.Load(overrides)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: load config: %v\n", err)
		return 1
	}

	printBanner(cfg, opts)

	progressDir := filepath.Join(".planbuilder", "progress")
	prog, err := progress.New(progressDir, description)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: create progress logger: %v\n", err)
		return 1
	}
	defer prog.Close()

	var stream *executor.StreamWriter
	if opts.Verbose {
		stream = &executor.StreamWriter{W: os.Stderr}
	}

	claude := executor.NewClaudeExecutor(cfg.ClaudeCommand, cfg.ClaudeArgs, stream)
	codex := executor.NewCodexExecutor(cfg.CodexCommand, cfg.CodexArgs)
	inp := input.New()

	runner := &processor.Runner{
		Claude:      claude,
		Codex:       codex,
		Input:       inp,
		Progress:    prog,
		Config:      cfg,
		ConfigDir:   opts.ConfigDir,
		Description: description,
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		if sig, ok := <-sigCh; ok {
			fmt.Fprintf(os.Stderr, "\nReceived %v, shutting down...\n", sig)
			cancel()
		}
	}()
	defer signal.Stop(sigCh)

	planPath, err := runner.Run(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}

	fmt.Printf("Plan written to: %s\n", planPath)
	return 0
}

func printBanner(cfg *config.Config, opts Options) {
	fmt.Printf("planbuilder %s\n", version)
	fmt.Printf("  output:     %s\n", cfg.OutputDir)
	fmt.Printf("  iterations: %d (verify: %d)\n", cfg.MaxIterations, cfg.MaxVerifyIterations)
	fmt.Printf("  claude:     %s\n", cfg.ClaudeCommand)
	fmt.Printf("  codex:      %s\n", cfg.CodexCommand)
	if opts.ConfigDir != "" {
		fmt.Printf("  config:     %s\n", opts.ConfigDir)
	}
	if opts.Verbose {
		fmt.Printf("  verbose:    on\n")
	}
	fmt.Println()
}

const localConfigDir = ".planbuilder"

func initLocalConfig(reset bool) error {
	if reset {
		if err := os.RemoveAll(localConfigDir); err != nil {
			return fmt.Errorf("remove existing config: %w", err)
		}
		fmt.Println("Removed existing .planbuilder/ directory")
	}

	if !reset {
		if _, err := os.Stat(localConfigDir); err == nil {
			return fmt.Errorf(".planbuilder/ already exists (use --reset to overwrite)")
		}
	}

	defaults := config.EmbeddedFS()
	err := fs.WalkDir(defaults, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(localConfigDir, path)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		content, err := fs.ReadFile(defaults, path)
		if err != nil {
			return err
		}
		commented := commentOutConfig(path, string(content))
		return os.WriteFile(target, []byte(commented), 0o644)
	})
	if err != nil {
		return fmt.Errorf("create local config: %w", err)
	}

	fmt.Println("Created .planbuilder/ with default configuration")
	fmt.Println("Edit .planbuilder/config and .planbuilder/prompts/ to customize")
	return nil
}

// commentOutConfig adds comment prefixes to non-comment, non-empty lines
// in the config file so users can selectively enable settings.
// Prompt files are returned unchanged.
func commentOutConfig(path, content string) string {
	if path != "config" {
		return content
	}
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";") || strings.HasPrefix(trimmed, "[") {
			continue
		}
		lines[i] = "# " + line
	}
	return strings.Join(lines, "\n")
}
