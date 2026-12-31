package cli

import (
	"fmt"
	"github.com/agore-dev/agore-eval/internal/benchlock"
	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/ui"
	"github.com/spf13/cobra"
	"os"
	"path/filepath"
	"strings"
)

func newBenchmarkCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "benchmark", Short: "Benchmark bundle maintenance"}
	cmd.AddCommand(newBenchmarkSyncCmd())
	return cmd
}
func newBenchmarkSyncCmd() *cobra.Command {
	var (
		offline bool
		apply   bool
	)
	cmd := &cobra.Command{
		Use:     "sync <path>",
		Short:   "Check or reseal a benchmark lock",
		Example: "  agore-eval benchmark sync ./examples/matharena-apex\n  agore-eval benchmark sync --offline --apply ./examples/data",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := benchmarkFile(args[0])
			if err != nil { return err }
			bench, err := config.LoadBenchmarkFile(path)
			if err != nil { return err }
			var data *benchlock.SyncData
			if bench.Data != nil {
				data = &benchlock.SyncData{
					Source: bench.Data.SourceKind(), Limit: bench.Data.Limit(), Path: bench.Data.Path,
				}
				if bench.Data.HF != nil {
					data.Repo, data.Config, data.Split = bench.Data.HF.Repo, bench.Data.HF.Config, bench.Data.HF.Split
				}
			}
			rep, err := benchlock.Sync(cmd.Context(), benchlock.SyncOptions{
				Path: bench.SourcePath, SourceDir: bench.SourceDir, Name: bench.Name,
				Data: data, Apply: apply, Offline: offline,
			})
			if err != nil { return err }
			printSyncReport(cmd, rep, apply)
			if !apply && !rep.Clean { return &ExitError{Code: 1, Err: fmt.Errorf("benchmark drift detected")} }
			return nil
		},
	}
	cmd.Flags().BoolVar(&offline, "offline", false, "verify local files only; do not contact HuggingFace")
	cmd.Flags().BoolVar(&apply, "apply", false, "write benchmark.lock.json")
	return cmd
}
func benchmarkFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil { return "", err }
	if info.IsDir() {
		path = filepath.Join(path, "benchmark.yaml")
		if _, err := os.Stat(path); err != nil { return "", err }
	}
	return path, nil
}
func printSyncReport(cmd *cobra.Command, rep *benchlock.SyncReport, apply bool) {
	w := cmd.OutOrStdout()
	fmt.Fprintf(w, "benchmark  %s\npath       %s\n", rep.Name, rep.Path)
	if len(rep.Changes) > 0 {
		fmt.Fprintln(w, "")
		for _, c := range rep.Changes { fmt.Fprintf(w, "%-10s %-42s %s\n", strings.ToUpper(c.Channel), c.Item, c.Detail) }
	}
	if apply {
		fmt.Fprintln(w, "\n"+ui.StatusLine(ui.StatusSuccess, "benchmark.lock.json written"))
		return
	}
	if rep.Clean {
		fmt.Fprintln(w, "\n"+ui.StatusLine(ui.StatusSuccess, "clean"))
		return
	}
	fmt.Fprintln(w, "\n"+ui.StatusLine(ui.StatusError, "drift detected; review the entries above"))
}
