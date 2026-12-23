// Package pack stores articles in one SQLite file and finds the passages that
// best match a question.
package pack

import (
	"database/sql"
	"fmt"
	"os"
	"strings"

	"github.com/klauspost/compress/zstd"
	_ "modernc.org/sqlite" // SQLite in pure Go: no C compiler, runs on Android
)

// Format is the version of the file layout.
const Format = 1

const schema = `
CREATE TABLE meta(key TEXT PRIMARY KEY, value TEXT) WITHOUT ROWID;
CREATE TABLE source(id INTEGER PRIMARY KEY, title TEXT, language TEXT, date TEXT, creator TEXT, license TEXT, url TEXT);
-- first/last: the article's passages. body: their text, compressed together.
CREATE TABLE article(id INTEGER PRIMARY KEY, source INTEGER, title TEXT, first INTEGER, last INTEGER, body BLOB);
-- from_/to_: where the passage stands in the uncompressed body.
CREATE TABLE passage(id INTEGER PRIMARY KEY, article INTEGER, section TEXT, from_ INTEGER, to_ INTEGER);
-- Titles and redirects, folded by textnorm.Key.
CREATE TABLE alias(key TEXT, article INTEGER, PRIMARY KEY(key, article)) WITHOUT ROWID;
-- The text is already cut into tokens. content='' keeps only the index.
CREATE VIRTUAL TABLE fts USING fts5(title, section, body, content='', tokenize='porter unicode61 remove_diacritics 0');
`

// Source is one ZIM file that went into the pack.
type Source struct {
	ID                                           int64
	Title, Language, Date, Creator, License, URL string
}

// Name is how answers cite the source: "Wikivoyage 2026-12".
func (s Source) Name() string {
	d := s.Date
	if len(d) >= 7 {
		d = d[:7]
	}
	return strings.TrimSpace(s.Title + " " + d)
}

// Pack is an open pack file.
type Pack struct {
	db       *sql.DB
	dec      *zstd.Decoder
	Sources  []Source
	Articles int
	Passages int
	byID     map[int64]Source
}

// Open opens a pack read-only.
func Open(path string) (*Pack, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+escape(path)+"?mode=ro&immutable=1&_pragma=query_only(1)&_pragma=cache_size(-16000)")
	if err != nil {
		return nil, err
	}
	p := &Pack{db: db, byID: map[int64]Source{}}
	if err := p.load(); err != nil {
		db.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	p.dec, err = zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(256<<20))
	return p, err
}

func escape(path string) string {
	return strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(path)
}

func (p *Pack) load() error {
	var format int
	if err := p.db.QueryRow(`SELECT value FROM meta WHERE key='format'`).Scan(&format); err != nil {
		return fmt.Errorf("not a wiki-aboard pack: %w", err)
	}
	if format != Format {
		return fmt.Errorf("pack format %d, this program reads format %d: build the pack again", format, Format)
	}
	if err := p.db.QueryRow(`SELECT (SELECT value FROM meta WHERE key='articles'), (SELECT value FROM meta WHERE key='passages')`).
		Scan(&p.Articles, &p.Passages); err != nil {
		return err
	}
	rows, err := p.db.Query(`SELECT id, title, language, date, creator, license, url FROM source ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var s Source
		if err := rows.Scan(&s.ID, &s.Title, &s.Language, &s.Date, &s.Creator, &s.License, &s.URL); err != nil {
			return err
		}
		p.Sources = append(p.Sources, s)
		p.byID[s.ID] = s
	}
	return rows.Err()
}

// Close closes the pack.
func (p *Pack) Close() error {
	p.dec.Close()
	return p.db.Close()
}
