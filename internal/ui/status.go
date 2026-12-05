package ui

import (
	"fmt"

	"charm.land/lipgloss/v2"
)

// StatusKind is the shared vocabulary for result and action statuses.
type StatusKind int

const (
	StatusSuccess StatusKind = iota
	StatusWarning
	StatusFailure
	StatusError
	StatusSkipped
	StatusInfo
)

func (k StatusKind) mark() string {
	switch k {
	case StatusSuccess:
		return "✓"
	case StatusWarning:
		return "!"
	case StatusFailure:
		return "✗"
	case StatusError:
		return "!"
	case StatusSkipped:
		return "-"
	default:
		return "·"
	}
}

func (k StatusKind) style() lipgloss.Style {
	switch k {
	case StatusSuccess:
		return Green
	case StatusWarning:
		return Yellow
	case StatusFailure, StatusError:
		return Red
	case StatusSkipped:
		return Yellow
	default:
		return Dim
	}
}

// StatusMark returns the styled status glyph.
func StatusMark(kind StatusKind) string {
	return Render(kind.style(), kind.mark())
}

// StatusLine returns a complete status line with the glyph and text.
func StatusLine(kind StatusKind, text string) string {
	return fmt.Sprintf("%s %s", StatusMark(kind), text)
}
