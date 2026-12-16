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

func Extract(extract, fallback, text string) string { return ExtractWithPattern(extract, fallback, "", text) }
func ExtractWithPattern(extract, fallback, pattern, text string) string {
	value := extractOne(extract, pattern, text)
	if strings.TrimSpace(value) == "" && fallback != "" && fallback != extract { value = extractOne(fallback, pattern, text) }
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
func firstRegex(pattern, text string) string {
	if strings.TrimSpace(pattern) == "" { return "" }
	re, err := regexp.Compile(pattern)
	if err != nil { return "" }
	m := re.FindStringSubmatch(text)
	if len(m) == 0 { return "" }
	if len(m) > 1 { return m[1] }
	return m[0]
}
func firstChoice(text string) string {
	m := choiceRE.FindStringSubmatch(text)
	if len(m) < 2 { return "" }
	return m[1]
}
func lastAnswerLine(text string) string {
	matches := answerLineRE.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 { return "" }
	return matches[len(matches)-1][1]
}
func lastInteger(text string) string {
	matches := integerRE.FindAllString(text, -1)
	if len(matches) == 0 { return "" }
	return matches[len(matches)-1]
}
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
		for j < len(text) && (text[j] == ' ' || text[j] == '\t' || text[j] == '\n' || text[j] == '\r') { j++ }
		if j >= len(text) || text[j] != '{' {
			i++
			continue
		}
		end, ok := matchBrace(text, j)
		if !ok {
			i++
			continue
		}
		if content := strings.TrimSpace(text[j+1 : end]); content != "" { best = content }
		i = end + 1
	}
	return best
}
func matchBrace(text string, open int) (int, bool) {
	depth := 0
	for i := open; i < len(text); i++ {
		if escaped(text, i) { continue }
		switch text[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 { return i, true }
		}
	}
	return 0, false
}
func escaped(text string, i int) bool {
	n := 0
	for j := i - 1; j >= 0 && text[j] == '\\'; j-- { n++ }
	return n%2 == 1
}
