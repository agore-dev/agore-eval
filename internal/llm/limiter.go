package llm

import (
	"fmt"
	"strings"
)

type Limiter struct {
	MaxSteps, Steps           int
	MaxUSD                    float64
	InputTokens, OutputTokens int
	CostUSD                   float64
	LastTool                  string
}

func MaxStepsError(steps, maxSteps int, lastTool string) error {
	lastTool = strings.TrimSpace(lastTool)
	if lastTool == "" { lastTool = "none" }
	return fmt.Errorf("agent max_steps exceeded: steps=%d max_steps=%d last_tool=%s", steps, maxSteps, lastTool)
}
func (l *Limiter) SetLastTool(name string) {
	if l == nil { return }
	if name = strings.TrimSpace(name); name != "" { l.LastTool = name }
}
func (l *Limiter) Check() error {
	if l == nil { return nil }
	if l.MaxSteps > 0 && l.Steps >= l.MaxSteps { return MaxStepsError(l.Steps, l.MaxSteps, l.LastTool) }
	if l.MaxUSD > 0 && l.CostUSD >= l.MaxUSD { return fmt.Errorf("agent max_usd exceeded: %.6f >= %.6f", l.CostUSD, l.MaxUSD) }
	return nil
}
func (l *Limiter) Add(in, out int, cost float64) {
	if l == nil { return }
	l.Steps++
	l.InputTokens += in
	l.OutputTokens += out
	l.CostUSD += cost
}
