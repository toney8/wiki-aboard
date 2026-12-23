package pack

import (
	"context"
	"strings"

	"github.com/toney8/wiki-aboard/internal/textnorm"
)

// Head is the simple way that eval compares Search with: take the article that
// ranks first in full-text search and return it from the top until the budget
// is used up. Nothing but eval uses it.
func (p *Pack) Head(ctx context.Context, question string, budget int) ([]Hit, error) {
	var q []string
	for _, t := range textnorm.QueryTokens(question) {
		q = append(q, `"`+t+`"`)
	}
	if len(q) == 0 {
		return nil, nil
	}
	rows, err := p.db.QueryContext(ctx, `SELECT id FROM passage WHERE article =
		(SELECT p.article FROM fts JOIN passage p ON p.id=fts.rowid WHERE fts MATCH ? ORDER BY bm25(fts, 4.0, 2.0, 1.0) LIMIT 1) ORDER BY id`,
		strings.Join(q, " OR "))
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	var out []Hit
	for _, id := range ids {
		h := Hit{ID: id}
		if err := p.fill(ctx, &h); err != nil {
			return nil, err
		}
		n := textnorm.EstimateTokens(h.Text) + 8
		if n > budget {
			h.Text = cut(h.Text, budget)
			return append(out, h), nil
		}
		budget -= n
		out = append(out, h)
	}
	return out, rows.Err()
}
