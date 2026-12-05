// Hand-written filter form (instead of huh): transparent background and full key control.
// Keyword input plus status/agent/model/skill/mcp selects; up/down move fields, left/right change options,
// enter applies and esc cancels.
package cli

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/agore-dev/agore-eval/internal/ui"
)

// filterSelect is a dimension selector: left/right cycle through options.
type filterSelect struct {
	label   string
	options []string
	choice  int
}

func (s *filterSelect) value() string {
	if s.choice <= 0 || s.choice >= len(s.options) {
		return ""
	}
	return s.options[s.choice]
}

// filterForm is the hand-written filter form.
type filterForm struct {
	keyword   textinput.Model
	selects   []filterSelect
	focus     int
	done      bool
	cancelled bool
}

func newFilterForm(crit filterCriteria, agents, models, skills, mcps []string) *filterForm {
	ti := textinput.New()
	ti.Placeholder = "substring across columns"
	ti.SetValue(crit.keyword)
	ti.Focus()
	styles := textinput.DefaultDarkStyles()
	styles.Focused.Text = lipgloss.NewStyle().Foreground(lipgloss.Color("231"))
	styles.Focused.Placeholder = lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	styles.Blurred.Text = lipgloss.NewStyle().Foreground(lipgloss.Color("231"))
	ti.SetStyles(styles)
	mk := func(label string, vals []string, cur string) filterSelect {
		opts := append([]string{"all"}, vals...)
		choice := 0
		for i, v := range opts {
			if v == cur {
				choice = i
			}
		}
		return filterSelect{label: label, options: opts, choice: choice}
	}
	return &filterForm{
		keyword: ti,
		selects: []filterSelect{
			mk("Status", []string{"passed", "failed", "error", "skipped"}, crit.status),
			mk("Agent", agents, crit.agent),
			mk("Model", models, crit.model),
			mk("Skill", skills, crit.skill),
			mk("MCP", mcps, crit.mcp),
		},
	}
}

func (f *filterForm) criteria() filterCriteria {
	return filterCriteria{
		keyword: strings.TrimSpace(f.keyword.Value()),
		status:  f.selects[0].value(),
		agent:   f.selects[1].value(),
		model:   f.selects[2].value(),
		skill:   f.selects[3].value(),
		mcp:     f.selects[4].value(),
	}
}

func (f *filterForm) Init() tea.Cmd { return textinput.Blink }

func (f *filterForm) Update(msg tea.Msg) (*filterForm, tea.Cmd) {
	if km, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(km, keyFormEsc):
			f.cancelled = true
			return f, nil
		case key.Matches(km, keyApply):
			f.done = true
			return f, nil
		case key.Matches(km, keyFormUp):
			n := len(f.selects) + 1
			f.focus = (f.focus - 1 + n) % n
			f.syncFocus()
			return f, nil
		case key.Matches(km, keyFormDown):
			n := len(f.selects) + 1
			f.focus = (f.focus + 1) % n
			f.syncFocus()
			return f, nil
		case key.Matches(km, keyFormLeft):
			if f.focus > 0 {
				sel := &f.selects[f.focus-1]
				sel.choice = (sel.choice - 1 + len(sel.options)) % len(sel.options)
			}
			return f, nil
		case key.Matches(km, keyFormRight):
			if f.focus > 0 {
				sel := &f.selects[f.focus-1]
				sel.choice = (sel.choice + 1) % len(sel.options)
			}
			return f, nil
		}
	}
	if f.focus == 0 {
		var cmd tea.Cmd
		f.keyword, cmd = f.keyword.Update(msg)
		return f, cmd
	}
	return f, nil
}

func (f *filterForm) syncFocus() {
	if f.focus == 0 {
		f.keyword.Focus()
	} else {
		f.keyword.Blur()
	}
}

func (f *filterForm) View() string {
	var b strings.Builder
	label := lipgloss.NewStyle().Foreground(lipgloss.Color("231")).Render("Keyword")
	if f.focus == 0 {
		label = ui.Header.Render("Keyword")
	}
	b.WriteString(label + "\n" + f.keyword.View() + "\n\n")
	for i, sel := range f.selects {
		lbl := sel.label
		val := sel.options[sel.choice]
		if f.focus == i+1 {
			lbl = ui.Header.Render(sel.label)
			val = lipgloss.NewStyle().Foreground(lipgloss.Color("62")).Render("‹ " + val + " ›")
		} else {
			val = ui.Render(ui.Dim, val)
		}
		b.WriteString(lbl + "\n" + val)
		if i < len(f.selects)-1 {
			b.WriteString("\n\n")
		}
	}
	return b.String()
}
