package query

import (
	"strings"
	"testing"
	"time"

	"iz/internal/store"
)

func createViewManager(t *testing.T) (*ViewManager, *store.ChunkStore) {
	t.Helper()
	cs := makeStore(t, strings.Join([]string{
		"error: something failed\n",
		"info: all good\n",
		"warning: error detected\n",
		"error: timeout\n",
		"debug: trace\n",
	}, ""))

	storeFn := func(srcID string) (*store.ChunkStore, error) {
		return cs, nil
	}
	genFn := func(srcID string) uint64 {
		return cs.Gen()
	}

	emitFn := func(viewID string, total int, gen uint64, scanning bool, progress float64, rulesGen uint64) {}

	return NewViewManager(storeFn, genFn, emitFn), cs
}

func TestViewManagerCreatePassthrough(t *testing.T) {
	vm, _ := createViewManager(t)

	v, err := vm.CreatePassthrough("test-source")
	if err != nil {
		t.Fatal(err)
	}

	if !v.IsPassthrough() {
		t.Error("expected passthrough view")
	}
	if v.ID != "src:test-source" {
		t.Errorf("view ID: %s", v.ID)
	}

	ids, isPassthrough := v.LineIDs(0, 10)
	if !isPassthrough {
		t.Error("expected isPassthrough=true")
	}
	if ids != nil {
		t.Error("expected nil ids for passthrough")
	}
}

func TestViewManagerCreateFilter(t *testing.T) {
	vm, cs := createViewManager(t)

	expr, err := Parse("error")
	if err != nil {
		t.Fatal(err)
	}

	v, err := vm.CreateFilter("test-source", expr)
	if err != nil {
		t.Fatal(err)
	}

	if v.IsPassthrough() {
		t.Error("filter view should not be passthrough")
	}
	if v.ID == "" || v.ID == "src:test-source" {
		t.Errorf("unexpected filter view ID: %s", v.ID)
	}

	time.Sleep(200 * time.Millisecond)

	ids, isPassthrough := v.LineIDs(0, 10)
	if isPassthrough {
		t.Error("expected isPassthrough=false")
	}
	if len(ids) == 0 {
		t.Error("expected matches for 'error' filter")
	}
	_ = cs
}

func TestViewManagerCreateFilterEmptyStore(t *testing.T) {
	emptyCS := store.New()
	storeFn := func(srcID string) (*store.ChunkStore, error) {
		return emptyCS, nil
	}
	genFn := func(srcID string) uint64 {
		return 0
	}
	emitFn := func(viewID string, total int, gen uint64, scanning bool, progress float64, rulesGen uint64) {}
	vm := NewViewManager(storeFn, genFn, emitFn)

	expr, err := Parse("error")
	if err != nil {
		t.Fatal(err)
	}

	v, err := vm.CreateFilter("empty-source", expr)
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(100 * time.Millisecond)

	if v.Total() != 0 {
		t.Errorf("expected 0 total for empty store, got %d", v.Total())
	}
	if v.Scanning() {
		t.Error("expected scanning=false for empty store")
	}
}

func TestViewManagerDispose(t *testing.T) {
	vm, _ := createViewManager(t)

	expr, _ := Parse("error")
	v, _ := vm.CreateFilter("test-source", expr)
	viewID := v.ID

	vm.Dispose(viewID)
	if got := vm.View(viewID); got != nil {
		t.Error("view should be nil after dispose")
	}
}

func TestViewManagerDisposeAllBySource(t *testing.T) {
	vm, _ := createViewManager(t)

	expr, _ := Parse("error")
	v1, _ := vm.CreateFilter("source-A", expr)
	v2, _ := vm.CreateFilter("source-A", expr)
	v3, _ := vm.CreatePassthrough("source-B")

	vm.DisposeAll("source-A")

	if vm.View(v1.ID) != nil {
		t.Error("v1 should be disposed")
	}
	if vm.View(v2.ID) != nil {
		t.Error("v2 should be disposed")
	}
	if vm.View(v3.ID) == nil {
		t.Error("v3 (source-B) should not be disposed")
	}
}

func TestViewConcurrentReadWrite(t *testing.T) {
	vm, _ := createViewManager(t)

	expr, _ := Parse("error")
	v, _ := vm.CreateFilter("test-source", expr)

	time.Sleep(200 * time.Millisecond)

	done := make(chan struct{})
	go func() {
		for i := 0; i < 1000; i++ {
			v.LineIDs(0, 5)
			v.Total()
			v.Scanning()
		}
		done <- struct{}{}
	}()
	<-done
}

func TestAdvancePassthrough(t *testing.T) {
	cs := store.New()

	srcID := "live-source"
	vm := NewViewManager(
		func(id string) (*store.ChunkStore, error) { return cs, nil },
		func(id string) uint64 { return cs.Gen() },
		func(viewID string, total int, gen uint64, scanning bool, progress float64, rulesGen uint64) {},
	)

	v, _ := vm.CreatePassthrough(srcID)

	cs.Append([]byte("line1\nline2\n"))
	vm.Advance(srcID, 0, 2)

	if cs.Count() != 2 {
		t.Fatalf("count = %d, want 2", cs.Count())
	}
	if v.Gen() == 0 {
		t.Error("passthrough gen should be updated after advance")
	}
}

func TestAdvanceFilter(t *testing.T) {
	cs := store.New()
	cs.Append([]byte("info: start\n"))

	srcID := "live-source"
	vm := NewViewManager(
		func(id string) (*store.ChunkStore, error) { return cs, nil },
		func(id string) uint64 { return cs.Gen() },
		func(viewID string, total int, gen uint64, scanning bool, progress float64, rulesGen uint64) {},
	)

	expr, _ := Parse("error")
	v, _ := vm.CreateFilter(srcID, expr)
	time.Sleep(200 * time.Millisecond)

	if v.Total() != 0 {
		t.Fatalf("initial total = %d, want 0", v.Total())
	}

	cs.Append([]byte("error: something\n"))
	vm.Advance(srcID, 1, 2)

	if v.Total() != 1 {
		t.Fatalf("after advance total = %d, want 1", v.Total())
	}

	ids, _ := v.LineIDs(0, 1)
	if len(ids) != 1 || ids[0] != 1 {
		t.Errorf("expected line ID 1, got %v", ids)
	}
}

func TestAdvanceDuringFullEval(t *testing.T) {
	cs := store.New()

	var buf strings.Builder
	for i := 0; i < 50000; i++ {
		buf.WriteString("info: line\n")
	}
	cs.Append([]byte(buf.String()))

	srcID := "big-source"
	vm := NewViewManager(
		func(id string) (*store.ChunkStore, error) { return cs, nil },
		func(id string) uint64 { return cs.Gen() },
		func(viewID string, total int, gen uint64, scanning bool, progress float64, rulesGen uint64) {},
	)

	expr, _ := Parse("error")
	v, _ := vm.CreateFilter(srcID, expr)

	cs.Append([]byte("error: incoming\n"))
	vm.Advance(srcID, 50000, 50001)

	time.Sleep(500 * time.Millisecond)

	if v.Scanning() {
		t.Fatal("expected scanning complete")
	}
	if v.Total() != 1 {
		t.Errorf("total = %d, want 1 (pending delta should be drained)", v.Total())
	}
}

func TestIncrementalEvalEquivalence(t *testing.T) {
	csA := store.New()
	csA.Append([]byte("info: 1\nerror: a\ninfo: 2\nerror: b\ninfo: 3\n"))

	csB := store.New()
	csB.Append([]byte("info: 1\n"))
	csB.Append([]byte("error: a\ninfo: 2\n"))
	csB.Append([]byte("error: b\ninfo: 3\n"))

	expr, _ := Parse("error")

	vmA := NewViewManager(
		func(id string) (*store.ChunkStore, error) { return csA, nil },
		func(id string) uint64 { return csA.Gen() },
		func(viewID string, total int, gen uint64, scanning bool, progress float64, rulesGen uint64) {},
	)
	vA, _ := vmA.CreateFilter("src1", expr)
	time.Sleep(200 * time.Millisecond)

	vmB := NewViewManager(
		func(id string) (*store.ChunkStore, error) { return csB, nil },
		func(id string) uint64 { return csB.Gen() },
		func(viewID string, total int, gen uint64, scanning bool, progress float64, rulesGen uint64) {},
	)

	for i := uint64(0); i < 1000; i++ {
		csB.Append([]byte("noise\n"))
		vmB.Advance("src2", csB.Count()-1, csB.Count())
	}

	vB, _ := vmB.CreateFilter("src2", expr)
	time.Sleep(200 * time.Millisecond)

	if vA.Total() != vB.Total() {
		t.Errorf("equivalence violated: full eval=%d, incremental=%d", vA.Total(), vB.Total())
	}
}

func TestHookCalled(t *testing.T) {
	cs := store.New()

	vm := NewViewManager(
		func(id string) (*store.ChunkStore, error) { return cs, nil },
		func(id string) uint64 { return cs.Gen() },
		func(viewID string, total int, gen uint64, scanning bool, progress float64, rulesGen uint64) {},
	)

	var hookFrom, hookTo uint64
	vm.AddHook(func(sourceID string, fromLine, toLine uint64, sto *store.ChunkStore) {
		hookFrom = fromLine
		hookTo = toLine
	})

	cs.Append([]byte("line1\nline2\n"))
	vm.Advance("src", 0, 2)

	if hookFrom != 0 || hookTo != 2 {
		t.Errorf("hook received (%d, %d), want (0, 2)", hookFrom, hookTo)
	}
}
