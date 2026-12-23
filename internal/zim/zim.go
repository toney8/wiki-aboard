// Package zim reads articles from ZIM files, the format Kiwix publishes
// offline Wikipedia in. It is a small, read-only, pure Go reader: enough to
// walk every HTML entry once and build a search pack from it.
//
// Format reference: https://wiki.openzim.org/wiki/ZIM_file_format
package zim

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/klauspost/compress/zstd"
)

const (
	magic        = 72173914
	mimeRedirect = 0xffff
	noEntry      = 0xffffffff
	// Limits that keep a damaged file from asking for absurd amounts of memory.
	maxClusterSize = 1 << 30
	maxStringLen   = 1 << 16
)

// ErrXZ is returned for the LZMA clusters that ZIM files made before 2021 use.
var ErrXZ = errors.New("this ZIM file uses the old XZ compression; download a newer edition from Kiwix")

// Entry is one directory entry.
type Entry struct {
	Index     uint32
	Namespace byte
	Path      string
	Title     string
	Mime      string // empty for redirects
	Redirect  bool
	Target    uint32 // entry index, for redirects
	cluster   uint32
	blob      uint32
}

// File is an open ZIM file.
type File struct {
	r           io.ReaderAt
	c           io.Closer
	size        int64
	EntryCount  uint32
	clusters    uint32
	minor       uint16
	major       uint16
	pathPtrPos  uint64
	clusterPos  uint64
	mimes       []string
	dec         *zstd.Decoder
	lastCluster int64
	lastData    []byte
	lastExt     bool
}

// Open opens a ZIM file and reads its header.
func Open(path string) (*File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	z, err := newFile(f, st.Size())
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	z.c = f
	return z, nil
}

func newFile(r io.ReaderAt, size int64) (*File, error) {
	h := make([]byte, 80)
	if _, err := r.ReadAt(h, 0); err != nil {
		return nil, errors.New("not a ZIM file (too short)")
	}
	le := binary.LittleEndian
	if le.Uint32(h) != magic {
		return nil, errors.New("not a ZIM file")
	}
	z := &File{
		r: r, size: size,
		major: le.Uint16(h[4:]), minor: le.Uint16(h[6:]),
		EntryCount: le.Uint32(h[24:]), clusters: le.Uint32(h[28:]),
		pathPtrPos: le.Uint64(h[32:]), clusterPos: le.Uint64(h[48:]),
		lastCluster: -1,
	}
	if z.major != 5 && z.major != 6 {
		return nil, fmt.Errorf("unsupported ZIM version %d", z.major)
	}
	if !z.inside(z.pathPtrPos, uint64(z.EntryCount)*8) || !z.inside(z.clusterPos, uint64(z.clusters)*8) {
		return nil, errors.New("damaged ZIM header, or one part of a split ZIM file")
	}
	var err error
	if z.mimes, err = z.readMimes(le.Uint64(h[56:])); err != nil {
		return nil, err
	}
	z.dec, err = zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(maxClusterSize))
	return z, err
}

// inside reports whether n bytes at off lie within the file, without overflow.
func (z *File) inside(off, n uint64) bool {
	s := uint64(z.size)
	return off <= s && n <= s-off
}

// Close releases the file.
func (z *File) Close() error {
	z.dec.Close()
	if z.c != nil {
		return z.c.Close()
	}
	return nil
}

func (z *File) section(off uint64) (*bufio.Reader, error) {
	if off >= uint64(z.size) {
		return nil, errors.New("damaged ZIM file: offset past the end")
	}
	return bufio.NewReaderSize(io.NewSectionReader(z.r, int64(off), z.size-int64(off)), 512), nil
}

func readCString(r *bufio.Reader) (string, error) {
	var b strings.Builder
	for b.Len() < maxStringLen {
		c, err := r.ReadByte()
		if err != nil {
			return "", err
		}
		if c == 0 {
			return b.String(), nil
		}
		b.WriteByte(c)
	}
	return "", errors.New("damaged ZIM file: string too long")
}

func (z *File) readMimes(off uint64) ([]string, error) {
	r, err := z.section(off)
	if err != nil {
		return nil, err
	}
	var out []string
	for len(out) < mimeRedirect {
		s, err := readCString(r)
		if err != nil {
			return nil, err
		}
		if s == "" {
			return out, nil
		}
		out = append(out, s)
	}
	return nil, errors.New("damaged ZIM file: MIME list")
}

func (z *File) uint64At(off uint64) (uint64, error) {
	if !z.inside(off, 8) {
		return 0, errors.New("damaged ZIM file: pointer past the end")
	}
	var b [8]byte
	if _, err := z.r.ReadAt(b[:], int64(off)); err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint64(b[:]), nil
}

// Entry reads directory entry i (entries are sorted by namespace and path).
func (z *File) Entry(i uint32) (Entry, error) {
	if i >= z.EntryCount {
		return Entry{}, fmt.Errorf("entry %d out of range", i)
	}
	off, err := z.uint64At(z.pathPtrPos + uint64(i)*8)
	if err != nil {
		return Entry{}, err
	}
	r, err := z.section(off)
	if err != nil {
		return Entry{}, err
	}
	var h [12]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return Entry{}, err
	}
	le := binary.LittleEndian
	e := Entry{Index: i, Namespace: h[3]}
	mime := le.Uint16(h[0:])
	if mime == mimeRedirect {
		e.Redirect, e.Target = true, le.Uint32(h[8:])
	} else {
		e.cluster = le.Uint32(h[8:])
		var b [4]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return Entry{}, err
		}
		e.blob = le.Uint32(b[:])
		if int(mime) < len(z.mimes) {
			e.Mime = z.mimes[mime]
		}
	}
	if e.Path, err = readCString(r); err != nil {
		return Entry{}, err
	}
	if e.Title, err = readCString(r); err != nil {
		return Entry{}, err
	}
	if e.Title == "" {
		e.Title = e.Path
	}
	return e, nil
}

// ContentNamespace is where articles live: "C" in files made since 2021, "A" before.
func (z *File) ContentNamespace() byte {
	if z.major == 6 && z.minor >= 1 {
		return 'C'
	}
	return 'A'
}

// Find looks an entry up by namespace and path with a binary search.
func (z *File) Find(ns byte, path string) (Entry, bool) {
	var found Entry
	var ok bool
	n := sort.Search(int(z.EntryCount), func(i int) bool {
		e, err := z.Entry(uint32(i))
		if err != nil {
			return true
		}
		if e.Namespace != ns {
			return e.Namespace > ns
		}
		return e.Path >= path
	})
	if n < int(z.EntryCount) {
		if e, err := z.Entry(uint32(n)); err == nil && e.Namespace == ns && e.Path == path {
			found, ok = e, true
		}
	}
	return found, ok
}

// Metadata returns a metadata value such as "Title", "Date" or "Language".
func (z *File) Metadata(name string) string {
	e, ok := z.Find('M', name)
	if !ok || e.Redirect {
		return ""
	}
	b, err := z.Read(e)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Resolve follows redirects to the entry that holds content.
func (z *File) Resolve(e Entry) (Entry, error) {
	for range 8 {
		if !e.Redirect {
			return e, nil
		}
		var err error
		if e, err = z.Entry(e.Target); err != nil {
			return e, err
		}
	}
	return e, errors.New("redirect loop")
}

// Cluster and Blob say where the content sits. Reading entries in this order
// decompresses every cluster once.
func (e Entry) Cluster() uint32 { return e.cluster }

// Blob is the entry's position inside its cluster.
func (e Entry) Blob() uint32 { return e.blob }

// Read returns the content of a non-redirect entry. It is not safe for
// concurrent use, because it keeps the last cluster in memory.
func (z *File) Read(e Entry) ([]byte, error) {
	if e.Redirect {
		return nil, errors.New("entry is a redirect")
	}
	if int64(e.cluster) != z.lastCluster {
		data, ext, err := z.readCluster(e.cluster)
		if err != nil {
			return nil, err
		}
		z.lastCluster, z.lastData, z.lastExt = int64(e.cluster), data, ext
	}
	d, w := z.lastData, uint64(4)
	if z.lastExt {
		w = 8
	}
	offset := func(i uint64) (uint64, bool) {
		p := i * w
		if p+w > uint64(len(d)) {
			return 0, false
		}
		if w == 8 {
			return binary.LittleEndian.Uint64(d[p:]), true
		}
		return uint64(binary.LittleEndian.Uint32(d[p:])), true
	}
	from, ok1 := offset(uint64(e.blob))
	to, ok2 := offset(uint64(e.blob) + 1)
	first, ok3 := offset(0)
	if !ok1 || !ok2 || !ok3 || (uint64(e.blob)+2)*w > first || from > to || to > uint64(len(d)) {
		return nil, fmt.Errorf("damaged ZIM file: blob %d of cluster %d", e.blob, e.cluster)
	}
	return d[from:to], nil
}

func (z *File) readCluster(n uint32) (data []byte, extended bool, err error) {
	if n >= z.clusters {
		return nil, false, fmt.Errorf("cluster %d out of range", n)
	}
	start, err := z.uint64At(z.clusterPos + uint64(n)*8)
	if err != nil {
		return nil, false, err
	}
	// Clusters are usually stored in order, and the checksum follows the last
	// one. Where the next pointer isn't usable, read to the end of the file.
	end := uint64(z.size) - 16
	if n+1 < z.clusters {
		if next, err := z.uint64At(z.clusterPos + uint64(n+1)*8); err == nil && next > start && next <= uint64(z.size) {
			end = next
		}
	}
	if start+1 >= end || end-start > maxClusterSize {
		return nil, false, fmt.Errorf("damaged ZIM file: cluster %d", n)
	}
	raw := make([]byte, end-start)
	if _, err := z.r.ReadAt(raw, int64(start)); err != nil {
		return nil, false, err
	}
	extended = raw[0]&0x10 != 0
	switch raw[0] & 0x0f {
	case 0, 1:
		return raw[1:], extended, nil
	case 4:
		return nil, false, ErrXZ
	case 5:
		// The last cluster can be followed by other data, so decode the first
		// frame only.
		var h zstd.Header
		if err := h.Decode(raw[1:]); err != nil {
			return nil, false, fmt.Errorf("cluster %d: %w", n, err)
		}
		data, err := z.dec.DecodeAll(raw[1:], nil)
		if err != nil && len(data) == 0 {
			return nil, false, fmt.Errorf("cluster %d: %w", n, err)
		}
		return data, extended, nil
	}
	return nil, false, fmt.Errorf("cluster %d: unknown compression %d", n, raw[0]&0x0f)
}
