package cli

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/agore-dev/agore-eval/internal/core"
)

func TestProgressCtrlCCancelsAndQuits(t *testing.T) {
	m := newProgressModel([]core.Cell{{Agent: "a", Benchmark: "b"}})
	canceled := false
	m.cancel = func() { canceled = true }
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if !canceled {
		t.Fatal("ctrl+c did not call cancel")
	}
	if cmd == nil {
		t.Fatal("ctrl+c returned nil command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("ctrl+c command = %T, want tea.QuitMsg", cmd())
	}
}
