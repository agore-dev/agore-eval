package cli

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/progress"
	tea "charm.land/bubbletea/v2"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/charmbracelet/x/ansi"
)

// barFill 统计进度条当前已填充的格数（默认半块字符）。percentShown 不回传时
// 进度条停在 0%，本值用于验证 FrameMsg 确实推动了弹簧动画。
func barFill(b progress.Model) int {
	return strings.Count(ansi.Strip(b.View()), string(progress.DefaultFullCharHalfBlock))
}

// 进度条的弹簧动画依赖 SetPercent 返回的 cmd 产生 FrameMsg 并回传；
// 不回传时 bar 永远停在 0%（本测试驱动完整消息链验证动画逐步前进）。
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

// live 主区在任意终端尺寸下都占满内容区，并居中显示旋转指示、标题、百分比与计数。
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
		for _, want := range []string{"评测中", "%", "1/3", "已用时间"} {
			if !strings.Contains(view, want) {
				t.Fatalf("%dx%d: live view missing %q:\n%s", w, h, want, view)
			}
		}
		if !strings.Contains(view, spinFrames[0]) {
			t.Fatalf("%dx%d: live view missing spinner frame:\n%s", w, h, view)
		}
	}
}

// total=0（OnPlan 未到达）时显示准备占位，不除零、不 panic。
func TestLiveViewZeroTotal(t *testing.T) {
	m := newEvalApp("test", nil)
	view := m.liveView(80, 24)
	if !strings.Contains(view, "准备评测…") {
		t.Fatalf("live view missing planning placeholder:\n%s", view)
	}
	if !strings.Contains(view, "评测中") {
		t.Fatalf("live view missing running title:\n%s", view)
	}
}

// 完成时先进入 finishing（进度条到 100%、标题改为评测完成），
// finishTickMsg 到达后收起 live 视图，报告屏不再出现进度百分比。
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
	if !strings.Contains(live, "评测完成") {
		t.Fatalf("finishing view missing completion title:\n%s", live)
	}
	tm, _ = tm.Update(finishTickMsg{})
	m = tm.(appModel)
	if m.run != nil || m.finishing {
		t.Fatal("finishTickMsg should clear the run state")
	}
	report := m.View().Content
	if strings.Contains(report, "评测中") || strings.Contains(report, "评测完成") {
		t.Fatalf("report view still shows the live block:\n%s", report)
	}
	if strings.Contains(report, "%") {
		t.Fatalf("report view still shows a progress percentage:\n%s", report)
	}
}
