package ui

import (
	"strings"
)

// Steps renders a titled list of next actions with a consistent arrow gutter.
type Steps struct {
	title string
	items []string
}

func NewSteps(title string, items ...string) *Steps {
	return &Steps{title: title, items: items}
}

func (s *Steps) Render() string {
	if len(s.items) == 0 {
		return ""
	}
	var b strings.Builder
	if s.title != "" {
		b.WriteString(Render(Dim, s.title))
		b.WriteByte('\n')
	}
	for _, item := range s.items {
		b.WriteString("  ")
		b.WriteString(Render(Dim, "→"))
		b.WriteByte(' ')
		b.WriteString(item)
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}
