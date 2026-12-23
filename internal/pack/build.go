package pack

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/klauspost/compress/zstd"

	"github.com/toney8/wiki-aboard/internal/extract"
	"github.com/toney8/wiki-aboard/internal/textnorm"
	"github.com/toney8/wiki-aboard/internal/zim"
)

// BuildStats says what a build read and wrote.
type BuildStats struct {
	Articles, Passages, Aliases, Skipped int
}

// Build reads ZIM files and writes a pack to out. It never overwrites a file,
// and leaves nothing behind when it fails.
func Build(out string, zims []string, progress func(done, total int)) (st BuildStats, err error) {
	if _, err := os.Stat(out); err == nil {
		return st, fmt.Errorf("%s already exists", out)
	}
	tmp := out + ".partial"
	if err := os.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return st, err
	}
	defer func() {
		if err != nil {
			os.Remove(tmp)
		}
	}()
	db, err := sql.Open("sqlite", "file:"+escape(tmp)+"?_pragma=journal_mode(OFF)&_pragma=synchronous(OFF)&_pragma=cache_size(-64000)")
	if err != nil {
		return st, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(schema); err != nil {
		return st, err
	}
	b := &builder{db: db, st: &st, progress: progress}
	for i, path := range zims {
		if err = b.add(int64(i+1), path); err != nil {
			return st, err
		}
	}
	if st.Articles == 0 {
		err = errors.New("no articles found")
		return st, err
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO meta VALUES('format',?),('articles',?),('passages',?)`, []any{Format, st.Articles, st.Passages}},
		{`INSERT INTO fts(fts) VALUES('optimize')`, nil},
		{`VACUUM`, nil},
	} {
		if _, err = db.Exec(q.sql, q.args...); err != nil {
			return st, err
		}
	}
	if err = db.Close(); err != nil {
		return st, err
	}
	err = os.Rename(tmp, out)
	return st, err
}

type builder struct {
	db       *sql.DB
	st       *BuildStats
	progress func(done, total int)
	article  int64
	passage  int64
}

func (b *builder) add(source int64, path string) (err error) {
	z, err := zim.Open(path)
	if err != nil {
		return err
	}
	defer z.Close()

	type ref struct{ index, cluster, blob uint32 }
	var pages []ref
	var redirects []uint32
	ns := z.ContentNamespace()
	for i := range z.EntryCount {
		e, err := z.Entry(i)
		if err != nil {
			return err
		}
		switch {
		case e.Namespace != ns:
		case e.Redirect:
			redirects = append(redirects, i)
		case strings.HasPrefix(e.Mime, "text/html"):
			pages = append(pages, ref{i, e.Cluster(), e.Blob()})
		}
	}
	// Read in the order the content is stored, so each cluster is unpacked once.
	sort.Slice(pages, func(i, j int) bool {
		if pages[i].cluster != pages[j].cluster {
			return pages[i].cluster < pages[j].cluster
		}
		return pages[i].blob < pages[j].blob
	})

	tx, err := b.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	title := z.Metadata("Title")
	if title == "" {
		title = z.Metadata("Name")
	}
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(path), ".zim")
	}
	license := z.Metadata("License")
	if license == "" && strings.HasPrefix(z.Metadata("Creator"), "Wiki") {
		license = "CC BY-SA 4.0" // Wikipedia and its sister projects
	}
	if _, err := tx.Exec(`INSERT INTO source VALUES(?,?,?,?,?,?,?)`, source, title, z.Metadata("Language"),
		z.Metadata("Date"), z.Metadata("Creator"), license, z.Metadata("Source")); err != nil {
		return err
	}
	insArticle, err := tx.Prepare(`INSERT INTO article VALUES(?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	insPassage, err := tx.Prepare(`INSERT INTO passage VALUES(?,?,?,?,?)`)
	if err != nil {
		return err
	}
	insFTS, err := tx.Prepare(`INSERT INTO fts(rowid,title,section,body) VALUES(?,?,?,?)`)
	if err != nil {
		return err
	}
	insAlias, err := tx.Prepare(`INSERT OR IGNORE INTO alias VALUES(?,?)`)
	if err != nil {
		return err
	}
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedBetterCompression), zstd.WithEncoderConcurrency(1))
	if err != nil {
		return err
	}
	ids := make(map[uint32]int64, len(pages))
	tokens := func(s string) string { return strings.Join(textnorm.Tokens(s), " ") }

	for n, p := range pages {
		if b.progress != nil && n%200 == 0 {
			b.progress(n, len(pages))
		}
		e, err := z.Entry(p.index)
		if err != nil {
			return err
		}
		raw, err := z.Read(e)
		if err != nil {
			return err
		}
		passages, err := extract.Passages(e.Title, raw)
		if err != nil || len(passages) == 0 {
			b.st.Skipped++
			continue
		}
		b.article++
		ids[p.index] = b.article
		first := b.passage + 1
		var body strings.Builder
		titleTokens := tokens(e.Title)
		for _, q := range passages {
			b.passage++
			from := body.Len()
			body.WriteString(q.Text)
			if _, err := insPassage.Exec(b.passage, b.article, q.Section, from, body.Len()); err != nil {
				return err
			}
			if _, err := insFTS.Exec(b.passage, titleTokens, tokens(q.Section), tokens(q.Text)); err != nil {
				return err
			}
		}
		if _, err := insArticle.Exec(b.article, source, e.Title, first, b.passage, enc.EncodeAll([]byte(body.String()), nil)); err != nil {
			return err
		}
		if err := b.alias(insAlias, e.Title, b.article); err != nil {
			return err
		}
		b.st.Articles++
		b.st.Passages += len(passages)
	}
	for _, i := range redirects {
		e, err := z.Entry(i)
		if err != nil {
			return err
		}
		t, err := z.Resolve(e)
		if err != nil {
			continue // a redirect to nowhere
		}
		if id, ok := ids[t.Index]; ok {
			if err := b.alias(insAlias, e.Title, id); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// alias files an article under a title. "Java (island)" is also filed under
// "Java", so a question that leaves out the bracket can still find it.
func (b *builder) alias(st *sql.Stmt, title string, id int64) error {
	keys := []string{textnorm.Key(title)}
	if i := strings.LastIndexAny(title, "(（"); i > 0 {
		keys = append(keys, textnorm.Key(title[:i]))
	}
	for _, k := range keys {
		if k == "" || len(k) > 200 {
			continue
		}
		r, err := st.Exec(k, id)
		if err != nil {
			return err
		}
		n, _ := r.RowsAffected()
		b.st.Aliases += int(n)
	}
	return nil
}
