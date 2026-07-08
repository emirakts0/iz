package source

import (
	"context"
	"os"
	"testing"
	"time"

	"iz/internal/store"
)

func TestStdinSource(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()

	origStdin := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = origStdin }()

	ss := NewStdinSource()
	sto := store.New()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- ss.Run(ctx, sto)
	}()

	if _, err := w.WriteString("pipe1\npipe2\npipe3\n"); err != nil {
		t.Fatal(err)
	}

	time.Sleep(200 * time.Millisecond)

	if sto.Count() != 3 {
		t.Fatalf("count = %d, want 3", sto.Count())
	}

	if string(sto.Line(0)) != "pipe1" {
		t.Errorf("line 0 = %q, want 'pipe1'", sto.Line(0))
	}
	if string(sto.Line(2)) != "pipe3" {
		t.Errorf("line 2 = %q, want 'pipe3'", sto.Line(2))
	}

	if _, err := w.WriteString("pipe4\n"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)

	if sto.Count() != 4 {
		t.Fatalf("count after second write = %d, want 4", sto.Count())
	}

	w.Close()
	time.Sleep(200 * time.Millisecond)

	select {
	case runErr := <-errCh:
		if runErr != nil {
			t.Errorf("Run returned error on EOF: %v", runErr)
		}
	case <-time.After(2 * time.Second):
		t.Error("Run did not return after pipe close")
	}
}

func TestStdinEmpty(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	w.Close()
	defer r.Close()

	origStdin := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = origStdin }()

	ss := NewStdinSource()
	sto := store.New()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	err = ss.Run(ctx, sto)
	if err != nil {
		t.Errorf("Run on empty stdin should return nil, got %v", err)
	}
}
