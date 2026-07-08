package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/edsrzf/mmap-go"
	"iz/internal/parse"
)

const (
	indexChunkSize       = int64(8 * 1024 * 1024)
	DefaultSpillThreshold = int64(64 * 1024 * 1024)
	initialMemCapacity   = 4 * 1024 * 1024
)

type segIndex struct {
	offsets []int64
}

type LineIndex struct {
	mu      sync.Mutex
	perSeg  []*segIndex
	segBase []uint64
	total   atomic.Uint64
}

func newLineIndex() *LineIndex {
	return &LineIndex{}
}

func (li *LineIndex) addSegment() int {
	li.mu.Lock()
	defer li.mu.Unlock()
	li.perSeg = append(li.perSeg, &segIndex{offsets: make([]int64, 0, 1024)})
	li.segBase = append(li.segBase, li.total.Load())
	return len(li.perSeg) - 1
}

func (li *LineIndex) appendToSegment(segIdx int, offsets []int64) {
	if len(offsets) == 0 {
		return
	}
	li.mu.Lock()
	si := li.perSeg[segIdx]
	si.offsets = append(si.offsets, offsets...)
	li.total.Store(li.total.Load() + uint64(len(offsets)))
	li.mu.Unlock()
}

func (li *LineIndex) lineCountForSeg(segIdx int) uint64 {
	li.mu.Lock()
	defer li.mu.Unlock()
	return uint64(len(li.perSeg[segIdx].offsets))
}

func (li *LineIndex) totalLines() uint64 {
	return li.total.Load()
}

func (li *LineIndex) offsetFor(n uint64) (segIdx int, byteOffset int64) {
	li.mu.Lock()
	defer li.mu.Unlock()

	lo, hi := 0, len(li.segBase)
	for lo < hi {
		mid := lo + (hi-lo)/2
		if li.segBase[mid] <= n {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	segIdx = lo - 1
	local := int(n - li.segBase[segIdx])
	byteOffset = li.perSeg[segIdx].offsets[local]
	return
}

type indexState struct {
	nextOffset int64
	carryLine  int64
}

type StoreOption func(*ChunkStore)

func WithSpillThreshold(n int64) StoreOption {
	return func(s *ChunkStore) {
		s.spillThresh = n
	}
}

type AppendedCallback func(fromLine, toLine uint64)

type ChunkStore struct {
	segments  []Segment
	index     *LineIndex
	gen       atomic.Uint64
	idxStates map[int]*indexState

	carry       []byte
	activeSeg   int
	spillThresh int64
	tempFiles   []*os.File

	onAppended AppendedCallback

	metaStore *parse.MetaStore
	jsonCodec parse.LineCodec
	plainCodec parse.LineCodec
	rulesGen  atomic.Uint64
}

func New(opts ...StoreOption) *ChunkStore {
	cs := &ChunkStore{
		index:       newLineIndex(),
		idxStates:   make(map[int]*indexState),
		activeSeg:   -1,
		spillThresh: DefaultSpillThreshold,
		metaStore:   parse.NewMetaStore(),
		jsonCodec:   &parse.JSONCodec{},
		plainCodec:  &parse.PlaintextCodec{},
	}
	for _, opt := range opts {
		opt(cs)
	}
	return cs
}

func (s *ChunkStore) Segments() []Segment {
	return s.segments
}

func (s *ChunkStore) SetAppendedCallback(cb AppendedCallback) {
	s.onAppended = cb
}

func (s *ChunkStore) AttachExternal(mm mmap.MMap) int {
	seg := newExternalSegment(mm)
	idx := len(s.segments)
	s.segments = append(s.segments, seg)
	s.index.addSegment()
	s.idxStates[idx] = &indexState{}
	return idx
}

func (s *ChunkStore) Append(p []byte) {
	if len(p) == 0 {
		return
	}

	var data []byte
	if len(s.carry) > 0 {
		data = make([]byte, 0, len(s.carry)+len(p))
		data = append(data, s.carry...)
		data = append(data, p...)
		s.carry = s.carry[:0]
	} else {
		data = p
	}

	countBefore := s.Count()

	segIdx := s.ensureWritable()
	seg := s.segments[segIdx].(writableSegment)

	startOff := int64(seg.Size())
	seg.append(data)

	offsets, nextStart := scanLiveLines(data, startOff)

	if len(offsets) > 0 {
		s.index.appendToSegment(segIdx, offsets)
		s.populateMetas(data, offsets, startOff)
		s.incrementGen()
	}

	if nextStart < seg.Size() {
		carryLen := seg.Size() - nextStart
		s.carry = make([]byte, carryLen)
		copy(s.carry, seg.Data()[nextStart:])
		seg.trim(nextStart)
	}

	if s.spillThresh > 0 && seg.Size() >= s.spillThresh {
		s.spillToDisk(segIdx)
	}

	if s.onAppended != nil {
		countAfter := s.Count()
		if countAfter > countBefore {
			s.onAppended(countBefore, countAfter)
		}
	}
}

func (s *ChunkStore) ensureWritable() int {
	if s.activeSeg >= 0 && s.activeSeg < len(s.segments) {
		if _, ok := s.segments[s.activeSeg].(writableSegment); ok {
			return s.activeSeg
		}
	}

	ms := newMemSegment(initialMemCapacity)
	idx := len(s.segments)
	s.segments = append(s.segments, ms)
	s.index.addSegment()
	s.idxStates[idx] = &indexState{}
	s.activeSeg = idx
	return idx
}

func (s *ChunkStore) spillToDisk(segIdx int) {
	ms, ok := s.segments[segIdx].(writableSegment)
	if !ok {
		return
	}

	f, err := os.CreateTemp("", "iz-seg-*.bin")
	if err != nil {
		return
	}

	data := ms.Data()
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(f.Name())
		return
	}

	mm, err := mmap.Map(f, mmap.RDONLY, 0)
	if err != nil {
		f.Close()
		os.Remove(f.Name())
		return
	}

	s.segments[segIdx] = newExternalSegment(mm)
	s.tempFiles = append(s.tempFiles, f)
	s.activeSeg = -1
}

func (s *ChunkStore) Close() error {
	var errs []error
	for _, f := range s.tempFiles {
		name := f.Name()
		f.Close()
		if err := os.Remove(name); err != nil {
			errs = append(errs, err)
		}
	}
	s.tempFiles = nil
	if len(errs) > 0 {
		return errs[0]
	}
	return nil
}

func (s *ChunkStore) CleanOrphanTemp() {
	entries, err := os.ReadDir(os.TempDir())
	if err != nil {
		return
	}
	for _, e := range entries {
		if matched, _ := filepath.Match("iz-seg-*.bin", e.Name()); matched {
			os.Remove(filepath.Join(os.TempDir(), e.Name()))
		}
	}
}

func (s *ChunkStore) incrementGen() {
	s.gen.Add(1)
}

func (s *ChunkStore) Gen() uint64 {
	return s.gen.Load()
}

func (s *ChunkStore) Count() uint64 {
	return s.index.totalLines()
}

func (s *ChunkStore) Line(n uint64) []byte {
	segIdx, offset := s.index.offsetFor(n)
	data := s.segments[segIdx].Data()

	start := offset
	end := int64(len(data))
	if delim := bytes.IndexByte(data[start:], '\n'); delim >= 0 {
		end = start + int64(delim)
	}

	return data[start:end]
}

func (s *ChunkStore) IndexFirstChunk(segIdx int) {
	data := s.segments[segIdx].Data()
	size := int64(len(data))

	if size == 0 {
		return
	}

	chunkEnd := indexChunkSize
	if chunkEnd > size {
		chunkEnd = size
	}

	chunk := data[:int(chunkEnd)]
	offsets, nextLine := scanChunk(chunk, 0, 0)

	if len(offsets) > 0 {
		s.index.appendToSegment(segIdx, offsets)
		s.populateMetas(data, offsets, 0)
		s.incrementGen()
	}

	if st := s.idxStates[segIdx]; st != nil {
		st.nextOffset = chunkEnd
		st.carryLine = nextLine
	}

	if chunkEnd >= size && nextLine < size {
		s.index.appendToSegment(segIdx, []int64{nextLine})
		s.populateMetas(data, []int64{nextLine}, 0)
		s.incrementGen()
	}
}

func (s *ChunkStore) ResumeIndex(ctx context.Context, segIdx int, progress func(lines uint64)) error {
	data := s.segments[segIdx].Data()
	size := int64(len(data))

	st := s.idxStates[segIdx]
	if st == nil {
		st = &indexState{}
		s.idxStates[segIdx] = st
	}

	for off := st.nextOffset; off < size; off += indexChunkSize {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		end := off + indexChunkSize
		if end > size {
			end = size
		}

		chunk := data[int(off):int(end)]
		offsets, nextLine := scanChunk(chunk, off, st.carryLine)

		if len(offsets) > 0 {
			s.index.appendToSegment(segIdx, offsets)
			s.populateMetas(data, offsets, 0)
			s.incrementGen()
		}
		st.carryLine = nextLine
		st.nextOffset = end

		if progress != nil {
			progress(s.index.totalLines())
		}
	}

	if st.carryLine > 0 && st.carryLine < size {
		dataLen := int64(len(data))
		if st.nextOffset >= dataLen || st.carryLine < st.nextOffset {
			s.index.appendToSegment(segIdx, []int64{st.carryLine})
			s.incrementGen()
			if progress != nil {
				progress(s.index.totalLines())
			}
		}
	}

	return nil
}

func scanChunk(data []byte, baseScan int64, lineStart int64) (offsets []int64, newLineStart int64) {
	caps := len(data) / 80
	if caps < 1 {
		caps = 1
	}
	offsets = make([]int64, 0, caps)

	for i := 0; i < len(data); {
		idx := bytes.IndexByte(data[i:], '\n')
		if idx < 0 {
			break
		}
		offsets = append(offsets, lineStart)
		lineStart = baseScan + int64(i) + int64(idx) + 1
		i += idx + 1
	}

	return offsets, lineStart
}

func scanLiveLines(data []byte, baseOff int64) (offsets []int64, nextStart int64) {
	nextStart = baseOff
	for i := 0; i < len(data); {
		idx := bytes.IndexByte(data[i:], '\n')
		if idx < 0 {
			break
		}
		offsets = append(offsets, nextStart)
		nextStart = baseOff + int64(i) + int64(idx) + 1
		i += idx + 1
	}
	return offsets, nextStart
}

func (s *ChunkStore) populateMetas(data []byte, offsets []int64, baseOff int64) {
	if len(offsets) == 0 {
		return
	}
	metas := make([]parse.LineMeta, len(offsets))
	for i, off := range offsets {
		relStart := off - baseOff
		var line []byte
		if i+1 < len(offsets) {
			relEnd := offsets[i+1] - baseOff - 1
			line = data[relStart:relEnd]
		} else {
			line = data[relStart:]
			if len(line) > 0 && line[len(line)-1] == '\n' {
				line = line[:len(line)-1]
			}
		}
		fmt := parse.DetectFormat(line)
		metas[i].Format = fmt
		if fmt == parse.FormatJSON {
			meta := s.jsonCodec.Meta(line)
			metas[i].Level = meta.Level
			metas[i].TsMs = meta.TsMs
		}
	}
	s.metaStore.AppendMetas(metas)
}

func (s *ChunkStore) GetMeta(n uint64) (parse.LineMeta, bool) {
	return s.metaStore.MetaAt(n)
}

func (s *ChunkStore) SetStyle(n uint64, style uint8) {
	s.metaStore.SetStyle(n, style)
}

func (s *ChunkStore) RulesGen() uint64 {
	return s.rulesGen.Load()
}

func (s *ChunkStore) IncrementRulesGen() {
	s.rulesGen.Add(1)
}
