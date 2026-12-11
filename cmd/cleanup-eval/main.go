//go:build eval

// Command cleanup-eval scores every catalogue Cleanup model on the bundled
// test set (issue #23) and prints a Markdown report. It loads real models
// in a llama-server child, so it is opt-in: build with -tags eval, or run
// `make eval`.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/chirag3003/dictation/internal/cleanup/eval"
	"github.com/chirag3003/dictation/internal/cleanup/guard"
	"github.com/chirag3003/dictation/internal/llmserver"
	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/paths"
	"github.com/chirag3003/dictation/internal/style"
)

func main() {
	llamaDir := flag.String("llama-dir", "", "directory holding llama-server-{cuda,vulkan,cpu}")
	modelsDir := flag.String("models", paths.ModelsDir(), "models directory")
	only := flag.String("model", "", "evaluate only this model ID")
	pull := flag.Bool("pull", false, "download catalogue models that are not installed")
	optIn := flag.Bool("opt-in", false, "include over-budget opt-in models")
	threshold := flag.Float64("threshold", guard.DefaultMaxDivergence, "divergence guard threshold to evaluate")
	minAcc := flag.Float64("min-accuracy", 0.8, "accuracy a default model must reach")
	ngl := flag.String("ngl", "99", "llama-server -ngl (GPU layers)")
	flag.Parse()
	if err := run(*llamaDir, *modelsDir, *only, *pull, *optIn, *threshold, *minAcc, *ngl); err != nil {
		fmt.Fprintln(os.Stderr, "cleanup-eval:", err)
		os.Exit(1)
	}
}

func run(llamaDir, modelsDir, only string, pull, optIn bool, threshold, minAcc float64, ngl string) error {
	if llamaDir == "" {
		return fmt.Errorf("-llama-dir is required")
	}
	backend, err := llmserver.PickBackend(llamaDir, llmserver.DetectGPU())
	if err != nil {
		return err
	}
	cases, err := eval.Cases()
	if err != nil {
		return err
	}
	ctx := context.Background()
	store := models.Store{Root: modelsDir}
	runner := eval.Runner{
		Threshold: threshold,
		Style: func(name string) (eval.PromptOptions, bool) {
			s, ok := style.Builtin(name)
			return s.PromptOptions(), ok
		},
		Guarded: func(ctx context.Context, c eval.Completer, rules, id string, o eval.PromptOptions) (string, string, error) {
			st, _ := style.Builtin(id)
			st.Formatting = o.Formatting
			out, v, err := guard.Guard{Model: c, MaxDivergence: threshold}.CleanWith(ctx, rules, o)
			reason := ""
			if v != guard.Accepted {
				reason = v.String()
			}
			return st.Layout(out), reason, err
		},
	}
	var results []eval.Result
	for _, m := range models.CleanupModels() {
		if (only != "" && m.ID != only) || (m.OptIn && !optIn && only != m.ID) {
			continue
		}
		if !store.Installed(m) {
			if !pull {
				fmt.Fprintf(os.Stderr, "skip %s: not installed (use -pull)\n", m.ID)
				continue
			}
			fmt.Fprintf(os.Stderr, "pulling %s\n", m.ID)
			if err := store.Pull(ctx, m, nil); err != nil {
				return err
			}
		}
		fmt.Fprintf(os.Stderr, "evaluating %s on %s\n", m.ID, backend.Name)
		sup := llmserver.New(llmserver.Config{
			Binary: backend.Path, ModelPath: store.FilePath(m),
			Args: []string{"-ngl", ngl, "-c", "4096"},
		})
		// Load before timing so latency excludes model load.
		if _, err := sup.Ensure(ctx); err != nil {
			sup.Stop()
			return fmt.Errorf("%s: %w", m.ID, err)
		}
		results = append(results, runner.Run(ctx, m.ID, eval.ServerCompleter{URL: sup.Ensure}, cases))
		sup.Stop()
	}
	if len(results) == 0 {
		return fmt.Errorf("no models evaluated")
	}
	fmt.Print(eval.Report(results, threshold, minAcc))
	return nil
}
