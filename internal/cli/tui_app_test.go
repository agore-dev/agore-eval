package cli

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/progress"
	tea "charm.land/bubbletea/v2"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/charmbracelet/x/ansi"
)

// barFill counts the currently filled cells of the progress bar (default half-block glyph). When percentShown is not fed back,
// the bar stays at 0%; this value verifies that FrameMsg actually advances the spring animation.
func barFill(b progress.Model) int {
	return strings.Count(ansi.Strip(b.View()), string(progress.DefaultFullCharHalfBlock))
}

// The progress bar's spring animation relies on the cmd returned by SetPercent emitting FrameMsg and feeding it back;
// without feedback the bar stays at 0% forever (this test drives the full message chain to verify stepwise progress).
func TestProgressBarAnimatesOnFrameMsg(t *testing.T) {
	var tm tea.Model = newEvalApp("test", nil)
	tm, _ = tm.Update(evalPlanMsg(4))
	tm, cmd := tm.Update(evalResultMsg{r: core.Result{
		Status: core.StatusPassed,
		Cell:   core.Cell{Agent: "a", Benchmark: "b"},
	}})
	if got := barFill(tm.(appModel).run.bar); got != 0 {
		t.Fatalf("bar should start at 0 before frames, got %d filled cells", got)
	}
	prev, grew := 0, false
	for i := 0; i < 240 && cmd != nil; i++ {
		msg := cmd()
		if msg == nil {
			break
		}
		tm, cmd = tm.Update(msg)
		if cur := barFill(tm.(appModel).run.bar); cur > prev {
			grew = true
			prev = cur
		}
	}
	if !grew {
		t.Fatal("progress bar did not animate across FrameMsg")
	}
	if got := tm.(appModel).run.bar.Percent(); got < 0.24 {
		t.Fatalf("progress bar target = %v, want ~0.25", got)
	}
}

// The live main area fills the content area at any terminal size and centers the spinner, title, percentage and count.
func TestLiveViewCentersContent(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		w, h := size[0], size[1]
		m := newEvalApp("test", nil)
		m.run.total, m.run.done = 3, 1
		view := m.liveView(w, h)
		lines := strings.Split(view, "\n")
		if len(lines) != h {
			t.Fatalf("%dx%d: rendered %d lines, want %d", w, h, len(lines), h)
		}
		for i, line := range lines {
			if got := ansi.StringWidth(line); got != w {
				t.Fatalf("%dx%d: line %d width=%d, want %d", w, h, i, got, w)
			}
		}
		for _, want := range []string{"Evaluating", "%", "1/3", "elapsed"} {
			if !strings.Contains(view, want) {
				t.Fatalf("%dx%d: live view missing %q:\n%s", w, h, want, view)
			}
		}
		if !strings.Contains(view, spinFrames[0]) {
			t.Fatalf("%dx%d: live view missing spinner frame:\n%s", w, h, view)
		}
	}
}

// With total=0 (OnPlan not yet received) it shows the preparing placeholder without dividing by zero or panicking.
func TestLiveViewZeroTotal(t *testing.T) {
	m := newEvalApp("test", nil)
	view := m.liveView(80, 24)
	if !strings.Contains(view, "Preparing evaluation…") {
		t.Fatalf("live view missing planning placeholder:\n%s", view)
	}
	if !strings.Contains(view, "Evaluating") {
		t.Fatalf("live view missing running title:\n%s", view)
	}
}

// On completion it first enters finishing (bar reaches 100%, title changes to Evaluation complete),
// then hides the live view when finishTickMsg arrives; the report screen no longer shows a progress percentage.
func TestEvalFinishTransition(t *testing.T) {
	var tm tea.Model = newEvalApp("test", nil)
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	tm, _ = tm.Update(evalPlanMsg(3))
	for i := 0; i < 3; i++ {
		tm, _ = tm.Update(evalResultMsg{r: core.Result{
			Status: core.StatusPassed,
			Cell:   core.Cell{Agent: "a", Benchmark: "b"},
		}})
	}
	tm, cmd := tm.Update(evalDoneMsg{})
	m := tm.(appModel)
	if !m.finishing || m.run == nil {
		t.Fatal("evalDoneMsg should enter finishing while run is active")
	}
	if cmd == nil {
		t.Fatal("evalDoneMsg should schedule SetPercent and the finish tick")
	}
	live := m.View().Content
	if !strings.Contains(live, "Evaluation complete") {
		t.Fatalf("finishing view missing completion title:\n%s", live)
	}
	tm, _ = tm.Update(finishTickMsg{})
	m = tm.(appModel)
	if m.run != nil || m.finishing {
		t.Fatal("finishTickMsg should clear the run state")
	}
	report := m.View().Content
	if strings.Contains(report, "Evaluating") || strings.Contains(report, "Evaluation complete") {
		t.Fatalf("report view still shows the live block:\n%s", report)
	}
	if strings.Contains(report, "%") {
		t.Fatalf("report view still shows a progress percentage:\n%s", report)
	}
}
