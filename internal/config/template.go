package config

import (
	"fmt"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/dataset"
	"strconv"
	"strings"
	"text/template"
)

type TemplateData struct {
	Case      core.CaseSpec
	Workspace string
	Turn      int
	SessionID string
	Input     string
	Run       struct{ ID string }
	Agent     struct{ Name string }
	Model     struct {
		Provider, ID, Ref, Protocol, BaseURL, APIKeyEnv string
		Context, Output                                 int
	}
	Skill     struct{ Name, Dir string }
	MCP       struct{ Name, URL, ConfigPath string }
	Benchmark struct{ Name string }
	Cell      core.Cell
}

var templateFuncs = template.FuncMap{"letter": func(v any) string {
	s := strings.TrimSpace(fmt.Sprint(v))
	if n, err := strconv.Atoi(s); err == nil && n >= 0 && n <= 25 {
		return string(rune('A' + n))
	}
	return s
}}

func Render(text string, data any) (string, error) {
	if !strings.Contains(text, "{{") {
		return text, nil
	}
	t, err := template.New("v").Option("missingkey=error").Funcs(templateFuncs).Parse(text)
	if err != nil {
		return "", fmt.Errorf("template parse %q: %w", text, err)
	}
	var b strings.Builder
	if err := t.Execute(&b, data); err != nil {
		return "", fmt.Errorf("template execute %q: %w", text, err)
	}
	return b.String(), nil
}
func RenderSlice(values []string, data any) ([]string, error) {
	out := make([]string, 0, len(values))
	for _, v := range values {
		r, err := Render(v, data)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}
func RenderValue(v any, data any) (any, error) {
	switch t := v.(type) {
	case string:
		return Render(t, data)
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			r, err := RenderValue(item, data)
			if err != nil {
				return nil, err
			}
			out[i] = r
		}
		return out, nil
	case []string:
		return RenderSlice(t, data)
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, item := range t {
			r, err := RenderValue(item, data)
			if err != nil {
				return nil, err
			}
			out[k] = r
		}
		return out, nil
	default:
		return v, nil
	}
}
func MergeEnv(base []string, overrides map[string]string) []string {
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		k := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			k = kv[:i]
		}
		if _, ok := overrides[k]; !ok {
			out = append(out, kv)
		}
	}
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}
func renderMapValue(v any, data any) (any, error) {
	switch t := v.(type) {
	case string:
		return Render(t, data)
	case map[string]any:
		return renderMap(t, data)
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			rendered, err := renderMapValue(item, data)
			if err != nil {
				return nil, err
			}
			out[i] = rendered
		}
		return out, nil
	case []string:
		return RenderSlice(t, data)
	default:
		return v, nil
	}
}
func renderMap(m map[string]any, data any) (map[string]any, error) {
	out := make(map[string]any, len(m))
	for k, v := range m {
		rendered, err := renderMapValue(v, data)
		if err != nil {
			return nil, err
		}
		out[k] = rendered
	}
	return out, nil
}
func renderCalls(calls []core.ExpectedToolCall, data any) ([]core.ExpectedToolCall, error) {
	out := make([]core.ExpectedToolCall, 0, len(calls))
	for _, call := range calls {
		c := core.ExpectedToolCall{}
		var err error
		if c.Tool, err = Render(call.Tool, data); err != nil {
			return nil, err
		}
		if call.Args != nil {
			if c.Args, err = renderMap(call.Args, data); err != nil {
				return nil, err
			}
		}
		out = append(out, c)
	}
	return out, nil
}
func expandCase(c core.CaseSpec, data any) (core.CaseSpec, error) {
	out := core.CaseSpec{}
	var err error
	if out.ID, err = Render(c.ID, data); err != nil {
		return out, err
	}
	if out.System, err = Render(c.System, data); err != nil {
		return out, err
	}
	if out.Input, err = Render(c.Input, data); err != nil {
		return out, err
	}
	if out.Tags, err = RenderSlice(c.Tags, data); err != nil {
		return out, err
	}
	if out.Setup, err = RenderSlice(c.Setup, data); err != nil {
		return out, err
	}
	if out.Workspace, err = Render(c.Workspace, data); err != nil {
		return out, err
	}
	if out.Expected, err = renderMap(c.Expected, data); err != nil {
		return out, err
	}
	if out.Trajectory, err = renderCalls(c.Trajectory, data); err != nil {
		return out, err
	}
	if len(c.Turns) > 0 {
		out.Turns = make([]core.TurnSpec, len(c.Turns))
		for i, turn := range c.Turns {
			t := core.TurnSpec{}
			if t.Input, err = Render(turn.Input, data); err != nil {
				return out, err
			}
			if t.Expected, err = renderMap(turn.Expected, data); err != nil {
				return out, err
			}
			if t.Trajectory, err = renderCalls(turn.Trajectory, data); err != nil {
				return out, err
			}
			out.Turns[i] = t
		}
	}
	if out.Metadata, err = renderMap(c.Metadata, data); err != nil {
		return out, err
	}
	return out, nil
}
func rowContext(row dataset.Row, index int) any {
	return struct {
		Row      dataset.Row
		RowIndex int
	}{row, index}
}
