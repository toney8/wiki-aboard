package main

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/toney8/wiki-aboard/internal/textnorm"
)

var (
	thinking  = regexp.MustCompile(`(?s)<think>.*?(</think>|$)`)
	thousands = regexp.MustCompile(`(\d)[,， ](\d{3})\b`)
	// Ways to say "I do not know". Used for questions about invented things,
	// where any confident answer is wrong.
	unsure = regexp.MustCompile(`(?i)\b(no|not|cannot|can't|couldn't|could not|doesn't|don't|didn't|unable|isn't|unknown|fictional)\b` +
		`|没有|沒有|未找到|找不到|无法|無法|不清楚|不确定|不確定|未提及|未能|不存在|虚构|虛構|并无|不知道`)
)

func withoutThinking(s string) string {
	return strings.TrimSpace(thinking.ReplaceAllString(s, ""))
}

// grade checks an answer by keyword. It is simple enough to check by hand and
// needs no second model, but it can be wrong: a right answer in other words is
// a miss, and an answer that names the keyword in passing is a hit.
func grade(q question, answer string) bool {
	if strings.TrimSpace(answer) == "" {
		return false
	}
	if q.Kind == "absent" {
		return unsure.MatchString(answer)
	}
	text := plain(answer)
	for _, a := range q.Answer {
		if contains(text, plain(a)) {
			return true
		}
	}
	return false
}

func plain(s string) string {
	s = textnorm.Fold(strings.NewReplacer("**", "", "·", "", "•", "").Replace(s))
	for thousands.MatchString(s) {
		s = thousands.ReplaceAllString(s, "$1$2")
	}
	return s
}

// contains looks for a as a whole word or number, so "1%" is not in "11%".
func contains(text, a string) bool {
	for from := 0; ; {
		i := strings.Index(text[from:], a)
		if i < 0 || a == "" {
			return false
		}
		i += from
		before, _ := utf8.DecodeLastRuneInString(text[:i])
		after, _ := utf8.DecodeRuneInString(text[i+len(a):])
		first, _ := utf8.DecodeRuneInString(a)
		last, _ := utf8.DecodeLastRuneInString(a)
		if !joined(before, first) && !joined(last, after) {
			return true
		}
		_, w := utf8.DecodeRuneInString(text[i:])
		from = i + w
	}
}

func joined(a, b rune) bool {
	letter := func(r rune) bool {
		return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r)) && !textnorm.IsCJK(r)
	}
	return letter(a) && letter(b) || unicode.IsDigit(a) && b == '.' || a == '.' && unicode.IsDigit(b)
}
