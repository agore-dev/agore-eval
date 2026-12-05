// Spinner wraps a long operation with the bubbles spinner: interactive mode shows a spinner,
// while pipes / --no-color run synchronously with no extra output.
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

// Spinner runs fn asynchronously and shows msg with a spinner in interactive mode; output goes to stderr so stdout stays clean.
// If the terminal is unavailable or the program is interrupted, it falls back to running synchronously.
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
