package graders

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/agore-dev/agore-eval/internal/core"
)

// known holds the six core built-in scorers plus compatibility aliases that
// forward to them.
var known = map[string]struct{}{
	"exact": {}, "regex": {}, "file": {},
	"trajectory": {}, "llm_judge": {}, "command": {},
	// Compatibility aliases.
	"contains": {}, "file_exists": {}, "file_contains": {}, "file_equals": {},
}

// removed names efficiency scorers that now belong to agent.limits or CI gates.
var removed = map[string]struct{}{
	"max_usd": {}, "max_steps": {}, "max_latency": {},
}

// Known reports whether ref names a built-in grader.
func Known(ref string) bool {
	_, ok := known[ref]
	return ok
}

// ValidateSpec catches unknown graders and missing required arguments before a
// run starts, so a typo fails validation instead of turning every case into an
// error score.
func ValidateSpec(spec core.GraderSpec) error {
	if spec.Ref == "" {
		return fmt.Errorf("grader ref is required")
	}
	if _, ok := removed[spec.Ref]; ok {
		return fmt.Errorf("grader %q was removed; use agent.limits or metrics/ci gate instead", spec.Ref)
	}
	if !Known(spec.Ref) {
		return fmt.Errorf("unknown grader %q", spec.Ref)
	}
	require := func(key string) error {
		if _, ok := spec.Args[key]; !ok {
			return fmt.Errorf("grader %q requires args.%s", spec.Ref, key)
		}
		return nil
	}
	switch spec.Ref {
	case "regex":
		return require("pattern")
	case "command":
		return require("command")
	case "file", "file_exists":
		if err := require("path"); err != nil {
			return err
		}
		if spec.Ref == "file" {
			if pattern, ok := spec.Args["regex"]; ok {
				if _, err := regexp.Compile(fmt.Sprint(pattern)); err != nil {
					return fmt.Errorf("grader %q: args.regex is not a valid regular expression: %w", spec.Ref, err)
				}
			}
		}
		return nil
	case "file_contains", "file_equals":
		if err := require("path"); err != nil {
			return err
		}
		return require("text")
	case "trajectory":
		if err := require("match"); err != nil {
			return err
		}
		switch strings.ToLower(strings.TrimSpace(fmt.Sprint(spec.Args["match"]))) {
		case "exact", "in_order", "in-order", "any_order", "any-order":
		default:
			return fmt.Errorf("grader %q: args.match must be exact, in_order, or any_order", spec.Ref)
		}
		if v, ok := spec.Args["threshold"]; ok {
			f, err := strconv.ParseFloat(fmt.Sprint(v), 64)
			if err != nil || f < 0 || f > 1 {
				return fmt.Errorf("grader %q: args.threshold must be between 0 and 1", spec.Ref)
			}
		}
		return nil
	}
	return nil
}
