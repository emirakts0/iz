package query

import (
	"context"
	"crypto/rand"
	"math/big"
	"sync"

	"iz/internal/store"
)

type ViewStatus int

const (
	StatusScanning ViewStatus = iota
	StatusComplete
)

type View struct {
	ID       string
	SourceID string
	Expr     FilterExpr

	mu            sync.Mutex
	rows          []uint32
	status        ViewStatus
	gen           uint64
	progress      float64
	pendingDeltas []deltaRange

	cancel context.CancelFunc
}

type deltaRange struct {
	from uint64
	to   uint64
}

type Hook func(sourceID string, fromLine, toLine uint64, sto *store.ChunkStore)

type EmitFunc func(viewID string, total int, gen uint64, scanning bool, progress float64, rulesGen uint64)

type ViewManager struct {
	mu      sync.Mutex
	views   map[string]*View
	emitFn  EmitFunc
	storeFn func(sourceID string) (*store.ChunkStore, error)
	genFn   func(sourceID string) uint64
	rulesGenFn func(sourceID string) uint64
	hooks   []Hook
}

func NewViewManager(storeFn func(string) (*store.ChunkStore, error), genFn func(string) uint64, emitFn EmitFunc) *ViewManager {
	return &ViewManager{
		views:   make(map[string]*View),
		emitFn:  emitFn,
		storeFn: storeFn,
		genFn:   genFn,
	}
}

func (vm *ViewManager) SetRulesGenFn(fn func(sourceID string) uint64) {
	vm.rulesGenFn = fn
}

func (vm *ViewManager) getRulesGen(sourceID string) uint64 {
	if vm.rulesGenFn != nil {
		return vm.rulesGenFn(sourceID)
	}
	return 0
}

func (vm *ViewManager) emit(v *View, total int, gen uint64, scanning bool, progress float64) {
	rg := vm.getRulesGen(v.SourceID)
	vm.emitFn(v.ID, total, gen, scanning, progress, rg)
}

func (vm *ViewManager) AddHook(h Hook) {
	vm.mu.Lock()
	defer vm.mu.Unlock()
	vm.hooks = append(vm.hooks, h)
}

func (vm *ViewManager) CreatePassthrough(sourceID string) (*View, error) {
	vm.mu.Lock()
	defer vm.mu.Unlock()

	id := "src:" + sourceID

	if existing, ok := vm.views[id]; ok {
		return existing, nil
	}

	v := &View{
		ID:       id,
		SourceID: sourceID,
		Expr:     nil,
		rows:     nil,
		status:   StatusComplete,
	}
	vm.views[id] = v
	return v, nil
}

func (vm *ViewManager) CreateFilter(sourceID string, expr FilterExpr) (*View, error) {
	store, err := vm.storeFn(sourceID)
	if err != nil {
		return nil, err
	}

	viewID := generateViewID()

	v := &View{
		ID:       viewID,
		SourceID: sourceID,
		Expr:     expr,
		status:   StatusScanning,
	}

	vm.mu.Lock()
	if old, ok := vm.views[viewID]; ok {
		vm.mu.Unlock()
		return old, nil
	}
	vm.views[viewID] = v
	vm.mu.Unlock()

	ctx, cancel := context.WithCancel(context.Background())
	v.mu.Lock()
	v.cancel = cancel
	v.mu.Unlock()

	totalLines := store.Count()

	go Evaluate(ctx, store, expr, totalLines, func(ids []uint32, scanned uint64, done bool) {
		v.mu.Lock()

		if len(ids) > 0 {
			v.rows = append(v.rows, ids...)
		}

		if done {
			v.status = StatusComplete
			v.progress = 1.0
			v.gen++

			pending := make([]deltaRange, len(v.pendingDeltas))
			copy(pending, v.pendingDeltas)
			v.pendingDeltas = nil

			matchTotal := len(v.rows)
			viewGen := v.gen
			v.mu.Unlock()

			for _, dr := range pending {
				deltaIDs := vm.scanRange(store, expr, dr.from, dr.to)
				if len(deltaIDs) > 0 {
					v.mu.Lock()
					v.rows = append(v.rows, deltaIDs...)
					matchTotal = len(v.rows)
					v.mu.Unlock()
				}
			}

			v.pendingDeltas = nil

			vm.emit(v, matchTotal, viewGen, false, 1.0)
			return
		}

		if totalLines > 0 {
			v.progress = min(float64(scanned)/float64(totalLines), 1.0)
		}
		v.gen++
		matchTotal := len(v.rows)
		isScanning := v.status == StatusScanning
		curProgress := v.progress
		viewGen := v.gen
		v.mu.Unlock()

		vm.emit(v, matchTotal, viewGen, isScanning, curProgress)
	})

	return v, nil
}

func (vm *ViewManager) UpdatePassthrough(sourceID string, total int, gen uint64) {
	viewID := "src:" + sourceID
	vm.mu.Lock()
	v := vm.views[viewID]
	vm.mu.Unlock()
	if v == nil {
		return
	}
	v.mu.Lock()
	v.gen = gen
	v.mu.Unlock()
	vm.emit(v, total, gen, false, 1.0)
}

func (vm *ViewManager) Advance(sourceID string, fromLine, toLine uint64) {
	sto, err := vm.storeFn(sourceID)
	if err != nil {
		return
	}

	vm.mu.Lock()
	views := make([]*View, 0)
	for _, v := range vm.views {
		if v.SourceID == sourceID {
			views = append(views, v)
		}
	}
	vm.mu.Unlock()

	for _, h := range vm.hooks {
		h(sourceID, fromLine, toLine, sto)
	}

	for _, v := range views {
		vm.advanceView(v, sto, fromLine, toLine)
	}
}

func (vm *ViewManager) advanceView(v *View, sto *store.ChunkStore, fromLine, toLine uint64) {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.Expr == nil {
		v.gen = sto.Gen()
		viewGen := v.gen
		totalLines := int(sto.Count())
		vm.emit(v, totalLines, viewGen, false, 1.0)
		return
	}

	if v.status == StatusScanning {
		v.pendingDeltas = append(v.pendingDeltas, deltaRange{from: fromLine, to: toLine})
		return
	}

	ids := vm.scanRange(sto, v.Expr, fromLine, toLine)
	if len(ids) > 0 {
		v.rows = append(v.rows, ids...)
	}
	v.gen++
	matchTotal := len(v.rows)
	viewGen := v.gen

	vm.emit(v, matchTotal, viewGen, false, 1.0)
}

func (vm *ViewManager) scanRange(sto *store.ChunkStore, expr FilterExpr, from, to uint64) []uint32 {
	if from >= to {
		return nil
	}
	ids := make([]uint32, 0, (to-from)/10+1)
	for i := from; i < to; i++ {
		line := sto.Line(i)
		if expr.Match(line, LineMeta{}, nil) {
			ids = append(ids, uint32(i))
		}
	}
	return ids
}

func (vm *ViewManager) View(viewID string) *View {
	vm.mu.Lock()
	defer vm.mu.Unlock()
	return vm.views[viewID]
}

func (vm *ViewManager) Dispose(viewID string) {
	vm.mu.Lock()
	v := vm.views[viewID]
	delete(vm.views, viewID)
	vm.mu.Unlock()

	if v == nil {
		return
	}

	v.mu.Lock()
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
	v.mu.Unlock()

	v.mu.Lock()
	v.rows = nil
	v.mu.Unlock()
}

// DisposeAll removes every view of sourceID and returns the removed view IDs
// so callers can clean up per-view state (e.g. coalescer slots).
func (vm *ViewManager) DisposeAll(sourceID string) []string {
	vm.mu.Lock()
	var removed []string
	var views []*View
	for id, v := range vm.views {
		if v.SourceID == sourceID {
			removed = append(removed, id)
			views = append(views, v)
			delete(vm.views, id)
		}
	}
	vm.mu.Unlock()

	for _, v := range views {
		v.mu.Lock()
		if v.cancel != nil {
			v.cancel()
			v.cancel = nil
		}
		v.rows = nil
		v.mu.Unlock()
	}
	return removed
}

func (v *View) IsPassthrough() bool {
	return v.Expr == nil
}

func (v *View) LineIDs(start, count int) (ids []uint32, isPassthrough bool) {
	v.mu.Lock()
	defer 	v.mu.Unlock()

	if v.rows == nil {
		return nil, true
	}

	end := start + count
	if end > len(v.rows) {
		end = len(v.rows)
	}
	if start >= len(v.rows) {
		return nil, false
	}

	result := make([]uint32, end-start)
	copy(result, v.rows[start:end])
	return result, false
}

func (v *View) Total() int {
	v.mu.Lock()
	defer 	v.mu.Unlock()
	if v.rows == nil {
		return 0
	}
	return len(v.rows)
}

func (v *View) Gen() uint64 {
	v.mu.Lock()
	defer 	v.mu.Unlock()
	return v.gen
}

func (v *View) Scanning() bool {
	v.mu.Lock()
	defer 	v.mu.Unlock()
	return v.status == StatusScanning
}

var viewIDChars = []byte("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789")

func generateViewID() string {
	const length = 16
	b := make([]byte, length)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(viewIDChars))))
		if err != nil {
			b[i] = viewIDChars[i%len(viewIDChars)]
		} else {
			b[i] = viewIDChars[n.Int64()]
		}
	}
	return string(b)
}
