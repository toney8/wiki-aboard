// Package textnorm turns text into search tokens. The builder and the server
// both use it, so a query is always cut up the same way as the articles were.
package textnorm

import (
	_ "embed"
	"math"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// t2sData maps Traditional Chinese characters to Simplified ones, one pair per
// line. Derived from OpenCC's TSCharacters.txt (Apache-2.0), see NOTICE.
//
//go:embed t2s.txt
var t2sData string

var t2s = func() map[rune]rune {
	m := make(map[rune]rune, 4200)
	for line := range strings.Lines(t2sData) {
		if r := []rune(strings.TrimSpace(line)); len(r) == 2 {
			m[r[0]] = r[1]
		}
	}
	return m
}()

// Fold lower-cases s, removes Latin accents, unifies full-width forms and maps
// Traditional Chinese characters to Simplified ones.
func Fold(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range norm.NFKD.String(s) {
		if r >= 0x300 && r <= 0x36f {
			continue // combining accent
		}
		if v, ok := t2s[r]; ok {
			r = v
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return norm.NFC.String(b.String())
}

// Key is the form titles are compared in: folded, with single spaces between
// words and no punctuation.
func Key(s string) string {
	return strings.Join(strings.FieldsFunc(Fold(s), func(r rune) bool { return !isWord(r) }), " ")
}

func isWord(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.M, r)
}

// IsCJK reports whether r belongs to a script written without spaces that the
// tokenizer cuts into pairs of characters.
func IsCJK(r rune) bool {
	return r == 0x30fc || unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

// Tokens cuts s into search tokens. Words stay whole; a run of Chinese,
// Japanese or Korean characters becomes overlapping pairs ("量子力学" gives
// 量子, 子力, 力学), which needs no dictionary on the phone.
func Tokens(s string) []string {
	var out []string
	var word, cjk []rune
	flush := func() {
		if len(word) > 0 {
			out = append(out, string(word))
			word = word[:0]
		}
		if len(cjk) == 1 {
			out = append(out, string(cjk))
		}
		for i := 0; i+1 < len(cjk); i++ {
			out = append(out, string(cjk[i:i+2]))
		}
		cjk = cjk[:0]
	}
	for _, r := range Fold(s) {
		switch {
		case IsCJK(r):
			if len(word) > 0 {
				flush()
			}
			cjk = append(cjk, r)
		case isWord(r):
			if len(cjk) > 0 {
				flush()
			}
			word = append(word, r)
		default:
			flush()
		}
	}
	flush()
	return out
}

var stop = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`a an and any are as at be been but by can could did do does for from had has have
		how i if in into is it its me my need of on or our should so some tell than that the their them there these they
		this to us was we were what when where which who whom whose why will with would you your about please give
		什么 怎么 怎样 如何 为什 是什 么是 多少 是多 哪里 哪个 哪些 哪一 在哪 是谁 谁是 是否 可以 需要 请问 告诉 诉我 我想 想知 知道
		有没 没有 能不 不能 是不 不是 要不 不要 吗 呢 的 是 了`) {
		m[w] = true
	}
	return m
}()

// OnlyStopWords reports whether s holds nothing but question words.
func OnlyStopWords(s string) bool {
	for _, t := range Tokens(s) {
		if !stop[t] {
			return false
		}
	}
	return true
}

// QueryTokens is Tokens without question words and repeats. A query made only
// of such words keeps them, so that "The Who" still finds something.
func QueryTokens(s string) []string {
	all := Tokens(s)
	var kept []string
	seen := map[string]bool{}
	for _, t := range all {
		if !stop[t] && !seen[t] {
			seen[t] = true
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		return all
	}
	return kept
}

// EstimateTokens guesses how many model tokens s takes: one per CJK character
// and one per 3.5 other characters. It leans high, so budgets hold.
func EstimateTokens(s string) int {
	var cjk, other int
	for _, r := range s {
		if IsCJK(r) {
			cjk++
		} else {
			other++
		}
	}
	return cjk + int(math.Ceil(float64(other)/3.5))
}
