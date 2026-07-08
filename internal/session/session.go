package session

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"iz/internal/source"
	"iz/internal/store"
)

const passthroughPrefix = "src:"

type SessionEntry struct {
	Source  source.Source
	Store   *store.ChunkStore
	Ctx     context.Context
	Cancel  context.CancelFunc
	srcType string
}

type Session struct {
	mu       sync.Mutex
	entries  map[string]*SessionEntry
	onAdv   func(sourceID string, from, to uint64)
}

func New() *Session {
	return &Session{
		entries: make(map[string]*SessionEntry),
	}
}

func (s *Session) SetAdvanceCallback(cb func(sourceID string, from, to uint64)) {
	s.onAdv = cb
}

func PassthroughViewID(srcID string) string {
	return passthroughPrefix + srcID
}

func SourceIDFromView(viewID string) string {
	return strings.TrimPrefix(viewID, passthroughPrefix)
}

func (s *Session) StartTail(path string, onRotate source.RotateCallback) (*SessionEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.entries[path]; ok {
		return nil, fmt.Errorf("source already open: %s", path)
	}

	ts, err := source.NewTailSource(path, onRotate)
	if err != nil {
		return nil, err
	}

	sto := store.New()
	ts.Attach(sto)

	if s.onAdv != nil {
		sto.SetAppendedCallback(func(from, to uint64) {
			s.onAdv(ts.Info().ID, from, to)
		})
	}

	ctx, cancel := context.WithCancel(context.Background())

	entry := &SessionEntry{
		Source:  ts,
		Store:   sto,
		Ctx:     ctx,
		Cancel:  cancel,
		srcType: "tail",
	}
	s.entries[ts.Info().ID] = entry

	return entry, nil
}

func (s *Session) StartStdin() (*SessionEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	stdinID := "stdin"
	if _, ok := s.entries[stdinID]; ok {
		return nil, fmt.Errorf("stdin already open")
	}

	ss := source.NewStdinSource()

	sto := store.New()

	if s.onAdv != nil {
		sto.SetAppendedCallback(func(from, to uint64) {
			s.onAdv(ss.Info().ID, from, to)
		})
	}

	ctx, cancel := context.WithCancel(context.Background())

	entry := &SessionEntry{
		Source:  ss,
		Store:   sto,
		Ctx:     ctx,
		Cancel:  cancel,
		srcType: "stdin",
	}
	s.entries[stdinID] = entry

	return entry, nil
}

func (s *Session) GetEntry(srcID string) (*SessionEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.entries[srcID]
	if !ok {
		return nil, fmt.Errorf("source not found: %s", srcID)
	}
	return entry, nil
}

func (s *Session) CloseSource(srcID string) error {
	s.mu.Lock()
	entry, ok := s.entries[srcID]
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("source not found: %s", srcID)
	}
	delete(s.entries, srcID)
	s.mu.Unlock()

	entry.Cancel()
	entry.Store.Close()

	switch src := entry.Source.(type) {
	case *source.FileSource:
		return src.Close()
	case *source.TailSource:
		return src.Close()
	}
	return nil
}

func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for id, entry := range s.entries {
		entry.Cancel()
		entry.Store.Close()
		delete(s.entries, id)
		switch src := entry.Source.(type) {
		case *source.FileSource:
			src.Close()
		case *source.TailSource:
			src.Close()
		}
	}
}

func (s *Session) EntryStore(srcID string) (*store.ChunkStore, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.entries[srcID]
	if !ok {
		return nil, fmt.Errorf("source not found: %s", srcID)
	}
	return entry.Store, nil
}

func (s *Session) EntryGen(srcID string) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.entries[srcID]
	if !ok {
		return 0
	}
	return entry.Store.Gen()
}
