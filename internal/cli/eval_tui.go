// eval's TTY entry point: build and run the unified TUI app, then print the final summary on exit.
package cli

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/models"
	"github.com/agore-dev/agore-eval/internal/report"
	"github.com/agore-dev/agore-eval/internal/runner"
	"github.com/agore-dev/agore-eval/internal/store"
	"github.com/spf13/cobra"
)

type evalPlanMsg int

type evalResultMsg struct{ r core.Result }

type evalDoneMsg struct {
	run     *core.Run
	results []core.Result
	summary *report.Summary
	cases   map[string]core.CaseSpec
	err     error
}

type evalTickMsg time.Time

func runEvalTUI(cmd *cobra.Command, evalPath string, ld *config.Loaded, st *store.Store, catalog *models.Catalog, concurrency, trials int, re *regexp.Regexp, limit int, keepWorkspace bool) error {
	ctx, cancel := context.WithCancel(cmd.Context())
	defer cancel()
	m := newEvalApp(ld.Evaluation.Metadata.Name, cancel)
	p := tea.NewProgram(m)
	go func() {
		run, results, err := runner.Run(ctx, runner.Options{
			Loaded:        ld,
			Store:         st,
			Catalog:       catalog,
			Concurrency:   concurrency,
			Trials:        trials,
			Filter:        re,
			Limit:         limit,
			KeepWorkspace: keepWorkspace,
			OnPlan:        func(total int) { p.Send(evalPlanMsg(total)) },
			Progress:      func(r core.Result) { p.Send(evalResultMsg{r}) },
		})
		if err != nil {
			p.Send(evalDoneMsg{err: err})
			return
		}
		summary := report.Build(run, results)
		summary.Sessions = loadReportSessions(st, run, results)
		if b, jerr := report.JSON(summary); jerr == nil {
			_, _ = st.WriteFile(run, "summary.json", b)
		}
		_, _ = st.WriteFile(run, "report.md", report.Markdown(summary))
		p.Send(evalDoneMsg{run: run, results: results, summary: summary, cases: loadRunCases(st, run)})
	}()
	final, err := p.Run()
	if err != nil {
		return err
	}
	fm, ok := final.(appModel)
	if !ok || fm.done == nil {
		return &ExitError{Code: 1, Err: fmt.Errorf("cancelled")}
	}
	if fm.done.err != nil {
		return &ExitError{Code: 1, Err: fm.done.err}
	}
	finishEval(cmd.OutOrStdout(), st, fm.done.run, fm.done.summary, evalPath)
	return nil
}

// runReportTUI starts the unified TUI straight on the report screen (the report command's TTY path).
func runReportTUI(cmd *cobra.Command, run *core.Run, summary *report.Summary, results []core.Result, fullMD string, cases map[string]core.CaseSpec) error {
	m := newReportApp(run, summary, results, fullMD, cases)
	opts := []tea.ProgramOption{}
	if path := os.Getenv("AE_TEA_DEBUG"); path != "" {
		if f, err := tea.LogToFile(path, "debug"); err == nil {
			defer f.Close()
			opts = append(opts, tea.WithFilter(func(mm tea.Model, msg tea.Msg) tea.Msg {
				if k, ok := msg.(tea.KeyPressMsg); ok {
					am := mm.(appModel)
					fmt.Fprintf(f, "KEY %q detail=%v active=%d\n", k.String(), am.detail != nil, am.report.active)
				}
				return msg
			}))
		}
	}
	_, err := tea.NewProgram(m, opts...).Run()
	return err
}
