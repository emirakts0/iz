package rules

import (
	"iz/internal/parse"
	"iz/internal/query"
	"iz/internal/store"
)

type RuleHit struct {
	RuleID   string
	SourceID string
	LineNum  uint64
	Line     []byte
}

type Rule struct {
	ID      string
	Expr    query.FilterExpr
	Style   uint8
	Notify  bool
	Enabled bool
}

type RuleSet struct {
	rules []*Rule
}

func (rs *RuleSet) Match(line []byte, meta query.LineMeta, fields query.FieldAccessor) *Rule {
	for _, r := range rs.rules {
		if !r.Enabled {
			continue
		}
		if r.Expr.Match(line, meta, fields) {
			return r
		}
	}
	return nil
}

func (rs *RuleSet) Rules() []*Rule {
	return rs.rules
}

type EmitFunc func(sourceID string, hits []RuleHit)

type RuleEngine struct {
	rules     map[string]*RuleSet
	emitFn    EmitFunc
	jsonCodec parse.LineCodec
}

func New(emitFn EmitFunc) *RuleEngine {
	return &RuleEngine{
		rules:     make(map[string]*RuleSet),
		emitFn:    emitFn,
		jsonCodec: &parse.JSONCodec{},
	}
}

func (re *RuleEngine) SetRules(sourceID string, rules []*Rule) {
	rs := &RuleSet{rules: rules}
	re.rules[sourceID] = rs
}

func (re *RuleEngine) RetroEval(sourceID string, sto *store.ChunkStore) []RuleHit {
	rs := re.rules[sourceID]
	if rs == nil {
		return nil
	}
	total := sto.Count()
	return re.Advance(sourceID, 0, total, rs, sto)
}

func (re *RuleEngine) Hook(sourceID string, fromLine, toLine uint64, sto *store.ChunkStore) {
	rs, ok := re.rules[sourceID]
	if !ok {
		return
	}
	re.Advance(sourceID, fromLine, toLine, rs, sto)
}

func (re *RuleEngine) Advance(sourceID string, fromLine, toLine uint64, rs *RuleSet, sto *store.ChunkStore) []RuleHit {
	if rs == nil {
		rs = re.rules[sourceID]
	}
	if rs == nil {
		return nil
	}

	var hits []RuleHit
	fa := &ruleFieldAccessor{
		jsonCodec: re.jsonCodec,
	}

	for i := fromLine; i < toLine; i++ {
		raw := sto.Line(i)
		meta, _ := sto.GetMeta(i)
		fa.format = meta.Format

		r := rs.Match(raw, meta, fa)
		if r != nil {
			if r.Style != 0 {
				sto.SetStyle(i, r.Style)
			}
			if r.Notify {
				hits = append(hits, RuleHit{
					RuleID:   r.ID,
					SourceID: sourceID,
					LineNum:  i,
					Line:     raw,
				})
			}
		}
	}

	if len(hits) > 0 && re.emitFn != nil {
		re.emitFn(sourceID, hits)
	}

	return hits
}

type ruleFieldAccessor struct {
	jsonCodec parse.LineCodec
	format    uint8
}

func (fa *ruleFieldAccessor) Field(raw []byte, key string) ([]byte, bool) {
	if fa.format == parse.FormatJSON {
		return fa.jsonCodec.Field(raw, key)
	}
	return nil, false
}
