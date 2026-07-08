package source

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/edsrzf/mmap-go"
	"iz/internal/store"
)

type RotateCallback func()

type TailSource struct {
	path     string
	info     SourceInfo
	file     *os.File
	mm       mmap.MMap
	seg      int
	stat     os.FileInfo
	readOff  int64
	onRotate RotateCallback
}

func NewTailSource(path string, onRotate RotateCallback) (*TailSource, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}

	mm, err := mmap.Map(f, mmap.RDONLY, 0)
	if err != nil {
		f.Close()
		return nil, err
	}

	return &TailSource{
		path:     path,
		file:     f,
		mm:       mm,
		stat:     fi,
		readOff:  fi.Size(),
		onRotate: onRotate,
		info: SourceInfo{
			ID:   abs,
			Path: abs,
			Size: fi.Size(),
		},
	}, nil
}

func (s *TailSource) Attach(sto *store.ChunkStore) int {
	s.seg = sto.AttachExternal(s.mm)
	return s.seg
}

func (s *TailSource) Run(ctx context.Context, sto *store.ChunkStore) error {
	if err := sto.ResumeIndex(ctx, s.seg, func(lines uint64) {}); err != nil {
		return err
	}

	poll := time.NewTicker(75 * time.Millisecond)
	defer poll.Stop()

	readBuf := make([]byte, 256*1024)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-poll.C:
			fi, err := os.Stat(s.path)
			if err != nil {
				return err
			}

			newSize := fi.Size()
			if newSize < s.readOff || !sameInode(s.stat, fi) {
				s.rotate(sto)
				s.readOff = 0
				s.stat = fi
				if s.onRotate != nil {
					s.onRotate()
				}
				continue
			}

			if newSize <= s.readOff {
				continue
			}

			remaining := newSize - s.readOff
			if remaining > int64(len(readBuf)) {
				remaining = int64(len(readBuf))
			}

			n, err := s.file.ReadAt(readBuf[:remaining], s.readOff)
			if err != nil {
				return err
			}

			sto.Append(readBuf[:n])
			s.readOff += int64(n)
		}
	}
}

func (s *TailSource) Info() SourceInfo {
	return s.info
}

func (s *TailSource) Close() error {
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

func (s *TailSource) SegIndex() int {
	return s.seg
}

func (s *TailSource) rotate(sto *store.ChunkStore) {
	s.file.Close()

	s.info.Size = 0
	s.readOff = 0

	if s.mm != nil {
		s.mm.Unmap()
		s.mm = nil
	}

	f, err := os.Open(s.path)
	if err != nil {
		return
	}
	s.file = f

	fi, err := f.Stat()
	if err != nil {
		return
	}
	s.stat = fi
	s.info.Size = fi.Size()

	mm, err := mmap.Map(f, mmap.RDONLY, 0)
	if err != nil {
		return
	}
	s.mm = mm
	s.seg = sto.AttachExternal(s.mm)
	sto.IndexFirstChunk(s.seg)
}

func sameInode(a, b os.FileInfo) bool {
	as, ok := a.Sys().(*syscall.Stat_t)
	if !ok {
		return true
	}
	bs, ok := b.Sys().(*syscall.Stat_t)
	if !ok {
		return true
	}
	return as.Ino == bs.Ino
}
