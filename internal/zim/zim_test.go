package zim

import (
	"bytes"
	"encoding/binary"
	"os"
	"strings"
	"testing"
)

const fixture = "../../testdata/fixture.zim"

func open(t *testing.T) *File {
	t.Helper()
	z, err := Open(fixture)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { z.Close() })
	return z
}

func TestReadsArticleRedirectAndMetadata(t *testing.T) {
	z := open(t)
	if got := z.Metadata("Title"); got != "Test guide" {
		t.Errorf("title = %q", got)
	}
	if got := z.Metadata("Nothing"); got != "" {
		t.Errorf("missing metadata = %q", got)
	}
	e, ok := z.Find('C', "Capital_of_Iceland")
	if !ok || !e.Redirect || e.Title != "Capital of Iceland" {
		t.Fatalf("redirect = %+v, %v", e, ok)
	}
	e, err := z.Resolve(e)
	if err != nil || e.Path != "Reykjavik" || e.Mime != "text/html" {
		t.Fatalf("target = %+v, %v", e, err)
	}
	b, err := z.Read(e)
	if err != nil || !bytes.Contains(b, []byte("largest port")) {
		t.Fatalf("content: %v", err)
	}
	if _, ok := z.Find('C', "Atlantis"); ok {
		t.Error("found an article that is not there")
	}
}

// Damaged files must give errors, never a crash or a huge allocation.
func TestDamagedFiles(t *testing.T) {
	good, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	walk := func(b []byte) {
		z, err := newFile(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return
		}
		for i := range min(z.EntryCount, 100) {
			if e, err := z.Entry(i); err == nil && !e.Redirect {
				z.Read(e)
			}
		}
	}
	for n := 0; n < len(good); n += 997 {
		walk(good[:n])
	}
	for i := 0; i < len(good); i += 61 {
		b := bytes.Clone(good)
		b[i] ^= 0xff
		walk(b)
	}
	for off := 24; off < 80; off += 8 {
		b := bytes.Clone(good)
		binary.LittleEndian.PutUint64(b[off:], ^uint64(0))
		walk(b)
	}
	if _, err := newFile(strings.NewReader(strings.Repeat("x", 200)), 200); err == nil {
		t.Error("accepted a file that is not ZIM")
	}
}
