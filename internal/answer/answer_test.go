package answer

import "testing"

func TestExtract(t *testing.T) {
	tests := []struct {
		name     string
		extract  string
		fallback string
		text     string
		want     string
	}{
		{"boxed simple", "boxed", "", `The answer is \boxed{4049}.`, "4049"},
		{"boxed nested", "boxed", "", `\boxed{\frac{1980}{169}}`, `\frac{1980}{169}`},
		{"boxed last", "boxed", "", `first \boxed{1} then \boxed{2}`, "2"},
		{"boxed spacing", "boxed", "", `\boxed { 42 }`, "42"},
		{"boxed escaped", "boxed", "", `\boxed{1} \{not a box\}`, "1"},
		{"boxed fallback", "boxed", "last_integer", `no box, answer 42`, "42"},
		{"answer line", "answer_line", "", "reasoning\nANSWER: 1/2\n", "1/2"},
		{"answer line last", "answer_line", "", "ANSWER: 1\nANSWER: 2\n", "2"},
		{"last integer", "last_integer", "", "x = 42 and y = 7", "7"},
		{"choice", "choice", "", "D", "D"},
		{"choice sentence", "choice", "", "The correct answer is C.", "C"},
		{"choice paren", "choice", "", "(B) because ...", "B"},
		{"choice none", "choice", "", "no letter here", ""},
		{"none", "", "", `\boxed{1}`, ""},
		{"unknown", "nope", "last_integer", "value 9", "9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Extract(tt.extract, tt.fallback, tt.text); got != tt.want {
				t.Fatalf("Extract(%q, %q, %q) = %q, want %q", tt.extract, tt.fallback, tt.text, got, tt.want)
			}
		})
	}
}

func TestExtractWithPattern(t *testing.T) {
	tests := []struct {
		name     string
		extract  string
		fallback string
		pattern  string
		text     string
		want     string
	}{
		{"capture group", "regex", "", `answer:\s*([0-9]+)`, "The answer: 42", "42"},
		{"full match", "regex", "", `[0-9]+`, "The answer is 4049", "4049"},
		{"no match", "regex", "", `answer:\s*([0-9]+)`, "nothing here", ""},
		{"fallback", "regex", "last_integer", `answer:\s*([0-9]+)`, "value 9", "9"},
		{"invalid pattern", "regex", "", `(`, "anything", ""},
		{"empty pattern", "regex", "", "", "anything", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ExtractWithPattern(tt.extract, tt.fallback, tt.pattern, tt.text); got != tt.want {
				t.Fatalf("ExtractWithPattern(%q, %q, %q, %q) = %q, want %q", tt.extract, tt.fallback, tt.pattern, tt.text, got, tt.want)
			}
		})
	}
}
