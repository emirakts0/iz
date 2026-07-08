package store

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/edsrzf/mmap-go"
)

func mapFile(f *os.File) (mmap.MMap, error) {
	return mmap.Map(f, mmap.RDONLY, 0)
}

func TestScanChunk(t *testing.T) {
	data := []byte("hello\nworld\nfoo")
	offsets, lineStart := scanChunk(data, 0, 0)

	if len(offsets) != 2 {
		t.Fatalf("expected 2 offsets, got %d", len(offsets))
	}
	if offsets[0] != 0 {
		t.Errorf("offset[0] = %d, want 0", offsets[0])
	}
	if offsets[1] != 6 {
		t.Errorf("offset[1] = %d, want 6", offsets[1])
	}
	if lineStart != 12 {
		t.Errorf("lineStart = %d, want 12", lineStart)
	}
}

func TestScanChunkEmpty(t *testing.T) {
	offsets, _ := scanChunk([]byte{}, 0, 0)
	if len(offsets) != 0 {
		t.Errorf("expected 0 offsets, got %d", len(offsets))
	}
}

func TestScanChunkNoNewline(t *testing.T) {
	data := []byte("hello")
	offsets, lineStart := scanChunk(data, 0, 0)
	if len(offsets) != 0 {
		t.Errorf("expected 0 offsets, got %d", len(offsets))
	}
	if lineStart != 0 {
		t.Errorf("lineStart = %d, want 0", lineStart)
	}
}

func TestScanChunkChunkBoundary(t *testing.T) {
	content := []byte("hello\nworld\nfoobar")
	chunk1 := content[:10]
	chunk2 := content[10:]

	offsets1, carry1 := scanChunk(chunk1, 0, 0)
	if len(offsets1) != 1 {
		t.Fatalf("chunk1: expected 1 offset, got %d", len(offsets1))
	}
	if offsets1[0] != 0 {
		t.Errorf("chunk1 offset = %d, want 0", offsets1[0])
	}
	if carry1 != 6 {
		t.Errorf("chunk1 carry = %d, want 6", carry1)
	}

	offsets2, carry2 := scanChunk(chunk2, 10, carry1)
	if len(offsets2) != 1 {
		t.Fatalf("chunk2: expected 1 offset, got %d", len(offsets2))
	}
	if offsets2[0] != 6 {
		t.Errorf("chunk2 offset = %d, want 6", offsets2[0])
	}
	_ = carry2
}

func TestLineIndex(t *testing.T) {
	li := newLineIndex()
	seg := li.addSegment()

	offsets := []int64{0, 6, 12}
	li.appendToSegment(seg, offsets)

	if li.totalLines() != 3 {
		t.Errorf("total = %d, want 3", li.totalLines())
	}

	for i, want := range offsets {
		_, off := li.offsetFor(uint64(i))
		if off != want {
			t.Errorf("offsetFor(%d) = %d, want %d", i, off, want)
		}
	}
}

func TestChunkStoreWithFixture(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.log")

	lines := make([]string, 1000)
	for i := range lines {
		lines[i] = "line " + string(rune('0'+i%10)) + "\n"
	}
	content := strings.Join(lines, "")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	mm, err := mapFile(f)
	if err != nil {
		t.Fatal(err)
	}
	defer mm.Unmap()

	cs := New()
	segIdx := cs.AttachExternal(mm)

	cs.IndexFirstChunk(segIdx)

	count := cs.Count()
	if count == 0 {
		t.Fatal("first chunk should have indexed some lines")
	}

	for i := uint64(0); i < count; i++ {
		raw := cs.Line(i)
		if len(raw) == 0 {
			t.Errorf("line %d is empty", i)
		}
		s := string(raw)
		if !strings.HasPrefix(s, "line ") {
			t.Errorf("line %d: unexpected content: %q", i, s)
		}
	}
}

func TestChunkStoreEmpty(t *testing.T) {
	cs := New()
	if cs.Count() != 0 {
		t.Errorf("empty store count = %d, want 0", cs.Count())
	}
}

func TestChunkStoreNoTrailingNewline(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notrail.log")

	content := "line1\nline2\nline3"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	mm, err := mapFile(f)
	if err != nil {
		t.Fatal(err)
	}
	defer mm.Unmap()

	cs := New()
	segIdx := cs.AttachExternal(mm)
	cs.IndexFirstChunk(segIdx)

	count := cs.Count()
	if count != 3 {
		t.Errorf("count = %d, want 3 (last line without newline should count)", count)
	}

	raw := cs.Line(2)
	if string(raw) != "line3" {
		t.Errorf("line 2 = %q, want 'line3'", string(raw))
	}
}

func TestChunkStoreCRLF(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "crlf.log")

	content := "hello\r\nworld\r\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	mm, err := mapFile(f)
	if err != nil {
		t.Fatal(err)
	}
	defer mm.Unmap()

	cs := New()
	segIdx := cs.AttachExternal(mm)
	cs.IndexFirstChunk(segIdx)

	if cs.Count() != 2 {
		t.Errorf("count = %d, want 2", cs.Count())
	}

	raw := cs.Line(0)
	if !bytes.HasSuffix(raw, []byte("\r")) {
		t.Errorf("line 0 should end with \\r: %q", string(raw))
	}

	raw = cs.Line(1)
	if !bytes.HasSuffix(raw, []byte("\r")) {
		t.Errorf("line 1 should end with \\r: %q", string(raw))
	}
}

func BenchmarkLine(b *testing.B) {
	content := strings.Repeat("this is a log line with some content\n", 100000)
	dir := b.TempDir()
	path := filepath.Join(dir, "bench.log")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		b.Fatal(err)
	}

	f, err := os.Open(path)
	if err != nil {
		b.Fatal(err)
	}
	defer f.Close()

	mm, err := mapFile(f)
	if err != nil {
		b.Fatal(err)
	}
	defer mm.Unmap()

	cs := New()
	segIdx := cs.AttachExternal(mm)
	cs.IndexFirstChunk(segIdx)

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		for n := uint64(0); n < cs.Count() && n < 1000; n++ {
			_ = cs.Line(n)
		}
	}
}

func TestAppend(t *testing.T) {
	cs := New()
	cs.Append([]byte("hello\nworld\n"))

	if cs.Count() != 2 {
		t.Fatalf("count = %d, want 2", cs.Count())
	}

	if string(cs.Line(0)) != "hello" {
		t.Errorf("line 0 = %q, want 'hello'", cs.Line(0))
	}
	if string(cs.Line(1)) != "world" {
		t.Errorf("line 1 = %q, want 'world'", cs.Line(1))
	}
}

func TestAppendMultiple(t *testing.T) {
	cs := New()
	cs.Append([]byte("line1\n"))
	cs.Append([]byte("line2\n"))
	cs.Append([]byte("line3\n"))

	if cs.Count() != 3 {
		t.Fatalf("count = %d, want 3", cs.Count())
	}

	for i := uint64(0); i < 3; i++ {
		want := "line" + string(rune('1'+byte(i)))
		if string(cs.Line(i)) != want {
			t.Errorf("line %d = %q, want %q", i, cs.Line(i), want)
		}
	}
}

func TestAppendCarryBuffer(t *testing.T) {
	cs := New()

	cs.Append([]byte("hello\nwo"))
	if cs.Count() != 1 {
		t.Fatalf("after first append: count = %d, want 1", cs.Count())
	}
	if string(cs.Line(0)) != "hello" {
		t.Errorf("line 0 = %q, want 'hello'", cs.Line(0))
	}

	cs.Append([]byte("rld\nfoo\n"))
	if cs.Count() != 3 {
		t.Fatalf("after second append: count = %d, want 3, got %d", cs.Count(), 3)
	}
	if string(cs.Line(1)) != "world" {
		t.Errorf("line 1 = %q, want 'world'", cs.Line(1))
	}
	if string(cs.Line(2)) != "foo" {
		t.Errorf("line 2 = %q, want 'foo'", cs.Line(2))
	}
}

func TestAppendEmptyChunks(t *testing.T) {
	cs := New()
	cs.Append([]byte("a\n"))    // 1 line
	cs.Append([]byte(""))       // empty
	cs.Append([]byte("b\n"))    // 1 line
	cs.Append([]byte(""))       // empty

	if cs.Count() != 2 {
		t.Fatalf("count = %d, want 2", cs.Count())
	}
	if string(cs.Line(0)) != "a" {
		t.Errorf("line 0 = %q, want 'a'", cs.Line(0))
	}
	if string(cs.Line(1)) != "b" {
		t.Errorf("line 1 = %q, want 'b'", cs.Line(1))
	}
}

func TestAppendLargeData(t *testing.T) {
	cs := New()

	var buf bytes.Buffer
	n := 100000
	for i := range n {
		buf.WriteString("log line number " + string(rune('0'+byte(i%10))) + "\n")
	}
	cs.Append(buf.Bytes())

	if cs.Count() != uint64(n) {
		t.Fatalf("count = %d, want %d", cs.Count(), n)
	}

	if !bytes.HasPrefix(cs.Line(0), []byte("log line")) {
		t.Errorf("unexpected content at line 0: %q", cs.Line(0))
	}
	if !bytes.HasPrefix(cs.Line(uint64(n-1)), []byte("log line")) {
		t.Errorf("unexpected content at last line: %q", cs.Line(uint64(n-1)))
	}
}

func TestAppendNoNewline(t *testing.T) {
	cs := New()

	cs.Append([]byte("incomplete"))
	if cs.Count() != 0 {
		t.Fatalf("count after carry = %d, want 0", cs.Count())
	}

	cs.Append([]byte("line\nsecond\n"))
	if cs.Count() != 2 {
		t.Fatalf("count after complete = %d, want 2", cs.Count())
	}

	if string(cs.Line(0)) != "incompleteline" {
		t.Errorf("line 0 = %q, want 'incompleteline'", cs.Line(0))
	}
	if string(cs.Line(1)) != "second" {
		t.Errorf("line 1 = %q, want 'second'", cs.Line(1))
	}
}

func TestAppendGenIncrement(t *testing.T) {
	cs := New()

	g0 := cs.Gen()
	cs.Append([]byte("line1\n"))
	if cs.Gen() <= g0 {
		t.Error("gen should have incremented after append")
	}

	g1 := cs.Gen()
	cs.Append([]byte("")) // empty, no increment
	if cs.Gen() != g1 {
		t.Error("gen should not change for empty append")
	}
}

func TestSpillThreshold(t *testing.T) {
	cs := New(WithSpillThreshold(16)) // tiny threshold to trigger spill

	var buf bytes.Buffer
	for i := range 1000 {
		buf.WriteString("line " + string(rune('0'+byte(i%10))) + "\n")
	}
	cs.Append(buf.Bytes())

	if cs.Count() != 1000 {
		t.Fatalf("count = %d, want 1000", cs.Count())
	}

	for i := uint64(0); i < cs.Count(); i += 100 {
		raw := cs.Line(i)
		if len(raw) == 0 {
			t.Errorf("line %d empty after spill", i)
		}
	}

	if err := cs.Close(); err != nil {
		t.Errorf("Close failed: %v", err)
	}
}

func TestAppendAndExternalMix(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mix.log")

	content := "external1\nexternal2\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	mm, err := mapFile(f)
	if err != nil {
		t.Fatal(err)
	}
	defer mm.Unmap()

	cs := New()
	cs.AttachExternal(mm)
	cs.IndexFirstChunk(0)

	cs.Append([]byte("appended1\nappended2\n"))

	if cs.Count() != 4 {
		t.Fatalf("count = %d, want 4", cs.Count())
	}

	if string(cs.Line(0)) != "external1" {
		t.Errorf("line 0 = %q, want 'external1'", cs.Line(0))
	}
	if string(cs.Line(1)) != "external2" {
		t.Errorf("line 1 = %q, want 'external2'", cs.Line(1))
	}
	if string(cs.Line(2)) != "appended1" {
		t.Errorf("line 2 = %q, want 'appended1'", cs.Line(2))
	}
	if string(cs.Line(3)) != "appended2" {
		t.Errorf("line 3 = %q, want 'appended2'", cs.Line(3))
	}
}

func BenchmarkAppend(b *testing.B) {
	line := []byte("this is a log line with some content\n")
	cs := New()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		cs.Append(line)
	}
}
