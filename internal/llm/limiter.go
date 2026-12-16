package llm

import "fmt"

type Limiter struct {
	MaxSteps, Steps           int
	MaxUSD                    float64
	InputTokens, OutputTokens int
	CostUSD                   float64
}

func (l *Limiter) Check() error {
	if l == nil { return nil }
	if l.MaxSteps > 0 && l.Steps >= l.MaxSteps { return fmt.Errorf("agent max_steps exceeded: %d >= %d", l.Steps, l.MaxSteps) }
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
