package cli

import (
	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	litable "charm.land/lipgloss/v2/table"
	"context"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/core"
	"os"
	"strings"
	"time"
)

type cellProgress struct {
	label                                string
	done, passed, failed, errors, scores int
	scoreSum                             float64
	latency                              int64
	cost                                 float64
}
type progressModel struct {
	cells              []*cellProgress
	byLabel            map[string]*cellProgress
	total, done, width int
	started            time.Time
	spin               spinner.Model
	bar                progress.Model
	ready              chan struct{}
	cancel             context.CancelFunc
	quitting           bool
}
type planMsg struct{ total int }
type resultMsg struct{ result core.Result }
type evalFinishMsg struct{}
type evalDoneMsg struct {
	run     *core.Run
	results []core.Result
	err     error
}
type evalReadyMsg struct{}

func newProgressModel(cells []core.Cell) *progressModel {
	m := &progressModel{byLabel: map[string]*cellProgress{}, started: time.Now(), ready: make(chan struct{}),
		spin: spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(lipgloss.NewStyle().Foreground(lipgloss.Color("10")))),
		bar:  progress.New(progress.WithDefaultBlend(), progress.WithWidth(32))}
	for _, cell := range cells {
		l := cell.Label()
		if _, ok := m.byLabel[l]; !ok {
			cp := &cellProgress{label: l}
			m.byLabel[l] = cp
			m.cells = append(m.cells, cp)
		}
	}
	return m
}
func (m *progressModel) Init() tea.Cmd { return tea.Batch(m.spin.Tick, m.bar.SetPercent(0), func() tea.Msg { return evalReadyMsg{} }) }
func (m *progressModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case evalReadyMsg:
		close(m.ready)
	case planMsg:
		m.total = msg.total
	case resultMsg:
		r := msg.result
		m.done++
		cp := m.byLabel[r.Cell.Label()]
		if cp == nil {
			cp = &cellProgress{label: r.Cell.Label()}
			m.byLabel[cp.label] = cp
			m.cells = append(m.cells, cp)
		}
		cp.done++
		switch r.Status {
		case core.StatusPassed:
			cp.passed++
		case core.StatusFailed:
			cp.failed++
		case core.StatusError:
			cp.errors++
		}
		cp.latency += r.Usage.LatencyMS
		cp.cost += r.Usage.CostUSD
		for _, s := range r.Scores {
			if s.Status == "skipped" || s.Status == "pending" { continue }
			cp.scoreSum += s.Value
			cp.scores++
		}
		pct := 0.0
		if m.total > 0 { pct = float64(m.done) / float64(m.total) }
		return m, m.bar.SetPercent(pct)
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd
	case progress.FrameMsg:
		var cmd tea.Cmd
		m.bar, cmd = m.bar.Update(msg)
		return m, cmd
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case evalFinishMsg:
		m.quitting = true
		return m, tea.Quit
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			m.quitting = true
			if m.cancel != nil { m.cancel() }
			return m, tea.Quit
		}
	}
	return m, nil
}
func (m *progressModel) View() tea.View {
	if m.quitting {
		return tea.NewView("")
	}
	pct := 0.0
	if m.total > 0 { pct = float64(m.done) / float64(m.total) }
	var b strings.Builder
	fmt.Fprintf(&b, "%s agore-eval running %d/%d · %s\n%s\n", m.spin.View(), m.done, m.total, time.Since(m.started).Round(time.Millisecond), m.bar.ViewAs(pct))
	t := litable.New().Headers("CELL", "DONE", "PASS RATE", "MEAN SCORE", "LATENCY", "COST").
		BorderRow(false).BorderTop(false).BorderBottom(false).BorderLeft(false).BorderRight(false).BorderColumn(false).BorderHeader(true).
		BorderStyle(lipgloss.NewStyle().Foreground(lipgloss.Color("8"))).
		StyleFunc(func(row, col int) lipgloss.Style {
			st := lipgloss.NewStyle().Padding(0, 1)
			if row == litable.HeaderRow { st = st.Bold(true).Foreground(lipgloss.Color("12")) }
			if col > 0 { st = st.Align(lipgloss.Right) }
			return st
		})
	for _, c := range m.cells {
		passRate, mean := "-", "-"
		if c.done > 0 { passRate = fmt.Sprintf("%.1f%%", float64(c.passed)/float64(c.done)*100) }
		if c.scores > 0 { mean = fmt.Sprintf("%.1f", c.scoreSum/float64(c.scores)*100) }
		var lat int64
		if c.done > 0 { lat = c.latency / int64(c.done) }
		t.Row(c.label, fmt.Sprintf("%d", c.done), passRate, mean, fmt.Sprintf("%d ms", lat), fmt.Sprintf("$%.4f", c.cost))
	}
	b.WriteString(t.String())
	return tea.NewView(b.String())
}
func runWithProgress(ctx context.Context, cells []core.Cell, interactive, quiet bool, fn func(context.Context, func(int), func(core.Result)) (*core.Run, []core.Result, error)) (*core.Run, []core.Result, error) {
	if !interactive || quiet {
		started := time.Now()
		run, results, err := fn(ctx, nil, func(r core.Result) {
			if !quiet { fmt.Fprintf(os.Stderr, "[%s] %s · %s · %d ms\n", r.Status, r.CaseID, r.Cell.Label(), r.Usage.LatencyMS) }
		})
		if err == nil && !quiet { fmt.Fprintf(os.Stderr, "completed %d results in %s\n", len(results), time.Since(started).Round(time.Millisecond)) }
		return run, results, err
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	m := newProgressModel(cells)
	m.cancel = cancel
	p := tea.NewProgram(m, tea.WithOutput(os.Stderr))
	done := make(chan evalDoneMsg, 1)
	go func() {
		<-m.ready
		run, results, err := fn(runCtx, func(total int) { p.Send(planMsg{total}) }, func(r core.Result) { p.Send(resultMsg{r}) })
		done <- evalDoneMsg{run, results, err}
		p.Send(evalFinishMsg{})
	}()
	if _, err := p.Run(); err != nil { return nil, nil, err }
	res := <-done
	return res.run, res.results, res.err
}
