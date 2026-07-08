package store

import (
	"os"

	"github.com/edsrzf/mmap-go"
)

type Segment interface {
	Data() []byte
	Size() int64
}

type externalSegment struct {
	mm mmap.MMap
}

func newExternalSegment(mm mmap.MMap) *externalSegment {
	return &externalSegment{mm: mm}
}

func (s *externalSegment) Data() []byte {
	return s.mm
}

func (s *externalSegment) Size() int64 {
	return int64(len(s.mm))
}

type writableSegment interface {
	Segment
	append(p []byte)
	trim(newSize int64)
	detachFile() *os.File
}

type memSegment struct {
	data []byte
	size int
	file *os.File
}

func newMemSegment(capacity int) *memSegment {
	if capacity < 1 {
		capacity = 4 * 1024 * 1024
	}
	return &memSegment{data: make([]byte, 0, capacity)}
}

func (s *memSegment) Data() []byte {
	return s.data[:s.size]
}

func (s *memSegment) Size() int64 {
	return int64(s.size)
}

func (s *memSegment) append(p []byte) {
	need := s.size + len(p)
	if need > cap(s.data) {
		newCap := need
		if dbl := cap(s.data) * 2; dbl > newCap {
			newCap = dbl
		}
		bigger := make([]byte, s.size, newCap)
		copy(bigger, s.data[:s.size])
		s.data = bigger
	}
	s.data = append(s.data[:s.size], p...)
	s.size = len(s.data)
}

func (s *memSegment) trim(newSize int64) {
	if newSize < 0 {
		newSize = 0
	}
	if int64(s.size) < newSize {
		return
	}
	s.size = int(newSize)
}

func (s *memSegment) detachFile() *os.File {
	f := s.file
	s.file = nil
	return f
}
