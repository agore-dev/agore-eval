// Unified TUI app: eval and report share the same report screen (crush-style layout).
// While live, the main area centers a spinner and progress bar; on completion it switches to the report screen (results stream into Explorer).
// q cancels or quits.
package cli

import (
	"fmt"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/progress"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/report"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/ui"
)

type appModel struct {
	evalName   string
	run        *runState // eval run progress (nil for the report command)
	report     *reportState
	detail     *detailState // full-screen drill-down page (owns keys and view when non-nil)
	live       []core.Result
	width      int
	height     int
	cancel     func()
	done       *evalDoneMsg
	finishing  bool // finishing: hold briefly after the bar reaches 100%, then hide the live view
	spin       int
	status     string
	help       help.Model
	filterForm *filterForm
	filterCrit filterCriteria
}

type runState struct {
	total, done                   int
	passed, failed, errs, skipped int
	bar                           progress.Model
	started                       time.Time
	finished                      time.Time
}

// spinTickMsg advances the live spinner; it continues only while running.
type spinTickMsg time.Time

// finishTickMsg times the finishing hold: when it arrives, hide the live view and show the report.
type finishTickMsg time.Time

// spinFrames is the braille spinner sequence at 120ms per frame.
var spinFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

const (
	spinInterval   = 120 * time.Millisecond
	finishHoldTime = 600 * time.Millisecond
)

func spinTick() tea.Cmd {
	return tea.Tick(spinInterval, func(t time.Time) tea.Msg { return spinTickMsg(t) })
}

func finishTick() tea.Cmd {
	return tea.Tick(finishHoldTime, func(t time.Time) tea.Msg { return finishTickMsg(t) })
}

func newEvalApp(evalName string, cancel func()) appModel {
	m := appModel{
		evalName: evalName,
		run: &runState{
			bar:     progress.New(progress.WithDefaultBlend(), progress.WithWidth(24)),
			started: time.Now(),
		},
		cancel: cancel,
		help:   help.New(),
	}
	m.report = newReportState(nil, nil, nil, "", nil, 100, 30)
	return m
}

func newReportApp(run *core.Run, summary *report.Summary, results []core.Result, fullMD string, cases map[string]core.CaseSpec) appModel {
	m := appModel{evalName: run.Evaluation, help: help.New()}
	m.report = newReportState(run, summary, results, fullMD, cases, 100, 30)
	m.report.setActive(tabExplorer)
	return m
}

func (m appModel) Init() tea.Cmd {
	if m.run == nil {
		return nil
	}
	return tea.Batch(
		m.run.bar.SetPercent(0),
		spinTick(),
		tea.Tick(500*time.Millisecond, func(t time.Time) tea.Msg { return evalTickMsg(t) }),
	)
}

func (m appModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// While the filter form is open, all messages go to it (keys and cursor blink fully isolated).
	if m.filterForm != nil {
		fm, cmd := m.filterForm.Update(msg)
		m.filterForm = fm
		if m.filterForm.done {
			m.filterCrit = m.filterForm.criteria()
			if at := m.report.activeTable(); at != nil {
				at.applyCriteria(m.filterCrit)
			}
			m.filterForm = nil
		} else if m.filterForm.cancelled {
			m.filterForm = nil
		}
		return m, cmd
	}

	// While the detail page is open it owns all messages (page-stack isolation: esc/q pops back).
	if m.detail != nil {
		dm, cmd := m.detail.Update(msg)
		m.detail = dm
		if m.detail.done {
			m.detail = nil
		}
		return m, cmd
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		inner := msg.Width - 4
		mw, _, _ := layoutWidths(inner)
		bodyH := msg.Height - frameH - 1 - 1 - footerH
		if m.run != nil {
			m.run.setBarWidth(mw)
		}
		m.report.resize(mw, bodyH)
		return m, nil

	case evalPlanMsg:
		if m.run == nil {
			return m, nil
		}
		m.run.total = int(msg)
		if m.width > 0 {
			mw, _, _ := layoutWidths(m.width - 4)
			m.run.setBarWidth(mw)
		}
		return m, nil

	case evalResultMsg:
		r := msg.r
		m.live = append(m.live, r)
		m.run.done++
		switch r.Status {
		case core.StatusPassed:
			m.run.passed++
		case core.StatusFailed:
			m.run.failed++
		case core.StatusError:
			m.run.errs++
		case core.StatusSkipped:
			m.run.skipped++
		}
		idx := len(m.live) - 1
		m.report.explorer.appendRow(explorerRow(r), idx)
		if r.Status == core.StatusFailed || r.Status == core.StatusError || r.Status == core.StatusSkipped {
			m.report.failures.appendRow(failureRow(r), idx)
		}
		if m.run.total > 0 {
			return m, m.run.bar.SetPercent(float64(m.run.done) / float64(m.run.total))
		}
		return m, nil

	case evalDoneMsg:
		m.done = &msg
		if m.run != nil {
			m.run.finished = time.Now()
		}
		if msg.err != nil && m.report != nil {
			m.report.errMsg = msg.err.Error()
		}
		if msg.err == nil {
			m.report.run = msg.run
			m.report.summary = msg.summary
			m.report.results = msg.results
			m.report.cases = msg.cases
			rows, refs := buildTableRows(msg.results)
			m.report.explorer.setRows(rows, refs)
			failRows, failRefs := buildFailureRows(msg.results)
			m.report.failures.setRows(failRows, failRefs)
		}
		if m.run != nil {
			// Finishing: animate the bar to 100%, hold briefly, then hide the live view.
			m.finishing = true
			return m, tea.Batch(m.run.bar.SetPercent(1), finishTick())
		}
		return m, nil

	case finishTickMsg:
		if m.finishing {
			m.run = nil
			m.finishing = false
		}
		return m, nil

	case spinTickMsg:
		if m.run != nil && m.done == nil {
			m.spin++
			return m, spinTick()
		}
		return m, nil

	case evalTickMsg:
		if m.done != nil {
			return m, nil
		}
		return m, tea.Tick(500*time.Millisecond, func(t time.Time) tea.Msg { return evalTickMsg(t) })

	case progress.FrameMsg:
		if m.run == nil {
			return m, nil
		}
		var cmd tea.Cmd
		m.run.bar, cmd = m.run.bar.Update(msg)
		return m, cmd

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}

	if m.report != nil {
		return m.updateReport(msg)
	}
	return m, nil
}

func (m appModel) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, keyQuit):
		if m.run != nil && m.done == nil {
			if m.cancel != nil {
				m.cancel()
			}
			return m, nil
		}
		return m, tea.Quit
	case key.Matches(msg, keyHelp):
		m.help.ShowAll = !m.help.ShowAll
		return m, nil
	case key.Matches(msg, keyTab1):
		m.report.setActive(0)
		m.status = ""
		return m, nil
	case key.Matches(msg, keyTab2):
		m.report.setActive(1)
		m.status = ""
		return m, nil
	case key.Matches(msg, keyTab3):
		m.report.setActive(2)
		m.status = ""
		return m, nil
	case key.Matches(msg, keyNextTab):
		m.report.setActive((m.report.active + 1) % len(reportTabs))
		m.status = ""
		return m, nil
	case key.Matches(msg, keyPrevTab):
		m.report.setActive((m.report.active - 1 + len(reportTabs)) % len(reportTabs))
		m.status = ""
		return m, nil
	case key.Matches(msg, keyDetail):
		// Overview: enter drills into the selected cell; table views: enter drills into the selected case.
		if m.report.active == tabOverview {
			if cs, ok := m.report.selectedCellSummary(); ok {
				m.detail = newCellDetail(m.evalName, cs, m.report.results, m.width, m.height)
				m.status = ""
				return m, nil
			}
			return m, nil
		}
		if r, ok := m.report.selectedResult(); ok {
			var sess *session.Session
			if m.report.summary != nil {
				sess = m.report.summary.Sessions[r.SessionID]
			}
			var cse *core.CaseSpec
			if c, ok := m.report.cases[r.CaseID]; ok {
				cse = &c
			}
			m.detail = newCaseDetail(m.evalName, r, cse, sess, m.width, m.height)
			m.status = ""
		}
		return m, nil
	case key.Matches(msg, keyFilter):
		if at := m.report.activeTable(); at != nil {
			m.filterCrit = at.crit
			agents, models, skills, mcps := m.report.distinct()
			if m.report.active == tabFailures {
				agents, models, skills, mcps = nil, nil, nil, nil
			}
			m.filterForm = newFilterForm(m.filterCrit, agents, models, skills, mcps)
			return m, m.filterForm.Init()
		}
		return m, nil
	case key.Matches(msg, keyFormUp), key.Matches(msg, keyFormDown):
		if m.report.active == tabOverview {
			if key.Matches(msg, keyFormUp) {
				m.report.moveCellCursor(-1)
			} else {
				m.report.moveCellCursor(1)
			}
			return m, nil
		}
		return m.updateReport(msg)
	case key.Matches(msg, keyExport):
		if m.report.summary != nil {
			m.status = exportReport("html", m.report.run, m.report.summary, m.report.results)
		}
		return m, nil
	}
	return m.updateReport(msg)
}

// updateReport routes table navigation keys (j/k/up/down/g/G/paging).
func (m appModel) updateReport(msg tea.Msg) (tea.Model, tea.Cmd) {
	at := m.report.activeTable()
	if at == nil {
		return m, nil
	}
	var cmd tea.Cmd
	at.t, cmd = at.t.Update(msg)
	return m, cmd
}

const (
	frameH  = 2
	footerH = 1
)

// mainW computes main content width: total minus frame, side panel and gap.
func mainW(inner int) int {
	main, _, _ := layoutWidths(inner)
	return main
}

func (m appModel) isLive() bool {
	return m.run != nil && (m.done == nil || m.finishing)
}

func (m appModel) View() tea.View {
	w, h := m.width, m.height
	if w <= 0 {
		w, h = 100, 30
	}
	// The detail page takes the full screen (it draws its own frame and footer).
	if m.detail != nil {
		v := tea.NewView(m.detail.View())
		v.AltScreen = true
		return v
	}
	inner := w - 4
	mw, _, showSide := layoutWidths(inner)
	var main string
	if m.isLive() {
		// Live mode owns the main area: centers spinner, progress bar and elapsed time, hiding tabs and divider.
		main = m.liveView(mw, max(6, h-frameH-footerH))
	} else {
		bodyH := max(6, h-frameH-1-1-footerH) // frame 2 + tabs 1 + divider 1 + footer 1
		tabs := m.report.TabsRow(mw, m.status)
		body := padLines(m.report.View(mw, bodyH), bodyH)
		main = tabs + "\n" + divider(mw) + "\n" + body
	}
	content := main
	if showSide {
		var side string
		if m.isLive() {
			side = m.runPanel()
		} else {
			side = m.reportPanel()
		}
		content = sideBySide(main, side)
	}
	content += "\n" + m.help.View(reportKeys{})
	framed := titledBorder("Agore Eval", content, w, h)
	if m.filterForm != nil {
		framed = overlay(framed, modal{
			title:    "Filter",
			subtitle: "Filter results by keyword and dimension",
			body:     m.filterForm.View(),
			footer:   "↑↓ field · ←→ option · enter apply · esc cancel",
			width:    min(72, w-10),
		}.View(), w, h)
	}
	v := tea.NewView(framed)
	v.AltScreen = true
	return v
}

// ---- live view ----

// liveBarWidth allocates track width for the centered bar, at most 56 cells, leaving margins on narrow terminals.
func liveBarWidth(w int) int {
	return min(56, max(12, w-8))
}

func (r *runState) setBarWidth(w int) {
	r.bar.SetWidth(liveBarWidth(w))
}

// liveView centers the spinner, "Evaluating" title, progress bar, count and elapsed time in w×h.
// The bar reads the current spring value via View(); its built-in animated percentage serves as the label.
func (m appModel) liveView(w, h int) string {
	r := m.run
	title := "Evaluating"
	mark := ui.Render(ui.Green, spinFrames[m.spin%len(spinFrames)])
	if m.finishing {
		title = "Evaluation complete"
		mark = ui.Render(ui.Green, "✓")
	}
	head := mark + "  " + ui.Render(ui.Header, title)

	r.bar.SetWidth(liveBarWidth(w))
	count := "Preparing evaluation…"
	if r.total > 0 {
		count = fmt.Sprintf("%d/%d", r.done, r.total)
	}
	barLine := r.bar.View() + "  " + ui.Render(ui.Dim, count)

	elapsed := r.finished.Sub(r.started)
	if !m.finishing {
		elapsed = time.Since(r.started)
	}
	if elapsed < 0 {
		elapsed = 0
	}
	timer := ui.Render(ui.Dim, "elapsed "+elapsed.Round(time.Second).String())

	block := lipgloss.JoinVertical(lipgloss.Center, head, barLine, timer)
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, block)
}

// runPanel is the eval running side panel: status and counts (the bar is centered in the main area).
func (m appModel) runPanel() string {
	r := m.run
	status := ui.Render(ui.Dim, "running · elapsed "+time.Since(r.started).Round(time.Second).String())
	if m.done != nil {
		status = ui.Render(ui.Green, "✓ completed in "+r.finished.Sub(r.started).Round(time.Second).String())
	}
	count := "planning…"
	if r.total > 0 {
		count = fmt.Sprintf("%d/%d", r.done, r.total)
	}
	info := kvBlock([][2]string{
		{"eval", short(m.evalName, sidebarW-12)},
		{"status", status},
		{"results", fmt.Sprintf("✓%d ✗%d !%d -%d", r.passed, r.failed, r.errs, r.skipped)},
		{"progress", count},
	})
	return sidebar(info)
}

// reportPanel is the report screen side panel: run metadata.
func (m appModel) reportPanel() string {
	return sidebar(kvBlock(m.reportHeader()))
}

func (m appModel) reportHeader() [][2]string {
	r := m.report.run
	s := m.report.summary
	if r == nil || s == nil {
		return [][2]string{{"eval", m.evalName}}
	}
	dur := "-"
	if r.FinishedAt != nil {
		dur = r.FinishedAt.Sub(r.StartedAt).Round(time.Second).String()
	}
	hash := r.ConfigHash
	if len(hash) > 12 {
		hash = hash[:12]
	}
	return [][2]string{
		{"benchmark", short(r.Evaluation, sidebarW-12)},
		{"run", short(r.ID, sidebarW-12)},
		{"started", r.StartedAt.Format("2006-01-02 15:04:05")},
		{"duration", dur + " · trials " + fmt.Sprint(r.Trials)},
		{"results", fmt.Sprint(s.Total.Results)},
		{"pass", fmt.Sprintf("%.1f%%", s.Total.PassRate*100)},
		{"cost", fmt.Sprintf("$%.4f", s.Total.CostUSD)},
		{"cfg", hash},
	}
}
