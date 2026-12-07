// Package answer implements benchmark-level extraction of a final answer from
// an agent response. It deliberately keeps the raw response untouched: the
// extracted value is stored separately as Result.Answer.
package answer

import (
	"regexp"
	"strings"
)

var (
	answerLineRE = regexp.MustCompile(`(?im)^\s*ANSWER\s*:\s*(.+?)\s*$`)
	integerRE    = regexp.MustCompile(`\b\d+\b`)
	choiceRE     = regexp.MustCompile(`\b([A-D])\b`)
)

// Extract applies an extraction policy. Supported policies are boxed,
// answer_line, last_integer, choice, and regex. An empty result falls back to
// fallback when it names a different supported policy.
func Extract(extract, fallback, text string) string {
	return ExtractWithPattern(extract, fallback, "", text)
}

// ExtractWithPattern is Extract with an optional regular expression for the
// regex policy. When the expression has a capture group the first group is
// returned, otherwise the full match.
func ExtractWithPattern(extract, fallback, pattern, text string) string {
	value := extractOne(extract, pattern, text)
	if strings.TrimSpace(value) == "" && fallback != "" && fallback != extract {
		value = extractOne(fallback, pattern, text)
	}
	return strings.TrimSpace(value)
}

func extractOne(policy, pattern, text string) string {
	switch strings.ToLower(strings.TrimSpace(policy)) {
	case "boxed":
		return lastBoxed(text)
	case "answer_line":
		return lastAnswerLine(text)
	case "last_integer":
		return lastInteger(text)
	case "choice":
		return firstChoice(text)
	case "regex":
		return firstRegex(pattern, text)
	default:
		return ""
	}
}

// firstRegex returns the first match of pattern. A capture group takes
// precedence over the full match.
func firstRegex(pattern, text string) string {
	if strings.TrimSpace(pattern) == "" {
		return ""
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return ""
	}
	m := re.FindStringSubmatch(text)
	if len(m) == 0 {
		return ""
	}
	if len(m) > 1 {
		return m[1]
	}
	return m[0]
}

// firstChoice returns the first standalone uppercase A-D. It is intended for
// multiple-choice benchmarks whose prompt ends with "Answer:" and whose model
// response starts with the chosen letter.
func firstChoice(text string) string {
	m := choiceRE.FindStringSubmatch(text)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func lastAnswerLine(text string) string {
	matches := answerLineRE.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return ""
	}
	return matches[len(matches)-1][1]
}

func lastInteger(text string) string {
	matches := integerRE.FindAllString(text, -1)
	if len(matches) == 0 {
		return ""
	}
	return matches[len(matches)-1]
}

// lastBoxed returns the content of the last non-empty \boxed{...} or
// \fbox{...}. Braces are matched with nesting, and escaped braces such as \{ are
// ignored.
func lastBoxed(text string) string {
	best := ""
	for i := 0; i < len(text); {
		if text[i] != '\\' {
			i++
			continue
		}
		nameLen := 0
		switch {
		case strings.HasPrefix(text[i:], `\boxed`):
			nameLen = len(`\boxed`)
		case strings.HasPrefix(text[i:], `\fbox`):
			nameLen = len(`\fbox`)
		default:
			i++
			continue
		}
		j := i + nameLen
		for j < len(text) && (text[j] == ' ' || text[j] == '\t' || text[j] == '\n' || text[j] == '\r') {
			j++
		}
		if j >= len(text) || text[j] != '{' {
			i++
			continue
		}
		end, ok := matchBrace(text, j)
		if !ok {
			i++
			continue
		}
		if content := strings.TrimSpace(text[j+1 : end]); content != "" {
			best = content
		}
		i = end + 1
	}
	return best
}

func matchBrace(text string, open int) (int, bool) {
	depth := 0
	for i := open; i < len(text); i++ {
		if escaped(text, i) {
			continue
		}
		switch text[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i, true
			}
		}
	}
	return 0, false
}

func escaped(text string, i int) bool {
	n := 0
	for j := i - 1; j >= 0 && text[j] == '\\'; j-- {
		n++
	}
	return n%2 == 1
}
