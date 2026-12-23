package textnorm

import (
	"slices"
	"testing"
)

func TestTokens(t *testing.T) {
	for in, want := range map[string][]string{
		"Reykjavík's CAFÉ 101": {"reykjavik", "s", "cafe", "101"},
		"量子力学":                 {"量子", "子力", "力学"},
		"量子力學":                 {"量子", "子力", "力学"}, // Traditional finds Simplified
		"臺北MRT捷運":              {"台北", "mrt", "捷运"},
		"茶":                    {"茶"},
		"ＡＢＣ　１２３":              {"abc", "123"},
		"東京タワー":                {"东京", "京タ", "タワ", "ワー"},
		"":                     nil,
	} {
		if got := Tokens(in); !slices.Equal(got, want) {
			t.Errorf("Tokens(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestQueryTokensDropQuestionWords(t *testing.T) {
	if got := QueryTokens("Do I need to tip in Japan?"); !slices.Equal(got, []string{"tip", "japan"}) {
		t.Errorf("got %q", got)
	}
	if got := QueryTokens("What is it?"); len(got) == 0 {
		t.Error("a question of stop words lost all its words")
	}
}

func TestKey(t *testing.T) {
	if Key("Java (programming language)") != "java programming language" || Key("臺北市") != Key("台北市") {
		t.Error(Key("Java (programming language)"), Key("臺北市"))
	}
}
