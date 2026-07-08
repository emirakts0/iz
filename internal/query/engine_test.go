package query

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/edsrzf/mmap-go"

	"iz/internal/store"
)

func makeStore(t *testing.T, content string) *store.ChunkStore {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "test.log")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })

	mm, err := mmap.Map(f, mmap.RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { mm.Unmap() })

	cs := store.New()
	cs.IndexFirstChunk(cs.AttachExternal(mm))
	return cs
}

func makeStoreLarge(tb testing.TB, numLines int) *store.ChunkStore {
	tb.Helper()
	dir := tb.TempDir()
	path := filepath.Join(dir, "large.log")
	f, err := os.Create(path)
	if err != nil {
		tb.Fatal(err)
	}

	const lineLen = 80

	for i := 0; i < numLines; i++ {
		line := make([]byte, lineLen)
		for j := range line {
			line[j] = byte('a' + (i+j)%26)
		}
		line[lineLen-1] = '\n'
		f.Write(line)
	}
	f.Close()

	ff, err := os.Open(path)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { ff.Close() })

	mm, err := mmap.Map(ff, mmap.RDONLY, 0)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { mm.Unmap() })

	cs := store.New()
	segIdx := cs.AttachExternal(mm)
	cs.IndexFirstChunk(segIdx)

	ctx := context.Background()
	if err := cs.ResumeIndex(ctx, segIdx, nil); err != nil {
		tb.Fatal(err)
	}
	return cs
}

func TestEvaluateEmptyStore(t *testing.T) {
	cs := store.New()
	expr := &TextContains{Token: "hello", TokenLC: []byte("hello")}

	var calls []struct{ ids []uint32; done bool }
	Evaluate(context.Background(), cs, expr, cs.Count(), func(ids []uint32, _ uint64, done bool) {
		calls = append(calls, struct {
			ids  []uint32
			done bool
		}{ids, done})
	})

	if len(calls) != 1 || !calls[0].done {
		t.Fatalf("expected 1 done call, got %d calls", len(calls))
	}
	if len(calls[0].ids) != 0 {
		t.Errorf("expected empty ids")
	}
}

func TestEvaluateNilExpr(t *testing.T) {
	cs := store.New()
	var calls []struct {
		ids  []uint32
		done bool
	}
	Evaluate(context.Background(), cs, nil, cs.Count(), func(ids []uint32, _ uint64, done bool) {
		calls = append(calls, struct {
			ids  []uint32
			done bool
		}{ids, done})
	})
	if len(calls) != 1 || !calls[0].done {
		t.Fatalf("expected 1 done call for nil expr")
	}
}

func TestEvaluateSimple(t *testing.T) {
	lines := []string{
		"error: something failed\n",
		"info: all good\n",
		"warning: error detected\n",
		"error: timeout\n",
		"debug: trace\n",
	}
	cs := makeStore(t, strings.Join(lines, ""))

	expr, err := Parse("error")
	if err != nil {
		t.Fatal(err)
	}

	var allIDs []uint32
	completed := false
	Evaluate(context.Background(), cs, expr, cs.Count(), func(ids []uint32, _ uint64, isDone bool) {
		allIDs = append(allIDs, ids...)
		completed = isDone
	})

	if !completed {
		t.Fatal("evaluation did not complete")
	}
	expected := []uint32{0, 2, 3}
	if len(allIDs) != len(expected) {
		t.Fatalf("expected %d matches, got %d: %v", len(expected), len(allIDs), allIDs)
	}
	for i, id := range expected {
		if allIDs[i] != id {
			t.Errorf("match[%d] = %d, want %d", i, allIDs[i], id)
		}
	}
}

func TestEvaluateAnd(t *testing.T) {
	lines := []string{
		"error timeout connection\n",
		"error: something\n",
		"timeout: something\n",
		"error timeout again\n",
	}
	cs := makeStore(t, strings.Join(lines, ""))

	expr, err := Parse("error timeout")
	if err != nil {
		t.Fatal(err)
	}

	var allIDs []uint32
	Evaluate(context.Background(), cs, expr, cs.Count(), func(ids []uint32, _ uint64, done bool) {
		allIDs = append(allIDs, ids...)
	})

	expected := []uint32{0, 3}
	if !slices.Equal(allIDs, expected) {
		t.Errorf("expected %v, got %v", expected, allIDs)
	}
}

func TestEvaluateNot(t *testing.T) {
	lines := []string{
		"error: fail\n",
		"info: ok\n",
		"error: again\n",
	}
	cs := makeStore(t, strings.Join(lines, ""))

	expr, err := Parse("-error")
	if err != nil {
		t.Fatal(err)
	}

	var allIDs []uint32
	Evaluate(context.Background(), cs, expr, cs.Count(), func(ids []uint32, _ uint64, done bool) {
		allIDs = append(allIDs, ids...)
	})

	expected := []uint32{1}
	if !slices.Equal(allIDs, expected) {
		t.Errorf("expected %v, got %v", expected, allIDs)
	}
}

func TestEvaluateOr(t *testing.T) {
	lines := []string{
		"error: fail\n",
		"warn: something\n",
		"info: ok\n",
		"debug: trace error\n",
	}
	cs := makeStore(t, strings.Join(lines, ""))

	expr, err := Parse("error OR warn")
	if err != nil {
		t.Fatal(err)
	}

	var allIDs []uint32
	Evaluate(context.Background(), cs, expr, cs.Count(), func(ids []uint32, _ uint64, done bool) {
		allIDs = append(allIDs, ids...)
	})

	expected := []uint32{0, 1, 3}
	if !slices.Equal(allIDs, expected) {
		t.Errorf("expected %v, got %v", expected, allIDs)
	}
}

func TestEvaluatePropertyParallelVsSerial(t *testing.T) {
	cs := makeStoreLarge(t, 5000)

	expr, err := Parse("zzz")
	if err != nil {
		t.Fatal(err)
	}

	var parallelIDs []uint32
	Evaluate(context.Background(), cs, expr, cs.Count(), func(ids []uint32, _ uint64, done bool) {
		parallelIDs = append(parallelIDs, ids...)
	})

	serialIDs := evaluateSerial(t, cs, expr)

	if !slices.Equal(parallelIDs, serialIDs) {
		t.Fatalf("parallel and serial results differ: parallel has %d matches, serial has %d",
			len(parallelIDs), len(serialIDs))
	}
}

func TestEvaluateCancel(t *testing.T) {
	cs := makeStoreLarge(t, 50000)

	expr, err := Parse("zzz")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var count atomic.Int32
	Evaluate(ctx, cs, expr, cs.Count(), func(ids []uint32, _ uint64, done bool) {
		count.Add(int32(len(ids)))
	})

	if count.Load() > 0 {
		t.Errorf("expected 0 results after cancel, got %d", count.Load())
	}
}

func TestEvaluateProgressiveEmit(t *testing.T) {
	cs := makeStoreLarge(t, 500000)

	expr, err := Parse("zzz")
	if err != nil {
		t.Fatal(err)
	}

	var emitCount atomic.Int32
	var completed atomic.Bool
	var allIDs []uint32
	var mu sync.Mutex

	Evaluate(context.Background(), cs, expr, cs.Count(), func(ids []uint32, _ uint64, isDone bool) {
		emitCount.Add(1)
		mu.Lock()
		allIDs = append(allIDs, ids...)
		mu.Unlock()
		if isDone {
			completed.Store(true)
		}
	})

	if emitCount.Load() < 1 {
		t.Error("expected at least one emit")
	}
	if !completed.Load() {
		t.Error("final emit should have done=true")
	}
	if len(allIDs) == 0 {
		t.Log("no matches found (expected for random pattern 'zzz')")
	}
}

func TestEvaluateAscendingIDs(t *testing.T) {
	lines := make([]string, 1000)
	for i := range lines {
		if i%7 == 0 {
			lines[i] = "error: match\n"
		} else {
			lines[i] = "no match\n"
		}
	}
	cs := makeStore(t, strings.Join(lines, ""))

	expr, err := Parse("error")
	if err != nil {
		t.Fatal(err)
	}

	var allIDs []uint32
	Evaluate(context.Background(), cs, expr, cs.Count(), func(ids []uint32, _ uint64, done bool) {
		allIDs = append(allIDs, ids...)
	})

	for i := 1; i < len(allIDs); i++ {
		if allIDs[i] <= allIDs[i-1] {
			t.Fatalf("IDs not ascending: %d <= %d at index %d", allIDs[i], allIDs[i-1], i)
		}
	}
}

func evaluateSerial(t *testing.T, cs *store.ChunkStore, expr FilterExpr) []uint32 {
	t.Helper()
	var ids []uint32
	total := cs.Count()
	for i := uint64(0); i < total; i++ {
		line := cs.Line(i)
		if expr.Match(line, LineMeta{}, nil) {
			ids = append(ids, uint32(i))
		}
	}
	return ids
}

func TestEvaluateRegex(t *testing.T) {
	lines := []string{
		"Connection refused\n",
		"OK\n",
		"connection timed out\n",
	}
	cs := makeStore(t, strings.Join(lines, ""))

	expr, err := Parse(`/onn.*refu/`)
	if err != nil {
		t.Fatal(err)
	}

	var allIDs []uint32
	Evaluate(context.Background(), cs, expr, cs.Count(), func(ids []uint32, _ uint64, done bool) {
		allIDs = append(allIDs, ids...)
	})

	if len(allIDs) != 1 || allIDs[0] != 0 {
		t.Errorf("expected [0], got %v", allIDs)
	}
}

func TestEvaluateExactPhrase(t *testing.T) {
	lines := []string{
		`error: "exact phrase" found` + "\n",
		"exact phrase here\n",
		"Exact phrase no match\n",
	}
	cs := makeStore(t, strings.Join(lines, ""))

	expr, err := Parse(`"exact phrase"`)
	if err != nil {
		t.Fatal(err)
	}

	var allIDs []uint32
	Evaluate(context.Background(), cs, expr, cs.Count(), func(ids []uint32, _ uint64, done bool) {
		allIDs = append(allIDs, ids...)
	})

	expected := []uint32{0, 1}
	if !slices.Equal(allIDs, expected) {
		t.Errorf("expected %v, got %v", expected, allIDs)
	}
}

func TestEmitPrefixDeltasNoDuplicates(t *testing.T) {
	collected := [][]uint32{{0, 1}, {5}, nil, {9}}
	var next uint64
	var all []uint32
	var scannedSeen []uint64
	emit := func(ids []uint32, scanned uint64, done bool) {
		all = append(all, ids...)
		scannedSeen = append(scannedSeen, scanned)
	}

	total := uint64(4 * evalChunkSize)
	collected = emitPrefix(collected, &next, 4, total, false, emit)
	if next != 2 {
		t.Fatalf("expected prefix to advance to 2, got %d", next)
	}
	if !slices.Equal(all, []uint32{0, 1, 5}) {
		t.Fatalf("first emit should carry only chunks 0-1: %v", all)
	}
	if scannedSeen[0] != 2*evalChunkSize {
		t.Errorf("scanned = %d, want %d", scannedSeen[0], 2*evalChunkSize)
	}

	collected[2] = []uint32{7}
	emitPrefix(collected, &next, 4, total, true, emit)
	expected := []uint32{0, 1, 5, 7, 9}
	if !slices.Equal(all, expected) {
		t.Fatalf("emits must be deltas with no duplicates: got %v, want %v", all, expected)
	}
	if next != 4 {
		t.Errorf("expected full drain, next = %d", next)
	}
}

func BenchmarkEvaluate(b *testing.B) {
	cs := makeStoreLarge(b, 100000)
	expr, _ := Parse("zzz")
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		Evaluate(context.Background(), cs, expr, cs.Count(), func(ids []uint32, _ uint64, done bool) {})
	}
}
