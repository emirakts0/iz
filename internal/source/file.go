package source

import (
	"context"
	"os"
	"path/filepath"

	"github.com/edsrzf/mmap-go"
	"iz/internal/store"
)

type SourceInfo struct {
	ID   string `json:"id"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

type Source interface {
	Run(ctx context.Context, sto *store.ChunkStore) error
	Info() SourceInfo
	Attach(sto *store.ChunkStore) int
}

type FileSource struct {
	info SourceInfo
	mm   mmap.MMap
	seg  int
	file *os.File
}

func NewFileSource(path string) (*FileSource, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}

	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	mm, err := mmap.Map(f, mmap.RDONLY, 0)
	if err != nil {
		f.Close()
		return nil, err
	}

	return &FileSource{
		info: SourceInfo{
			ID:   abs,
			Path: abs,
			Size: fi.Size(),
		},
		mm:   mm,
		file: f,
	}, nil
}

func (s *FileSource) Attach(sto *store.ChunkStore) int {
	s.seg = sto.AttachExternal(s.mm)
	return s.seg
}

func (s *FileSource) Run(ctx context.Context, sto *store.ChunkStore) error {
	return sto.ResumeIndex(ctx, s.seg, func(lines uint64) {})
}

func (s *FileSource) Info() SourceInfo {
	return s.info
}

func (s *FileSource) Close() error {
	var errs []error
	if s.mm != nil {
		if err := s.mm.Unmap(); err != nil {
			errs = append(errs, err)
		}
	}
	if s.file != nil {
		if err := s.file.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return errs[0]
	}
	return nil
}

func (s *FileSource) SegIndex() int {
	return s.seg
}
