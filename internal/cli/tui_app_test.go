package cli

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/agore-dev/agore-eval/internal/core"
)

// 进度条的弹簧动画依赖 SetPercent 返回的 cmd 产生 FrameMsg 并回传；
// 不回传时 bar 永远停在 0%（本测试驱动完整消息链验证动画前进）。
func TestProgressBarAnimatesOnFrameMsg(t *testing.T) {
	var tm tea.Model = newEvalApp("test", nil)
	tm, _ = tm.(appModel).Update(evalPlanMsg(4))
	var cmd tea.Cmd
	tm, cmd = tm.(appModel).Update(evalResultMsg{r: core.Result{
		Status: core.StatusPassed,
		Cell:   core.Cell{Agent: "a", Benchmark: "b"},
	}})
	for i := 0; i < 240 && cmd != nil; i++ {
		msg := cmd()
		if msg == nil {
			break
		}
		tm, cmd = tm.(appModel).Update(msg)
	}
	if got := tm.(appModel).run.bar.Percent(); got < 0.2 {
		t.Fatalf("progress bar did not animate: percent=%v", got)
	}
}
