package ipc

import (
	"testing"

	"iz/internal/store"
)

func makeSearchStore(t *testing.T) *store.ChunkStore {
	t.Helper()
	sto := store.New()
	sto.Append([]byte("alpha\nbeta match\ngamma\ndelta match\nepsilon\n"))
	t.Cleanup(func() { sto.Close() })
	return sto
}

func TestSearchInIDsReturnsRowIndex(t *testing.T) {
	sto := makeSearchStore(t)
	// A filter view containing lines 1 and 3.
	ids := []uint32{1, 3}

	tests := []struct {
		name     string
		fromLine int
		forward  bool
		wantLine int
		wantRow  int
		wantWrap bool
	}{
		{"forward from start", 0, true, 1, 0, false},
		{"forward past first match", 2, true, 3, 1, false},
		{"forward wraps", 4, true, 1, 0, true},
		{"backward from end", 4, false, 3, 1, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := searchInIDs(sto, ids, tt.fromLine, "match", tt.forward)
			if !res.Found {
				t.Fatal("expected a match")
			}
			if res.Line != tt.wantLine {
				t.Errorf("Line = %d, want %d", res.Line, tt.wantLine)
			}
			if res.Row != tt.wantRow {
				t.Errorf("Row = %d, want %d", res.Row, tt.wantRow)
			}
			if res.Wrapped != tt.wantWrap {
				t.Errorf("Wrapped = %v, want %v", res.Wrapped, tt.wantWrap)
			}
		})
	}
}

func TestSearchInStoreRowEqualsLine(t *testing.T) {
	sto := makeSearchStore(t)
	res := searchInStore(sto, int(sto.Count()), 0, "match", true)
	if !res.Found {
		t.Fatal("expected a match")
	}
	if res.Row != res.Line {
		t.Errorf("passthrough Row (%d) must equal Line (%d)", res.Row, res.Line)
	}
	if res.Line != 1 {
		t.Errorf("Line = %d, want 1", res.Line)
	}
}
