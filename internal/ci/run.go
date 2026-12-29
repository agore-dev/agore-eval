package ci

import (
	"fmt"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/report"
	"github.com/agore-dev/agore-eval/internal/store"
)

func LoadRun(runsDir, ref string) (*core.Run, []core.Result, *report.Summary, string, error) {
	if ref == "" { ref = "latest" }
	st := store.New(runsDir)
	dir, err := st.Resolve(ref)
	if err != nil { return nil, nil, nil, "", err }
	run, err := st.Load(dir)
	if err != nil { return nil, nil, nil, "", fmt.Errorf("load run: %w", err) }
	results, err := st.Results(run)
	if err != nil { return nil, nil, nil, "", fmt.Errorf("load results: %w", err) }
	summary := report.Build(run, results)
	summary.Sessions = report.LoadSessions(dir, results)
	summary.RefreshComparisons()
	return run, results, summary, dir, nil
}
