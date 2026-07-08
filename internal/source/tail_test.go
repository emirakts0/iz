package source

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"iz/internal/store"
)

func TestTailSource(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tail.log")

	initial := "line1\nline2\nline3\n"
	if err := os.WriteFile(path, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	ts, err := NewTailSource(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ts.Close()

	sto := store.New()
	ts.Attach(sto)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go ts.Run(ctx, sto)

	time.Sleep(150 * time.Millisecond)

	if sto.Count() != 3 {
		t.Fatalf("initial count = %d, want 3", sto.Count())
	}

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	if _, err := f.WriteString("line4\nline5\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Sync(); err != nil {
		t.Fatal(err)
	}

	time.Sleep(300 * time.Millisecond)

	if sto.Count() != 5 {
		t.Fatalf("after append count = %d, want 5", sto.Count())
	}

	if string(sto.Line(3)) != "line4" {
		t.Errorf("line 3 = %q, want 'line4'", sto.Line(3))
	}
	if string(sto.Line(4)) != "line5" {
		t.Errorf("line 4 = %q, want 'line5'", sto.Line(4))
	}
}

func TestTailSourceLargeBatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tail_large.log")

	if err := os.WriteFile(path, []byte("start\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	ts, err := NewTailSource(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ts.Close()

	sto := store.New()
	ts.Attach(sto)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go ts.Run(ctx, sto)
	time.Sleep(150 * time.Millisecond)

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	n := 10000
	for i := range n {
		f.WriteString("bulk line " + string(rune('0'+byte(i%10))) + "\n")
	}
	f.Sync()

	time.Sleep(500 * time.Millisecond)

	expected := uint64(n + 1)
	if sto.Count() != expected {
		t.Fatalf("count = %d, want %d", sto.Count(), expected)
	}
}

func TestTailRotateDetection(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rotate.log")

	if err := os.WriteFile(path, []byte("old1\nold2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	rotated := atomic.Bool{}
	ts, err := NewTailSource(path, func() {
		rotated.Store(true)
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ts.Close()

	sto := store.New()
	ts.Attach(sto)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go ts.Run(ctx, sto)
	time.Sleep(150 * time.Millisecond)

	if sto.Count() != 2 {
		t.Fatalf("initial count = %d, want 2", sto.Count())
	}

	os.Rename(path, path+".1")

	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("new1\nnew2\nnew3\n")
	f.Close()

	time.Sleep(300 * time.Millisecond)

	if !rotated.Load() {
		t.Error("rotate callback was not called after file replacement")
	}

	total := sto.Count()
	if total < 5 {
		t.Errorf("count after rotate = %d, want >= 5 (2 old + 3 new)", total)
	}
}
