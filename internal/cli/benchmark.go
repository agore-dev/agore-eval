package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/agore-dev/agore-eval/internal/benchref"
	"github.com/agore-dev/agore-eval/internal/syncbench"
	"github.com/agore-dev/agore-eval/internal/ui"
)

func newBenchmarkCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "benchmark",
		Short: "Benchmark bundle maintenance",
	}
	cmd.AddCommand(newBenchmarkSyncCmd())
	return cmd
}

func newBenchmarkSyncCmd() *cobra.Command {
	var (
		offline bool
		apply   bool
	)
	cmd := &cobra.Command{
		Use:   "sync <ref>",
		Short: "Check or reseal a benchmark lock",
		Long: "Check or reseal a benchmark lock.\n\n" +
			"ref is ./path[@version] for a local bundle, or org/repo@version for a remote benchmark repo.",
		Example: "  agore-eval benchmark sync ./examples/matharena-apex\n" +
			"  agore-eval benchmark sync --apply ./examples/matharena-apex@1.0.1",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ref, err := benchref.Parse(args[0])
			if err != nil {
				return err
			}
			if ref.Kind == benchref.Repo {
				return fmt.Errorf("remote benchmark repositories are not supported yet: %s@%s", ref.Repo, ref.Version)
			}
			path, err := benchmarkFile(ref.Path)
			if err != nil {
				return err
			}
			rep, err := syncbench.Run(cmd.Context(), syncbench.Options{
				Path:    path,
				Version: ref.Version,
				Apply:   apply,
				Offline: offline,
			})
			if err != nil {
				return err
			}
			printSyncReport(cmd, rep, apply)
			if !apply && !rep.Clean {
				return &ExitError{Code: 1, Err: fmt.Errorf("benchmark drift detected")}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&offline, "offline", false, "verify local files only; do not contact HuggingFace or GitHub")
	cmd.Flags().BoolVar(&apply, "apply", false, "write the lock and target version")
	return cmd
}

func benchmarkFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		path = filepath.Join(path, "benchmark.yaml")
		if _, err := os.Stat(path); err != nil {
			return "", err
		}
	}
	return path, nil
}

func printSyncReport(cmd *cobra.Command, rep *syncbench.Report, apply bool) {
	w := cmd.OutOrStdout()
	fmt.Fprintf(w, "benchmark  %s\n", rep.Name)
	fmt.Fprintf(w, "path       %s\n", rep.Path)
	switch {
	case rep.TargetVersion != "" && rep.TargetVersion != rep.CurrentVersion:
		fmt.Fprintf(w, "version    %s -> %s\n", dash(rep.CurrentVersion), rep.TargetVersion)
	default:
		fmt.Fprintf(w, "version    %s\n", dash(rep.CurrentVersion))
	}
	if len(rep.Changes) > 0 {
		fmt.Fprintln(w, "")
		for _, c := range rep.Changes {
			fmt.Fprintf(w, "%-10s %-42s %s\n", strings.ToUpper(c.Channel), c.Item, c.Detail)
		}
	}
	if apply {
		fmt.Fprintln(w, "\n"+ui.StatusLine(ui.StatusSuccess, rep.TargetVersion+" written"))
		return
	}
	if rep.Clean {
		fmt.Fprintln(w, "\n"+ui.StatusLine(ui.StatusSuccess, "clean"))
		return
	}
	fmt.Fprintln(w, "\n"+ui.StatusLine(ui.StatusError, "drift detected; review the entries above"))
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
