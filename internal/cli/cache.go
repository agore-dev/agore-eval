package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/agore-dev/agore-eval/internal/cache"
	"github.com/agore-dev/agore-eval/internal/ui"
	"github.com/spf13/cobra"
)

func newCacheCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cache",
		Short: "Inspect and maintain the content-addressed evaluation cache",
	}
	cmd.AddCommand(newCacheStatsCmd(), newCachePruneCmd(), newCacheClearCmd())
	return cmd
}

func newCacheStatsCmd() *cobra.Command {
	var cacheDir string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "stats",
		Short: "Show cache entry, object, and size statistics",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			st := cache.NewLocalStore(cacheDir)
			stats, err := st.Stats()
			if err != nil {
				return err
			}
			w := cmd.OutOrStdout()
			if asJSON {
				payload := struct {
					Dir string `json:"dir"`
					cache.Stats
				}{Dir: st.Root(), Stats: stats}
				b, err := json.MarshalIndent(payload, "", "  ")
				if err != nil {
					return err
				}
				fmt.Fprintln(w, string(b))
				return nil
			}
			t := ui.NewTable("PROPERTY", "VALUE")
			t.Row("dir", st.Root())
			t.Row("rollouts", fmt.Sprint(stats.Rollouts))
			t.Row("scores", fmt.Sprint(stats.Scores))
			t.Row("objects", fmt.Sprint(stats.Objects))
			t.Row("orphan_objects", fmt.Sprint(stats.OrphanObjects))
			t.Row("entry_bytes", fmt.Sprint(stats.EntryBytes))
			t.Row("object_bytes", fmt.Sprint(stats.ObjectBytes))
			t.Row("orphan_bytes", fmt.Sprint(stats.OrphanBytes))
			t.Row("total_bytes", fmt.Sprint(stats.TotalBytes))
			fmt.Fprintln(w, t.Render())
			return nil
		},
	}
	cmd.Flags().StringVar(&cacheDir, "cache-dir", "", "cache directory (default: $AGORE_EVAL_CACHE_DIR or user cache dir)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "output stats as JSON")
	return cmd
}

func newCachePruneCmd() *cobra.Command {
	var cacheDir, maxSizeText, maxAgeText string
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "prune",
		Short: "Evict stale or oversized entries and garbage-collect orphan objects",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			maxSize, err := cache.ParseSize(maxSizeText)
			if err != nil {
				return fmt.Errorf("invalid --max-size: %w", err)
			}
			maxAge, err := cache.ParseDuration(maxAgeText)
			if err != nil {
				return fmt.Errorf("invalid --max-age: %w", err)
			}
			if maxAge < 0 {
				return fmt.Errorf("--max-age must be non-negative")
			}
			st := cache.NewLocalStore(cacheDir)
			res, err := st.Prune(cache.PruneOptions{MaxSizeBytes: maxSize, MaxAge: maxAge, DryRun: dryRun})
			if err != nil {
				return err
			}
			w := cmd.OutOrStdout()
			mode := "pruned"
			if dryRun {
				mode = "dry-run"
			}
			fmt.Fprintf(w, "%s rollouts=%d scores=%d objects=%d kept_rollouts=%d kept_scores=%d freed_bytes=%d remaining_bytes=%d\n",
				mode, res.RemovedRollouts, res.RemovedScores, res.RemovedObjects, res.KeptRollouts, res.KeptScores, res.FreedBytes, res.RemainingBytes)
			return nil
		},
	}
	cmd.Flags().StringVar(&cacheDir, "cache-dir", "", "cache directory (default: $AGORE_EVAL_CACHE_DIR or user cache dir)")
	cmd.Flags().StringVar(&maxSizeText, "max-size", "2GB", "maximum cache size (0 disables size eviction)")
	cmd.Flags().StringVar(&maxAgeText, "max-age", "30d", "maximum entry age (0 disables age eviction)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "report planned removals without deleting data")
	return cmd
}

func newCacheClearCmd() *cobra.Command {
	var cacheDir, scope string
	cmd := &cobra.Command{
		Use:   "clear",
		Short: "Remove cached rollouts, scores, or all cache data",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			scope = strings.ToLower(strings.TrimSpace(scope))
			st := cache.NewLocalStore(cacheDir)
			if err := cache.Clear(st, scope); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "cleared cache scope %s in %s\n", scope, st.Root())
			return nil
		},
	}
	cmd.Flags().StringVar(&cacheDir, "cache-dir", "", "cache directory (default: $AGORE_EVAL_CACHE_DIR or user cache dir)")
	cmd.Flags().StringVar(&scope, "scope", "all", "clear scope: rollout, score, or all")
	return cmd
}
