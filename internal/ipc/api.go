package ipc

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"iz/internal/parse"
	"iz/internal/query"
	"iz/internal/rules"
	"iz/internal/session"
	"iz/internal/store"
)

const maxPayloadRows = 500

type API struct {
	app         *application.App
	session     *session.Session
	viewManager *query.ViewManager
	ruleEngine  *rules.RuleEngine

	viewCoalescer    *KeyedCoalescer[ViewUpdatePayload]
	statsCoalescer   *KeyedCoalescer[SourceStatsPayload]
	ruleHitCoalescer *KeyedCoalescer[RuleHitPayload]
}

func NewAPI(app *application.App, sess *session.Session) *API {
	api := &API{
		app:     app,
		session: sess,
	}

	api.viewCoalescer = NewKeyedCoalescer(50*time.Millisecond, func(p ViewUpdatePayload) {
		app.Event.Emit(EventViewUpdate, p)
	})
	api.statsCoalescer = NewKeyedCoalescer(1000*time.Millisecond, func(p SourceStatsPayload) {
		app.Event.Emit(EventSourceStats, p)
	})
	api.ruleHitCoalescer = NewKeyedCoalescer(500*time.Millisecond, func(p RuleHitPayload) {
		app.Event.Emit(EventRuleHit, p)
	})

	api.ruleEngine = rules.New(func(sourceID string, hits []rules.RuleHit) {
		if len(hits) == 0 {
			return
		}
		last := hits[len(hits)-1]
		api.ruleHitCoalescer.Set(sourceID, RuleHitPayload{
			RuleID:   last.RuleID,
			SourceID: sourceID,
			Count:    len(hits),
			LastRow:  uint32(last.LineNum),
		})
	})

	api.viewManager = query.NewViewManager(
		func(srcID string) (*store.ChunkStore, error) {
			return sess.EntryStore(srcID)
		},
		func(srcID string) uint64 {
			return sess.EntryGen(srcID)
		},
		func(viewID string, total int, gen uint64, scanning bool, progress float64, rulesGen uint64) {
			api.viewCoalescer.Set(viewID, ViewUpdatePayload{
				ViewID:   viewID,
				Total:    total,
				Gen:      gen,
				RulesGen: rulesGen,
				Scanning: scanning,
				Progress: progress,
			})
		},
	)

	api.viewManager.SetRulesGenFn(func(srcID string) uint64 {
		sto, err := sess.EntryStore(srcID)
		if err != nil {
			return 0
		}
		return sto.RulesGen()
	})

	sess.SetAdvanceCallback(func(sourceID string, from, to uint64) {
		api.viewManager.Advance(sourceID, from, to)
	})

	api.viewManager.AddHook(api.ruleEngine.Hook)

	return api
}

func (a *API) PickFile() (string, error) {
	path, err := a.app.Dialog.OpenFile().
		SetTitle("Log Dosyası Seç").
		AddFilter("Tüm Dosyalar", "*.*").
		AddFilter("Log Dosyaları", "*.log;*.txt").
		PromptForSingleSelection()

	if err != nil {
		return "", err
	}
	if path == "" {
		return "", fmt.Errorf("dosya seçilmedi")
	}
	return path, nil
}

func (a *API) OpenFile(path string) (ViewInfo, error) {
	if path == "" {
		return ViewInfo{}, fmt.Errorf("path is empty")
	}

	entry, err := a.session.StartTail(path, func() {
		a.app.Event.Emit(EventSourceRotated, SourceRotatedPayload{
			SrcID: path,
		})
	})
	if err != nil {
		return ViewInfo{}, err
	}

	return a.startSource(entry)
}

func (a *API) StartTail(path string) (ViewInfo, error) {
	if path == "" {
		return ViewInfo{}, fmt.Errorf("path is empty")
	}

	entry, err := a.session.StartTail(path, func() {
		a.app.Event.Emit(EventSourceRotated, SourceRotatedPayload{
			SrcID: path,
		})
	})
	if err != nil {
		return ViewInfo{}, err
	}

	return a.startSource(entry)
}

func (a *API) StartStdin() (ViewInfo, error) {
	entry, err := a.session.StartStdin()
	if err != nil {
		return ViewInfo{}, err
	}

	return a.startSource(entry)
}

func (a *API) startSource(entry *session.SessionEntry) (ViewInfo, error) {
	srcID := entry.Source.Info().ID

	fs, _ := entry.Source.(interface{ SegIndex() int })
	segIdx := -1
	if fs != nil {
		segIdx = fs.SegIndex()
	}
	if segIdx >= 0 {
		entry.Store.IndexFirstChunk(segIdx)
	}

	view, err := a.viewManager.CreatePassthrough(srcID)
	if err != nil {
		return ViewInfo{}, err
	}

	total := int(entry.Store.Count())
	gen := entry.Store.Gen()

	go func() {
		err := entry.Source.Run(entry.Ctx, entry.Store)
		if err != nil && entry.Ctx.Err() == nil {
			a.app.Event.Emit(EventSourceError, SourceErrorPayload{
				SrcID: srcID,
				Error: err.Error(),
			})
		}
	}()

	go a.monitorLive(entry, srcID)

	return ViewInfo{
		ViewID:   view.ID,
		Total:    total,
		Gen:      gen,
		Scanning: false,
		Progress: 1.0,
	}, nil
}

func (a *API) CreateView(sourceID string, filter string) (ViewInfo, error) {
	if filter == "" {
		view, err := a.viewManager.CreatePassthrough(sourceID)
		if err != nil {
			return ViewInfo{}, fmt.Errorf("create passthrough view: %w", err)
		}
		return ViewInfo{
			ViewID:   view.ID,
			Total:    view.Total(),
			Gen:      view.Gen(),
			Scanning: false,
			Progress: 1.0,
		}, nil
	}

	expr, err := query.Parse(filter)
	if err != nil {
		if pe, ok := err.(*query.ParseError); ok {
			return ViewInfo{}, fmt.Errorf("parse error|%s|%d", pe.Msg, pe.Pos)
		}
		return ViewInfo{}, fmt.Errorf("parse error: %w", err)
	}

	if expr == nil {
		view, err := a.viewManager.CreatePassthrough(sourceID)
		if err != nil {
			return ViewInfo{}, err
		}
		return ViewInfo{
			ViewID:   view.ID,
			Total:    view.Total(),
			Gen:      view.Gen(),
			Scanning: false,
			Progress: 1.0,
		}, nil
	}

	view, err := a.viewManager.CreateFilter(sourceID, expr)
	if err != nil {
		return ViewInfo{}, fmt.Errorf("create filter view: %w", err)
	}

	return ViewInfo{
		ViewID:   view.ID,
		Total:    0,
		Gen:      0,
		Scanning: true,
		Progress: 0,
	}, nil
}

func (a *API) DisposeView(viewID string) error {
	a.viewManager.Dispose(viewID)
	a.viewCoalescer.Drop(viewID)
	return nil
}

func (a *API) monitorLive(entry *session.SessionEntry, srcID string) {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	statsTicker := time.NewTicker(time.Second)
	defer statsTicker.Stop()

	var prevLines uint64
	var lastCount uint64
	var lastGen uint64

	for {
		select {
		case <-entry.Ctx.Done():
			a.viewCoalescer.Flush()
			a.statsCoalescer.Flush()
			return
		case <-ticker.C:
			count := entry.Store.Count()
			gen := entry.Store.Gen()
			if count != lastCount || gen != lastGen {
				lastCount, lastGen = count, gen
				a.viewManager.UpdatePassthrough(srcID, int(count), gen)
			}
		case <-statsTicker.C:
			count := entry.Store.Count()
			lps := float64(count-prevLines) / 1.0
			prevLines = count

			a.statsCoalescer.Set(srcID, SourceStatsPayload{
				SrcID:      srcID,
				LinesPS:    lps,
				BytesTotal: entry.Source.Info().Size,
			})
		}
	}
}

func (a *API) CloseSource(sourceID string) error {
	for _, viewID := range a.viewManager.DisposeAll(sourceID) {
		a.viewCoalescer.Drop(viewID)
	}
	a.statsCoalescer.Drop(sourceID)
	a.ruleHitCoalescer.Drop(sourceID)
	return a.session.CloseSource(sourceID)
}

func (a *API) GetRows(viewID string, start, count int) (RowBatch, error) {
	v := a.viewManager.View(viewID)
	if v == nil {
		return RowBatch{}, fmt.Errorf("view not found: %s", viewID)
	}

	srcID := v.SourceID
	sto, err := a.session.EntryStore(srcID)
	if err != nil {
		return RowBatch{}, err
	}

	if count <= 0 || count > maxPayloadRows {
		count = maxPayloadRows
	}
	if start < 0 {
		start = 0
	}

	if v.IsPassthrough() {
		total := sto.Count()
		if uint64(start) >= total {
			return RowBatch{Gen: sto.Gen(), Rows: nil}, nil
		}
		if uint64(start+count) > total {
			count = int(total) - start
		}
		rows := make([]Row, 0, count)
		for i := uint64(start); i < uint64(start+count); i++ {
			raw := sto.Line(i)
			meta, _ := sto.GetMeta(i)
			rows = append(rows, makeRow(uint32(i), raw, meta))
		}
		return RowBatch{Gen: sto.Gen(), RulesGen: sto.RulesGen(), Rows: rows}, nil
	}

	ids, _ := v.LineIDs(start, count)
	if len(ids) == 0 {
		return RowBatch{Gen: v.Gen(), Rows: nil}, nil
	}

	rows := make([]Row, 0, len(ids))
	for _, id := range ids {
		raw := sto.Line(uint64(id))
		meta, _ := sto.GetMeta(uint64(id))
		rows = append(rows, makeRow(id, raw, meta))
	}

	return RowBatch{Gen: v.Gen(), RulesGen: sto.RulesGen(), Rows: rows}, nil
}

const maxLineLength = 8 * 1024

func clipLine(raw []byte) string {
	if len(raw) > maxLineLength {
		return string(raw[:maxLineLength])
	}
	return string(raw)
}

func clipLineWithSGR(raw []byte) (text string, spans []parse.SGRSpan) {
	if len(raw) > maxLineLength {
		raw = raw[:maxLineLength]
	}
	return parse.ParseSGR(raw)
}

func makeRow(id uint32, raw []byte, meta parse.LineMeta) Row {
	text, sgr := clipLineWithSGR(raw)
	return Row{
		ID:    id,
		Text:  text,
		Level: meta.Level,
		TsMs:  meta.TsMs,
		Style: meta.Style,
		SGR:   sgr,
	}
}

func (a *API) SearchNext(viewID string, fromLine int, filter string) (SearchResult, error) {
	v := a.viewManager.View(viewID)
	if v == nil {
		return SearchResult{}, fmt.Errorf("view not found: %s", viewID)
	}

	srcID := v.SourceID
	sto, err := a.session.EntryStore(srcID)
	if err != nil {
		return SearchResult{}, err
	}

	filterLower := strings.ToLower(filter)
	if filterLower == "" {
		return SearchResult{}, fmt.Errorf("empty search filter")
	}

	total := int(sto.Count())
	if v.IsPassthrough() {
		return searchInStore(sto, total, fromLine, filterLower, true), nil
	}

	ids, isPass := v.LineIDs(0, total)
	if isPass || len(ids) == 0 {
		return searchInStore(sto, total, fromLine, filterLower, true), nil
	}
	return searchInIDs(sto, ids, fromLine, filterLower, true), nil
}

func (a *API) SearchPrev(viewID string, fromLine int, filter string) (SearchResult, error) {
	v := a.viewManager.View(viewID)
	if v == nil {
		return SearchResult{}, fmt.Errorf("view not found: %s", viewID)
	}

	srcID := v.SourceID
	sto, err := a.session.EntryStore(srcID)
	if err != nil {
		return SearchResult{}, err
	}

	filterLower := strings.ToLower(filter)
	if filterLower == "" {
		return SearchResult{}, fmt.Errorf("empty search filter")
	}

	total := int(sto.Count())
	if v.IsPassthrough() {
		return searchInStore(sto, total, fromLine, filterLower, false), nil
	}

	ids, isPass := v.LineIDs(0, total)
	if isPass || len(ids) == 0 {
		return searchInStore(sto, total, fromLine, filterLower, false), nil
	}
	return searchInIDs(sto, ids, fromLine, filterLower, false), nil
}

func searchInStore(sto *store.ChunkStore, total int, fromLine int, filterLower string, forward bool) SearchResult {
	if total == 0 {
		return SearchResult{}
	}

	if forward {
		for i := fromLine; i < fromLine+total; i++ {
			idx := i % total
			raw := sto.Line(uint64(idx))
			text := string(raw)
			if strings.Contains(strings.ToLower(text), filterLower) {
				wrapped := i >= total
				return SearchResult{Found: true, Line: idx, Row: idx, Wrapped: wrapped}
			}
		}
	} else {
		for i := fromLine; i > fromLine-total; i-- {
			idx := ((i % total) + total) % total
			raw := sto.Line(uint64(idx))
			text := string(raw)
			if strings.Contains(strings.ToLower(text), filterLower) {
				return SearchResult{Found: true, Line: idx, Row: idx, Wrapped: idx > fromLine}
			}
		}
	}
	return SearchResult{}
}

func searchInIDs(sto *store.ChunkStore, ids []uint32, fromLine int, filterLower string, forward bool) SearchResult {
	if len(ids) == 0 {
		return SearchResult{}
	}

	if forward {
		// First view row at or after fromLine; len(ids) wraps to row 0.
		startIdx := len(ids)
		for i, id := range ids {
			if int(id) >= fromLine {
				startIdx = i
				break
			}
		}
		for i := 0; i < len(ids); i++ {
			idx := (startIdx + i) % len(ids)
			id := ids[idx]
			raw := sto.Line(uint64(id))
			text := string(raw)
			if strings.Contains(strings.ToLower(text), filterLower) {
				return SearchResult{Found: true, Line: int(id), Row: idx, Wrapped: startIdx+i >= len(ids)}
			}
		}
	} else {
		// Last view row at or before fromLine; -1 wraps to the last row.
		startIdx := -1
		for i := len(ids) - 1; i >= 0; i-- {
			if int(ids[i]) <= fromLine {
				startIdx = i
				break
			}
		}
		for i := 0; i < len(ids); i++ {
			idx := (startIdx - i + len(ids)) % len(ids)
			id := ids[idx]
			raw := sto.Line(uint64(id))
			text := string(raw)
			if strings.Contains(strings.ToLower(text), filterLower) {
				return SearchResult{Found: true, Line: int(id), Row: idx, Wrapped: startIdx-i < 0}
			}
		}
	}
	return SearchResult{}
}

func (a *API) GetFullLine(viewID string, lineID uint32) (FullLineResult, error) {
	v := a.viewManager.View(viewID)
	if v == nil {
		return FullLineResult{}, fmt.Errorf("view not found: %s", viewID)
	}

	srcID := v.SourceID
	sto, err := a.session.EntryStore(srcID)
	if err != nil {
		return FullLineResult{}, err
	}

	raw := sto.Line(uint64(lineID))
	meta, _ := sto.GetMeta(uint64(lineID))
	truncated := len(raw) > maxLineLength
	text := string(raw)

	return FullLineResult{
		LineID:    lineID,
		Text:      text,
		Level:     meta.Level,
		TsMs:      meta.TsMs,
		Style:     meta.Style,
		Format:    meta.Format,
		Truncated: truncated,
	}, nil
}

func (a *API) ExportView(viewID string, path string, fromLine, toLine int) error {
	v := a.viewManager.View(viewID)
	if v == nil {
		return fmt.Errorf("view not found: %s", viewID)
	}

	srcID := v.SourceID
	sto, err := a.session.EntryStore(srcID)
	if err != nil {
		return err
	}

	total := int(sto.Count())
	if fromLine < 0 {
		fromLine = 0
	}
	if toLine > total || toLine <= 0 {
		toLine = total
	}
	if fromLine >= toLine {
		return fmt.Errorf("invalid range: %d-%d", fromLine, toLine)
	}

	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	defer f.Close()

	if v.IsPassthrough() {
		for i := uint64(fromLine); i < uint64(toLine); i++ {
			raw := sto.Line(i)
			f.Write(raw)
		}
		return nil
	}

	ids, isPass := v.LineIDs(0, total)
	if isPass || len(ids) == 0 {
		for i := uint64(fromLine); i < uint64(toLine); i++ {
			raw := sto.Line(i)
			f.Write(raw)
		}
		return nil
	}

	for _, id := range ids {
		if int(id) < fromLine {
			continue
		}
		if int(id) >= toLine {
			break
		}
		raw := sto.Line(uint64(id))
		f.Write(raw)
	}
	return nil
}

func (a *API) PickSaveFile() (string, error) {
	path, err := a.app.Dialog.SaveFile().
		SetFilename("export.log").
		AddFilter("Tüm Dosyalar", "*.*").
		AddFilter("Log Dosyaları", "*.log;*.txt").
		PromptForSingleSelection()

	if err != nil {
		return "", err
	}
	if path == "" {
		return "", fmt.Errorf("kaydetme iptal edildi")
	}
	return path, nil
}

func (a *API) SetRules(sourceID string, ruleSpecs []RuleSpec) error {
	sto, err := a.session.EntryStore(sourceID)
	if err != nil {
		return fmt.Errorf("store not found: %s", sourceID)
	}

	parsedRules := make([]*rules.Rule, 0, len(ruleSpecs))
	for _, spec := range ruleSpecs {
		expr, parseErr := query.Parse(spec.Filter)
		if parseErr != nil {
			return fmt.Errorf("rule %q parse error: %w", spec.ID, parseErr)
		}
		parsedRules = append(parsedRules, &rules.Rule{
			ID:      spec.ID,
			Expr:    expr,
			Style:   uint8(spec.Style),
			Notify:  spec.Notify,
			Enabled: spec.Enabled,
		})
	}

	a.ruleEngine.SetRules(sourceID, parsedRules)

	a.ruleEngine.RetroEval(sourceID, sto)
	sto.IncrementRulesGen()

	return nil
}

func (a *API) Shutdown() {
	a.viewCoalescer.Close()
	a.statsCoalescer.Close()
	a.ruleHitCoalescer.Close()
	a.session.Close()
}
