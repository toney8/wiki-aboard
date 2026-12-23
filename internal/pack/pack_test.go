package pack

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toney8/wiki-aboard/internal/textnorm"
)

func library(t *testing.T) *Pack {
	t.Helper()
	out := filepath.Join(t.TempDir(), "a b?#%.pack")
	st, err := Build(out, []string{"../../testdata/fixture.zim"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if st.Articles != 9 {
		t.Errorf("%d articles", st.Articles)
	}
	p, err := Open(out)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	return p
}

func TestSearch(t *testing.T) {
	p := library(t)
	for _, c := range []struct{ question, title, text string }{
		{"Do I need to tip in Reykjavik?", "Reykjavik", "Tipping is not expected"}, // deep inside a long article
		{"emergency number in the capital of Iceland", "Reykjavik", "112"},         // through a redirect
		{"tap water Rejkjavik", "Reykjavik", "safe to drink"},                      // misspelt redirect
		{"walk from the port of Skagway to town", "Cruise ports", "Skagway | 9"},   // a table cell of one digit
		{"Avogadro constant", "Avogadro constant", "10^23"},
		{"Java", "Java", "island"},
		{"Java programming language", "Java (programming language)", "1995"},
		{"台北吃饭要给小费吗", "臺北", "不需要給小費"}, // Simplified question, Traditional article
		{"東京的緊急電話", "东京", "119"},      // and the other way round
		{"量子力學是什麼", "量子力学", "普朗克"},
	} {
		hits, err := p.Search(context.Background(), c.question, 900)
		if err != nil {
			t.Fatal(err)
		}
		if len(hits) == 0 || hits[0].Title != c.title {
			t.Errorf("%s: got %+v", c.question, hits)
			continue
		}
		var all strings.Builder
		for _, h := range hits {
			all.WriteString(h.Text)
		}
		if !strings.Contains(all.String(), c.text) {
			t.Errorf("%s: %q not in %q", c.question, c.text, all.String())
		}
	}
}

func TestNothingFound(t *testing.T) {
	p := library(t)
	for _, q := range []string{"zebra", "", "???", `"`, `NEAR(a b) OR title:*`, "斑马"} {
		hits, err := p.Search(context.Background(), q, 900)
		if err != nil || len(hits) != 0 {
			t.Errorf("%q: %v, %v", q, hits, err)
		}
	}
}

func TestBudgetHolds(t *testing.T) {
	p := library(t)
	for _, budget := range []int{40, 100, 300, 900} {
		hits, err := p.Search(context.Background(), "old town lanes shops Reykjavik", budget)
		if err != nil || len(hits) == 0 {
			t.Fatal(hits, err)
		}
		n := 0
		for _, h := range hits {
			n += textnorm.EstimateTokens(h.Title + h.Section + h.Text)
		}
		if n > budget+15 {
			t.Errorf("budget %d: %d tokens", budget, n)
		}
	}
}

func TestBuildIsSafe(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "x.pack")
	if _, err := Build(out, []string{"no-such.zim"}, nil); err == nil {
		t.Error("built from a missing file")
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left %v behind", left)
	}
	os.WriteFile(out, []byte("mine"), 0o644)
	if _, err := Build(out, []string{"../../testdata/fixture.zim"}, nil); err == nil {
		t.Error("overwrote a file")
	}
	if _, err := Open(out); err == nil {
		t.Error("opened a file that is no pack")
	}
}
