package extract

import (
	"strings"
	"testing"

	"github.com/toney8/wiki-aboard/internal/textnorm"
)

func text(t *testing.T, html string) string {
	t.Helper()
	ps, err := Passages("T", []byte("<body>"+html+"</body>"))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, p := range ps {
		b.WriteString("[" + p.Section + "] " + p.Text + "\n")
	}
	return b.String()
}

func TestKeepsMeaning(t *testing.T) {
	for _, c := range []struct{ name, html, want string }{
		{"exponent", `<p>6.02×10<sup>23</sup> and 10<sup>−31</sup></p>`, "[] 6.02×10^23 and 10^-31\n"},
		{"ordinal and subscript", `<p>19<sup>th</sup> H<sub>2</sub>O</p>`, "[] 19th H2O\n"},
		{"footnote mark", `<p>Rome<sup class="reference"><a>[1]</a></sup> fell.</p>`, "[] Rome fell.\n"},
		{"formula once", `<p>So <span class="mwe-math-element"><math alttext="{\displaystyle a^{2}}"></math><img alt="{\displaystyle a^{2}}" class="mwe-math-fallback-image"></span> holds</p>`, "[] So a^{2} holds\n"},
		{"table row", `<table><tr><th>Port</th><th>Min</th></tr><tr><td>Juneau</td><td>5</td></tr></table>`, "[] Port | Min\nJuneau | 5\n"},
		{"infobox", `<table><tr><th>Capital</th><td>Reykjavik</td></tr></table>`, "[] Capital: Reykjavik\n"},
		{"section path", `<h2>Buy</h2><h3>Tipping</h3><p>None.</p><h2>Eat</h2><p>Fish.</p>`, "[Buy › Tipping] None.\n[Eat] Fish.\n"},
		{"skipped sections", `<p>Lead.</p><h2>參考文獻</h2><p>x1</p><h3>Books</h3><p>x2</p><h2>See also</h2><p>x3</p><h2>Sights</h2><p>Falls.</p>`, "[] Lead.\n[Sights] Falls.\n"},
		{"chemical formula", `<p>It is <span class="chemf nowrap">N<span><sup></sup><br><sub>2</sub></span>O</span>.</p>`, "[] It is N2O.\n"},
		{"licence note", `<p>Text</p><!--htdig_noindex--><div>This article is issued from Wikipedia.</div><!--/htdig_noindex--><p>More</p>`, "[] Text\nMore\n"},
		{"page furniture", `<style>p{}</style><div class="navbox">junk</div><p style="display: none">junk</p><p>Text</p>`, "[] Text\n"},
	} {
		if got := text(t, c.html); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

func TestPassageSizes(t *testing.T) {
	for name, para := range map[string]string{
		"english":      strings.Repeat("The harbour lies north of the old town. ", 200),
		"chinese":      strings.Repeat("港口在老城的北边，步行十分钟可到。", 200),
		"no sentences": strings.Repeat("港", 3000),
	} {
		ps, _ := Passages("T", []byte("<p>"+para+"</p>"))
		total := 0
		for _, p := range ps {
			if n := textnorm.EstimateTokens(p.Text); n > limit+1 {
				t.Errorf("%s: passage of %d tokens", name, n)
			}
			total += len(strings.Join(strings.Fields(p.Text), ""))
		}
		if want := len(strings.ReplaceAll(para, " ", "")); total != want {
			t.Errorf("%s: kept %d of %d bytes", name, total, want)
		}
	}
}

func TestSplitTableRepeatsHeader(t *testing.T) {
	var rows strings.Builder
	for range 200 {
		rows.WriteString("<tr><td>Some harbour town</td><td>12</td></tr>")
	}
	ps, _ := Passages("T", []byte("<table><tr><th>Port</th><th>Minutes</th></tr>"+rows.String()+"</table>"))
	if len(ps) < 3 {
		t.Fatalf("%d passages", len(ps))
	}
	for i, p := range ps {
		if !strings.HasPrefix(p.Text, "Port | Minutes\n") {
			t.Errorf("passage %d starts %.30q", i, p.Text)
		}
	}
}
