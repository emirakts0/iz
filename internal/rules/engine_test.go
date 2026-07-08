package rules

import (
	"testing"

	"iz/internal/parse"
	"iz/internal/query"
	"iz/internal/store"
)

func createTestStore(t *testing.T) *store.ChunkStore {
	t.Helper()
	cs := store.New()
	cs.Append([]byte("INFO: something happened\n"))
	cs.Append([]byte("ERROR: connection refused\n"))
	cs.Append([]byte("DEBUG: processing request\n"))
	cs.Append([]byte(`{"level":"error","msg":"critical failure"}` + "\n"))
	cs.Append([]byte(`{"level":"info","msg":"all good"}` + "\n"))
	return cs
}

func TestRuleSetFirstMatchWins(t *testing.T) {
	errExpr, _ := query.Parse("ERROR")
	warnExpr, _ := query.Parse("WARN")

	rs := &RuleSet{
		rules: []*Rule{
			{ID: "r1", Expr: errExpr, Style: 1, Enabled: true},
			{ID: "r2", Expr: warnExpr, Style: 2, Enabled: true},
		},
	}

	line := []byte("ERROR: something")
	meta := parse.LineMeta{}
	r := rs.Match(line, meta, nil)
	if r == nil {
		t.Fatal("expected match")
	}
	if r.Style != 1 {
		t.Errorf("first match should have style 1, got %d", r.Style)
	}
}

func TestRuleSetDisabled(t *testing.T) {
	errExpr, _ := query.Parse("ERROR")

	rs := &RuleSet{
		rules: []*Rule{
			{ID: "r1", Expr: errExpr, Style: 1, Enabled: false},
		},
	}

	line := []byte("ERROR: something")
	r := rs.Match(line, parse.LineMeta{}, nil)
	if r != nil {
		t.Error("disabled rule should not match")
	}
}

func TestRuleEngineAdvance(t *testing.T) {
	cs := createTestStore(t)
	expr, _ := query.Parse("ERROR")
	re := New(nil)
	re.SetRules("test", []*Rule{
		{ID: "err", Expr: expr, Style: 1, Enabled: true},
	})

	hits := re.Advance("test", 0, cs.Count(), nil, cs)
	if len(hits) > 0 {
		t.Errorf("expected 0 hits (notify=false), got %d", len(hits))
	}

	meta, _ := cs.GetMeta(1)
	if meta.Style != 1 {
		t.Errorf("line 1 should have style 1, got %d", meta.Style)
	}

	meta, _ = cs.GetMeta(0)
	if meta.Style != 0 {
		t.Errorf("line 0 should have style 0, got %d", meta.Style)
	}
}

func TestRuleEngineNotifyHits(t *testing.T) {
	cs := createTestStore(t)
	expr, _ := query.Parse("ERROR")

	var hits []RuleHit
	re := New(func(sourceID string, h []RuleHit) {
		hits = append(hits, h...)
	})
	re.SetRules("test", []*Rule{
		{ID: "err", Expr: expr, Style: 1, Notify: true, Enabled: true},
	})

	re.Advance("test", 0, cs.Count(), nil, cs)

	if len(hits) != 2 {
		t.Errorf("expected 2 notify hits (text + json ERROR), got %d", len(hits))
	}
}

func TestRuleEngineHook(t *testing.T) {
	cs := createTestStore(t)

	var hookCalled bool
	re := New(func(sourceID string, h []RuleHit) {
		hookCalled = true
	})
	expr, _ := query.Parse("nonexistent_pattern_zxcvb")
	re.SetRules("test", []*Rule{
		{ID: "err", Expr: expr, Style: 1, Notify: true, Enabled: true},
	})

	re.Hook("test", 0, 1, cs)
	if hookCalled {
		t.Error("hook with non-matching expr should not fire notify")
	}
}

func TestRuleEngineRetroEval(t *testing.T) {
	cs := createTestStore(t)
	expr, _ := query.Parse("error")

	re := New(nil)
	re.SetRules("test", []*Rule{
		{ID: "err", Expr: expr, Style: 1, Enabled: true},
	})

	hits := re.RetroEval("test", cs)
	if len(hits) > 0 {
		t.Errorf("expected 0 hits (notify=false), got %d", len(hits))
	}

	meta, _ := cs.GetMeta(1)
	if meta.Style != 1 {
		t.Errorf("line 1 should have style 1, got %d", meta.Style)
	}

	meta, _ = cs.GetMeta(3)
	if meta.Style != 1 {
		t.Errorf("json line 3 should have style 1, got %d", meta.Style)
	}
}

func TestRuleSetJSONvsPlainSameBehavior(t *testing.T) {
	cs := createTestStore(t)
	expr, _ := query.Parse("error")

	re := New(nil)
	re.SetRules("test", []*Rule{
		{ID: "err", Expr: expr, Style: 1, Enabled: true},
	})

	re.RetroEval("test", cs)

	meta1, _ := cs.GetMeta(1)
	meta4, _ := cs.GetMeta(3)

	if meta1.Style != 1 {
		t.Error("plaintext ERROR line should have style")
	}
	if meta4.Style != 1 {
		t.Error("JSON error line should have style")
	}
}

func TestRuleFieldFilter(t *testing.T) {
	cs := store.New()
	cs.Append([]byte(`{"level":"error","service":"api","msg":"fail"}` + "\n"))
	cs.Append([]byte(`{"level":"error","service":"worker","msg":"fail"}` + "\n"))

	expr, _ := query.Parse("service=api")
	re := New(nil)
	re.SetRules("test", []*Rule{
		{ID: "svc", Expr: expr, Style: 1, Enabled: true},
	})

	re.RetroEval("test", cs)

	meta0, _ := cs.GetMeta(0)
	meta1, _ := cs.GetMeta(1)

	if meta0.Style != 1 {
		t.Error("api line should match")
	}
	if meta1.Style != 0 {
		t.Error("worker line should not match")
	}
}

func TestRuleLevelFilter(t *testing.T) {
	cs := store.New()
	cs.Append([]byte(`{"level":"error","msg":"fail"}` + "\n"))
	cs.Append([]byte(`{"level":"info","msg":"ok"}` + "\n"))

	expr, _ := query.Parse("level>=warn")
	re := New(nil)
	re.SetRules("test", []*Rule{
		{ID: "lvl", Expr: expr, Style: 1, Enabled: true},
	})

	re.RetroEval("test", cs)

	meta0, _ := cs.GetMeta(0)
	meta1, _ := cs.GetMeta(1)

	if meta0.Style != 1 {
		t.Error("error line should match")
	}
	if meta1.Style != 0 {
		t.Error("info line should not match")
	}
}
