// Spinner 用 bubbles 的 spinner 组件包装耗时操作：交互模式下显示旋转指示，
// 管道 / --no-color 环境直接同步执行，不产生额外输出。
package ui

import (
	"fmt"
	"os"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
)

type spinDone struct {
	value any
	err   error
}

type spinModel struct {
	spinner spinner.Model
	msg     string
	fn      func() (any, error)
	done    bool
	value   any
	err     error
}

func (m spinModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, func() tea.Msg {
		v, err := m.fn()
		return spinDone{value: v, err: err}
	})
}

func (m spinModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case spinDone:
		m.done = true
		m.value, m.err = msg.value, msg.err
		return m, tea.Quit
	}
	return m, nil
}

func (m spinModel) View() tea.View {
	if m.done {
		return tea.NewView("")
	}
	return tea.NewView(fmt.Sprintf("%s %s", m.spinner.View(), m.msg))
}

// Spinner 异步执行 fn 并在交互模式下用 spinner 显示 msg；输出走 stderr，stdout 保持纯净。
// 终端不可用或程序被中断时回退为同步执行的结果。
func Spinner(msg string, fn func() (any, error)) (any, error) {
	if !interactive {
		return fn()
	}
	m := spinModel{
		msg: msg,
		fn:  fn,
		spinner: spinner.New(
			spinner.WithSpinner(spinner.Dot),
			spinner.WithStyle(Green),
		),
	}
	final, err := tea.NewProgram(m, tea.WithOutput(os.Stderr)).Run()
	if err != nil {
		return m.fn()
	}
	fm, ok := final.(spinModel)
	if !ok || !fm.done {
		return m.fn()
	}
	return fm.value, fm.err
}
