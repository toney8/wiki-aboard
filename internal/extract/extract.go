// Package extract turns the HTML of a Wikipedia or Wikivoyage page into short
// plain-text passages that a small language model can read.
package extract

import (
	"bytes"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/toney8/wiki-aboard/internal/textnorm"
)

// Passage sizes, in estimated model tokens. A passage is closed once it
// reaches target; no passage is longer than limit.
const (
	target = 180
	limit  = 300
)

// Passage is a piece of one section of an article.
type Passage struct {
	Section string // "Buy › Tipping"; empty for the lead
	Text    string
}

type block struct {
	text string
	head string // the header row, for table rows
}

type section struct {
	name   string
	skip   bool
	blocks []block
}

type extractor struct {
	sections []section
	path     []string // headings above the current text, by level
	levels   []int
	buf      strings.Builder
	title    string
}

// Passages extracts the passages of one HTML page.
func Passages(title string, page []byte) ([]Passage, error) {
	doc, err := html.Parse(bytes.NewReader(page))
	if err != nil {
		return nil, err
	}
	x := &extractor{sections: []section{{}}, title: title}
	if body := find(doc, atom.Body); body != nil {
		x.children(body)
	}
	x.flush("")
	var out []Passage
	for _, s := range x.sections {
		if !s.skip {
			out = append(out, pack(s)...)
		}
	}
	return out, nil
}

func find(n *html.Node, a atom.Atom) *html.Node {
	if n.Type == html.ElementNode && n.DataAtom == a {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if f := find(c, a); f != nil {
			return f
		}
	}
	return nil
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// Page furniture: navigation boxes, edit links, footnote marks, notices.
var skipClass = map[string]bool{
	"reference": true, "references": true, "reflist": true, "mw-references-wrap": true, "mw-cite-backlink": true,
	"mw-editsection": true, "navbox": true, "navbox-styles": true, "vertical-navbox": true, "metadata": true,
	"noprint": true, "hatnote": true, "toc": true, "ambox": true, "sistersitebox": true, "catlinks": true,
	"printfooter": true, "mw-jump-link": true, "sidebar": true, "authority-control": true, "mw-empty-elt": true,
	"pagebanner": true, "wpb-topbanner": true, "breadcrumb": true, "article-status": true,
}

func skipped(n *html.Node) bool {
	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Noscript, atom.Template, atom.Head, atom.Nav, atom.Footer, atom.Svg,
		atom.Audio, atom.Video, atom.Iframe, atom.Form, atom.Button, atom.Link, atom.Meta:
		return true
	}
	for _, c := range strings.Fields(attr(n, "class")) {
		if skipClass[c] {
			return true
		}
	}
	return strings.Contains(strings.ReplaceAll(attr(n, "style"), " ", ""), "display:none")
}

func headingLevel(n *html.Node) int {
	switch n.DataAtom {
	case atom.H1:
		return 1
	case atom.H2:
		return 2
	case atom.H3:
		return 3
	case atom.H4:
		return 4
	case atom.H5:
		return 5
	case atom.H6:
		return 6
	}
	return 0
}

func isBlock(a atom.Atom) bool {
	switch a {
	case atom.P, atom.Div, atom.Section, atom.Article, atom.Main, atom.Ul, atom.Ol, atom.Dl, atom.Dt, atom.Dd,
		atom.Blockquote, atom.Pre, atom.Figure, atom.Figcaption, atom.Details, atom.Summary, atom.Center, atom.Hr,
		atom.Caption, atom.Aside, atom.Header:
		return true
	}
	return false
}

func (x *extractor) children(n *html.Node) {
	footer := false
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		// Kiwix marks the licence note it adds to every page this way. The
		// pack keeps the licence once per source instead.
		if c.Type == html.CommentNode {
			switch strings.TrimSpace(c.Data) {
			case "htdig_noindex":
				footer = true
			case "/htdig_noindex":
				footer = false
			}
		}
		if !footer {
			x.node(c)
		}
	}
}

func (x *extractor) node(n *html.Node) {
	if n.Type == html.TextNode {
		x.buf.WriteString(n.Data)
		return
	}
	if n.Type != html.ElementNode || skipped(n) {
		return
	}
	if l := headingLevel(n); l > 0 {
		x.heading(l, inline(n))
		return
	}
	switch {
	case n.DataAtom == atom.Table:
		x.flush("")
		x.table(n)
	case n.DataAtom == atom.Li:
		x.flush("")
		x.buf.WriteString("- ")
		x.children(n)
		x.flush("")
	case n.DataAtom == atom.Br:
		x.buf.WriteString(" ")
	case isBlock(n.DataAtom):
		x.flush("")
		x.children(n)
		x.flush("")
	default:
		if s, ok := special(n); ok {
			x.buf.WriteString(s)
			return
		}
		x.children(n)
	}
}

var exponent = regexp.MustCompile(`^[+\-−–]?[0-9n]+([.,/][0-9]+)?$`)

// special handles inline elements whose meaning plain text would lose:
// 10<sup>23</sup> must not become 1023, and formulas keep their TeX source.
func special(n *html.Node) (string, bool) {
	switch n.DataAtom {
	case atom.Sup:
		s := inline(n)
		if exponent.MatchString(s) {
			return "^" + strings.NewReplacer("−", "-", "–", "-").Replace(s), true
		}
		return s, true
	case atom.Math:
		return tex(attr(n, "alttext")), true
	case atom.Img:
		if strings.Contains(attr(n, "class"), "mwe-math") {
			return tex(attr(n, "alt")), true
		}
		return "", true
	}
	class := attr(n, "class")
	if strings.Contains(class, "chemf") || strings.Contains(class, "template-chem2") {
		return strings.ReplaceAll(inline(n), " ", ""), true // N₂O is laid out with line breaks inside
	}
	if strings.Contains(class, "mwe-math-element") {
		// Holds the formula twice, as MathML and as a picture. Use the first.
		var got string
		var walk func(*html.Node)
		walk = func(m *html.Node) {
			for c := m.FirstChild; c != nil && got == ""; c = c.NextSibling {
				if c.DataAtom == atom.Math || c.DataAtom == atom.Img {
					got, _ = special(c)
				}
				walk(c)
			}
		}
		walk(n)
		return got, true
	}
	return "", false
}

func tex(s string) string {
	s = strings.TrimSpace(s)
	if t, ok := strings.CutPrefix(s, `{\displaystyle`); ok {
		s = strings.TrimSpace(strings.TrimSuffix(t, "}"))
	}
	return " " + s + " "
}

// inline returns the text of n on one line.
func inline(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(m *html.Node) {
		for c := m.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.TextNode {
				b.WriteString(c.Data)
			} else if c.Type == html.ElementNode && !skipped(c) {
				if s, ok := special(c); ok {
					b.WriteString(s)
					continue
				}
				sep := c.DataAtom == atom.Br || c.DataAtom == atom.Li || c.DataAtom == atom.Tr || isBlock(c.DataAtom)
				if sep {
					b.WriteString(" ")
				}
				walk(c)
				if sep || c.DataAtom == atom.Td || c.DataAtom == atom.Th {
					b.WriteString(" ")
				}
			}
		}
	}
	walk(n)
	return clean(b.String())
}

// clean collapses white space and drops zero-width characters.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		switch r {
		case 0x200b, 0x200e, 0x200f, 0x2060, 0xfeff, 0xad:
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

func hasWord(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0
}

func (x *extractor) flush(head string) {
	s := clean(x.buf.String())
	x.buf.Reset()
	x.add(s, head)
}

func (x *extractor) add(s, head string) {
	if hasWord(s) {
		cur := &x.sections[len(x.sections)-1]
		cur.blocks = append(cur.blocks, block{s, head})
	}
}

// Sections that hold links and citations, not facts.
var skipSection = func() map[string]bool {
	m := map[string]bool{}
	for _, s := range []string{"references", "notes", "notes and references", "references and notes", "footnotes", "citations",
		"external links", "further reading", "see also", "bibliography", "works cited",
		"参考文献", "参考资料", "参考来源", "注释", "脚注", "外部链接", "外部连结", "延伸阅读", "扩展阅读", "参见", "参看", "相关条目", "参考"} {
		m[textnorm.Key(s)] = true
	}
	return m
}()

func (x *extractor) heading(level int, name string) {
	x.flush("")
	for len(x.levels) > 0 && x.levels[len(x.levels)-1] >= level {
		x.levels, x.path = x.levels[:len(x.levels)-1], x.path[:len(x.path)-1]
	}
	if name == "" || level == 1 && textnorm.Key(name) == textnorm.Key(x.title) {
		return // the page title
	}
	x.levels, x.path = append(x.levels, level), append(x.path, name)
	skip := false
	for _, p := range x.path {
		skip = skip || skipSection[textnorm.Key(p)]
	}
	x.sections = append(x.sections, section{name: strings.Join(x.path, " › "), skip: skip})
}

// table writes one line per row: "Label: value" for two-column rows that start
// with a header cell, as in infoboxes, and "a | b | c" otherwise.
func (x *extractor) table(t *html.Node) {
	head := ""
	first := true
	var rows func(*html.Node)
	rows = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode || skipped(c) {
				continue
			}
			if c.DataAtom == atom.Caption {
				x.add(inline(c), "")
				continue
			}
			if c.DataAtom != atom.Tr {
				rows(c)
				continue
			}
			var cells []string
			headers := 0
			for d := c.FirstChild; d != nil; d = d.NextSibling {
				if d.Type != html.ElementNode || (d.DataAtom != atom.Td && d.DataAtom != atom.Th) || skipped(d) {
					continue
				}
				if d.DataAtom == atom.Th {
					headers++
				}
				cells = append(cells, inline(d))
			}
			switch {
			case len(cells) == 0:
				continue
			case len(cells) == 2 && headers == 1 && cells[0] != "" && cells[1] != "":
				x.add(cells[0]+": "+cells[1], "")
			case first && headers == len(cells) && len(cells) > 1:
				head = strings.Join(cells, " | ")
				first = false
				continue
			default:
				x.add(strings.Trim(strings.Join(cells, " | "), " |"), head)
			}
			first = false
		}
	}
	rows(t)
}

// pack joins the blocks of a section into passages.
func pack(s section) []Passage {
	var out []Passage
	var lines []string
	size := 0
	head := ""
	closeIt := func() {
		if len(lines) > 0 {
			out = append(out, Passage{s.name, strings.Join(lines, "\n")})
		}
		lines, size, head = nil, 0, ""
	}
	for _, b := range s.blocks {
		for _, piece := range split(b.text) {
			n := textnorm.EstimateTokens(piece)
			if size > 0 && size+n > limit {
				closeIt()
			}
			if b.head != "" && b.head != head {
				// A table cut into several passages repeats its header row.
				lines, size = append(lines, b.head), size+textnorm.EstimateTokens(b.head)
			}
			head = b.head
			lines, size = append(lines, piece), size+n
			if size >= target {
				closeIt()
			}
		}
	}
	// A short tail reads better with the passage before it.
	if n := len(out); n > 0 && size > 0 && size < target/4 && head == "" &&
		textnorm.EstimateTokens(out[n-1].Text)+size <= limit {
		out[n-1].Text += "\n" + strings.Join(lines, "\n")
		return out
	}
	closeIt()
	return out
}

// split cuts a paragraph that is too long at sentence ends.
func split(s string) []string {
	if textnorm.EstimateTokens(s) <= limit {
		return []string{s}
	}
	var out []string
	r := []rune(s)
	start, lastEnd, cjk := 0, 0, 0
	for i := 0; i < len(r); i++ {
		if textnorm.IsCJK(r[i]) {
			cjk++
		}
		switch r[i] {
		case '。', '！', '？', '；':
			lastEnd = i + 1
		case '.', '!', '?', ';':
			if i+1 == len(r) || r[i+1] == ' ' {
				lastEnd = i + 1
			}
		}
		n := cjk + (i+1-start-cjk)*2/7 // as textnorm.EstimateTokens
		if n < target {
			continue
		}
		cut := lastEnd
		if cut <= start {
			if n < limit {
				continue
			}
			cut = i + 1 // no sentence end in sight
		}
		out = append(out, strings.TrimSpace(string(r[start:cut])))
		start, i, cjk = cut, cut-1, 0
	}
	if rest := strings.TrimSpace(string(r[start:])); rest != "" {
		out = append(out, rest)
	}
	return out
}
