package query

import (
	"context"
	"runtime"
	"sync"
	"time"

	"iz/internal/store"
)

const evalChunkSize = 64 * 1024

type chunkResult struct {
	idx uint64
	ids []uint32
}

// Evaluate scans the store in parallel and reports matches through emit.
// Each emit carries only the newly matched IDs since the previous emit
// (in line order), plus the number of lines scanned so far.
func Evaluate(ctx context.Context, sto *store.ChunkStore, expr FilterExpr, initialTotal uint64, emit func(ids []uint32, scanned uint64, done bool)) {
	if expr == nil {
		emit(nil, initialTotal, true)
		return
	}

	total := initialTotal
	if total == 0 {
		emit(nil, 0, true)
		return
	}

	numWorkers := runtime.NumCPU()
	numChunks := (total + evalChunkSize - 1) / evalChunkSize

	chunks := make(chan struct {
		idx   uint64
		start uint64
		end   uint64
	}, numWorkers)

	results := make(chan chunkResult, numWorkers)

	var wg sync.WaitGroup
	for w := 0; w < numWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ch := range chunks {
				select {
				case <-ctx.Done():
					return
				default:
				}
				var ids []uint32
				for i := ch.start; i < ch.end; i++ {
					line := sto.Line(i)
					if expr.Match(line, LineMeta{}, nil) {
						ids = append(ids, uint32(i))
					}
				}
				results <- chunkResult{idx: ch.idx, ids: ids}
			}
		}()
	}

	go func() {
		for i := uint64(0); i < numChunks; i++ {
			start := i * evalChunkSize
			end := start + evalChunkSize
			if end > total {
				end = total
			}
			chunks <- struct {
				idx   uint64
				start uint64
				end   uint64
			}{idx: i, start: start, end: end}
		}
		close(chunks)
		wg.Wait()
		close(results)
	}()

	collected := make([][]uint32, numChunks)
	nextToEmit := uint64(0)
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			collected = emitPrefix(collected, &nextToEmit, numChunks, total, false, emit)
		case res, ok := <-results:
			if !ok {
				collected = emitPrefix(collected, &nextToEmit, numChunks, total, true, emit)
				return
			}
			collected[res.idx] = res.ids
		case <-ctx.Done():
			emit(nil, min(nextToEmit*evalChunkSize, total), true)
			return
		}
	}
}

// emitPrefix drains the contiguous prefix of completed chunks and emits
// only their IDs (a delta, not the cumulative match list).
func emitPrefix(collected [][]uint32, nextToEmit *uint64, totalChunks, total uint64, done bool, emit func(ids []uint32, scanned uint64, done bool)) [][]uint32 {
	var batch []uint32
	for *nextToEmit < totalChunks && collected[*nextToEmit] != nil {
		batch = append(batch, collected[*nextToEmit]...)
		collected[*nextToEmit] = nil
		*nextToEmit++
	}
	if len(batch) > 0 || done {
		emit(batch, min(*nextToEmit*evalChunkSize, total), done)
	}
	return collected
}
