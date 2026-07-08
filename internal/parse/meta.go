package parse

import "sync"

type MetaStore struct {
	mu      sync.Mutex
	records []LineMeta
}

func NewMetaStore() *MetaStore {
	return &MetaStore{}
}

func (ms *MetaStore) AppendMeta(m LineMeta) uint64 {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	idx := uint64(len(ms.records))
	ms.records = append(ms.records, m)
	return idx
}

func (ms *MetaStore) AppendMetas(metas []LineMeta) (fromLine, toLine uint64) {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	fromLine = uint64(len(ms.records))
	ms.records = append(ms.records, metas...)
	return fromLine, uint64(len(ms.records))
}

func (ms *MetaStore) MetaAt(i uint64) (LineMeta, bool) {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if i >= uint64(len(ms.records)) {
		return LineMeta{}, false
	}
	return ms.records[i], true
}

func (ms *MetaStore) SetStyle(i uint64, style uint8) {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if i < uint64(len(ms.records)) {
		ms.records[i].Style = style
	}
}

func (ms *MetaStore) Count() uint64 {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	return uint64(len(ms.records))
}
