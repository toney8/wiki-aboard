package pack

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/toney8/wiki-aboard/internal/textnorm"
)

// Ranking constants. They were set on the questions in eval/retrieval; see
// docs/DESIGN.md before you change them.
const (
	candidates    = 60  // passages taken from the full-text index
	perArticle    = 2   // passages one article may add to a result
	titleBonus    = 6.0 // the question names the article's title
	leadBonus     = 2.0 // ... and this is its first passage
	minScoreShare = 0.45
	maxTitleWords = 6
	maxTitleRunes = 12 // for titles without spaces
)

// Hit is one passage found.
type Hit struct {
	ID       int64
	Article  int64
	Title    string
	Section  string
	Text     string
	Source   Source
	Score    float64
	FirstOne bool // the first passage of its article
}

// Search returns the best passages for a question, best first, that together
// stay within budget estimated model tokens.
func (p *Pack) Search(ctx context.Context, question string, budget int) ([]Hit, error) {
	tokens := textnorm.QueryTokens(question)
	if len(tokens) == 0 {
		return nil, nil
	}
	if len(tokens) > 32 {
		tokens = tokens[:32]
	}
	quoted := make([]string, len(tokens))
	for i, t := range tokens {
		quoted[i] = `"` + strings.ReplaceAll(t, `"`, "") + `"`
	}
	match := strings.Join(quoted, " OR ")

	hits := map[int64]*Hit{}
	collect := func(where string, args ...any) error {
		rows, err := p.db.QueryContext(ctx, `SELECT rowid, bm25(fts, 4.0, 2.0, 1.0) s FROM fts WHERE fts MATCH ? `+where, append([]any{match}, args...)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var s float64
			if err := rows.Scan(&id, &s); err != nil {
				return err
			}
			if hits[id] == nil {
				hits[id] = &Hit{ID: id, Score: -s}
			}
		}
		return rows.Err()
	}
	if err := collect(`ORDER BY s LIMIT ?`, candidates); err != nil {
		return nil, err
	}
	named, err := p.titlesIn(ctx, question)
	if err != nil {
		return nil, err
	}
	// Passages of an article the question names compete even when the
	// full-text index ranks them low.
	spans := map[int64][2]int64{}
	for id := range named {
		var from, to int64
		if err := p.db.QueryRowContext(ctx, `SELECT first, last FROM article WHERE id=?`, id).Scan(&from, &to); err != nil {
			return nil, err
		}
		spans[id] = [2]int64{from, to}
		if err := collect(`AND rowid BETWEEN ? AND ? ORDER BY s LIMIT 8`, from, to); err != nil {
			return nil, err
		}
		if hits[from] == nil {
			hits[from] = &Hit{ID: from}
		}
	}
	list := make([]*Hit, 0, len(hits))
	for _, h := range hits {
		if err := p.db.QueryRowContext(ctx, `SELECT article, section FROM passage WHERE id=?`, h.ID).Scan(&h.Article, &h.Section); err != nil {
			return nil, err
		}
		if share, ok := named[h.Article]; ok {
			h.Score += titleBonus * share
			if spans[h.Article][0] == h.ID {
				h.Score += leadBonus * share
			}
		}
		list = append(list, h)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Score != list[j].Score {
			return list[i].Score > list[j].Score
		}
		return list[i].ID < list[j].ID
	})

	var out []Hit
	used := 0
	count := map[int64]int{}
	for _, h := range list {
		if len(out) > 0 && h.Score < minScoreShare*list[0].Score {
			break
		}
		if count[h.Article] == perArticle {
			continue
		}
		if err := p.fill(ctx, h); err != nil {
			return nil, err
		}
		n := textnorm.EstimateTokens(h.Title+h.Section+h.Text) + 8
		if used+n > budget {
			if len(out) > 0 {
				continue // a shorter passage may still fit
			}
			h.Text = cut(h.Text, budget)
		}
		used += n
		count[h.Article]++
		out = append(out, *h)
	}
	return out, nil
}

func cut(s string, budget int) string {
	n := 0
	for i, r := range s {
		if textnorm.IsCJK(r) {
			n += 7
		} else {
			n += 2
		}
		if n > budget*7 {
			return s[:i] + "…"
		}
	}
	return s
}

// titlesIn finds articles whose title, or a redirect to it, appears in the
// question. The value is the share of the question that the title covers.
func (p *Pack) titlesIn(ctx context.Context, question string) (map[int64]float64, error) {
	key := textnorm.Key(question)
	total := float64(len(textnorm.QueryTokens(question)))
	spans := map[string]bool{}
	words := strings.Fields(key)
	for i := range words {
		for j := i + 1; j <= len(words) && j-i <= maxTitleWords; j++ {
			spans[strings.Join(words[i:j], " ")] = true
		}
	}
	runes := []rune(key)
	for i := range runes {
		for j := i + 2; j <= len(runes) && j-i <= maxTitleRunes && textnorm.IsCJK(runes[i]) && runes[j-1] != ' '; j++ {
			spans[string(runes[i:j])] = true
		}
	}
	type match struct {
		id    int64
		key   string
		share float64
	}
	var all []match
	for s := range spans {
		if textnorm.OnlyStopWords(s) {
			continue
		}
		covered := float64(len(textnorm.QueryTokens(s)))
		rows, err := p.db.QueryContext(ctx, `SELECT article FROM alias WHERE key=? LIMIT 4`, s)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			all = append(all, match{id, s, min(1, covered/max(1, total))})
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		rows.Close()
	}
	out := map[int64]float64{}
	for _, m := range all {
		inside := false // "New York" loses to "New York City"
		for _, o := range all {
			inside = inside || len(o.key) > len(m.key) && strings.Contains(o.key, m.key)
		}
		if !inside {
			out[m.id] = max(out[m.id], m.share)
		}
	}
	return out, nil
}

func (p *Pack) fill(ctx context.Context, h *Hit) error {
	var body []byte
	var source, from, to int64
	err := p.db.QueryRowContext(ctx, `SELECT a.title, a.source, a.body, p.from_, p.to_, a.first=p.id
		FROM passage p JOIN article a ON a.id=p.article WHERE p.id=?`, h.ID).Scan(&h.Title, &source, &body, &from, &to, &h.FirstOne)
	if err != nil {
		return err
	}
	text, err := p.dec.DecodeAll(body, nil)
	if err != nil {
		return err
	}
	if from < 0 || to < from || to > int64(len(text)) {
		return errors.New("damaged pack")
	}
	h.Text, h.Source = string(text[from:to]), p.byID[source]
	return nil
}
