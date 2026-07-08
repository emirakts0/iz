package query

import (
	"regexp"
	"testing"
)

func TestParseEmpty(t *testing.T) {
	expr, err := Parse("")
	if err != nil {
		t.Fatal(err)
	}
	if expr != nil {
		t.Error("expected nil for empty input")
	}
	expr, err = Parse("  ")
	if err != nil {
		t.Fatal(err)
	}
	if expr != nil {
		t.Error("expected nil for whitespace input")
	}
}

func TestParseTextContains(t *testing.T) {
	expr, err := Parse("error")
	if err != nil {
		t.Fatal(err)
	}
	tc, ok := expr.(*TextContains)
	if !ok {
		t.Fatalf("expected TextContains, got %T", expr)
	}
	if tc.Token != "error" {
		t.Errorf("Token: %q", tc.Token)
	}
}

func TestParseAnd(t *testing.T) {
	expr, err := Parse("error warn")
	if err != nil {
		t.Fatal(err)
	}
	and, ok := expr.(*AndExpr)
	if !ok {
		t.Fatalf("expected AndExpr, got %T", expr)
	}
	if len(and.Parts) != 2 {
		t.Fatalf("expected 2 parts, got %d", len(and.Parts))
	}
	tc1 := and.Parts[0].(*TextContains)
	if tc1.Token != "error" {
		t.Errorf("part0: %q", tc1.Token)
	}
	tc2 := and.Parts[1].(*TextContains)
	if tc2.Token != "warn" {
		t.Errorf("part1: %q", tc2.Token)
	}
}

func TestParseOr(t *testing.T) {
	expr, err := Parse("error OR warn")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := expr.(*OrExpr); !ok {
		t.Fatalf("expected OrExpr, got %T", expr)
	}
}

func TestParseOrCaseInsensitive(t *testing.T) {
	for _, s := range []string{"a or b", "a Or b", "a oR b"} {
		expr, err := Parse(s)
		if err != nil {
			t.Fatalf("Parse(%q): %v", s, err)
		}
		if _, ok := expr.(*OrExpr); !ok {
			t.Fatalf("Parse(%q): expected OrExpr, got %T", s, expr)
		}
	}
}

func TestParseNot(t *testing.T) {
	expr, err := Parse("-error")
	if err != nil {
		t.Fatal(err)
	}
	not, ok := expr.(*NotExpr)
	if !ok {
		t.Fatalf("expected NotExpr, got %T", expr)
	}
	tc := not.Inner.(*TextContains)
	if tc.Token != "error" {
		t.Errorf("inner: %q", tc.Token)
	}
}

func TestParseNotWithSpace(t *testing.T) {
	expr, err := Parse("- error")
	if err != nil {
		t.Fatal(err)
	}
	not, ok := expr.(*NotExpr)
	if !ok {
		t.Fatalf("expected NotExpr, got %T", expr)
	}
	tc := not.Inner.(*TextContains)
	if tc.Token != "error" {
		t.Errorf("inner: %q", tc.Token)
	}
}

func TestParseDoubleNotCancels(t *testing.T) {
	expr, err := Parse("--error")
	if err != nil {
		t.Fatal(err)
	}
	tc, ok := expr.(*TextContains)
	if !ok {
		t.Fatalf("expected TextContains (double NOT cancels), got %T", expr)
	}
	if tc.Token != "error" {
		t.Errorf("Token: %q", tc.Token)
	}
}

func TestParseTripleNot(t *testing.T) {
	expr, err := Parse("---error")
	if err != nil {
		t.Fatal(err)
	}
	not1, ok := expr.(*NotExpr)
	if !ok {
		t.Fatalf("expected NotExpr, got %T", expr)
	}
	tc, ok := not1.Inner.(*TextContains)
	if !ok {
		t.Fatalf("expected TextContains as inner, got %T", not1.Inner)
	}
	if tc.Token != "error" {
		t.Errorf("Token: %q", tc.Token)
	}
}

func TestParseNotWithOr(t *testing.T) {
	expr, err := Parse("error OR -warn")
	if err != nil {
		t.Fatal(err)
	}
	or := expr.(*OrExpr)
	_ = or.Left.(*TextContains)
	_ = or.Right.(*NotExpr).Inner.(*TextContains)
}

func TestParseExactPhrase(t *testing.T) {
	expr, err := Parse(`"exact phrase"`)
	if err != nil {
		t.Fatal(err)
	}
	ep, ok := expr.(*ExactPhrase)
	if !ok {
		t.Fatalf("expected ExactPhrase, got %T", expr)
	}
	if string(ep.Phrase) != "exact phrase" {
		t.Errorf("Phrase: %q", ep.Phrase)
	}
}

func TestParseRegex(t *testing.T) {
	expr, err := Parse(`/err.*/`)
	if err != nil {
		t.Fatal(err)
	}
	re, ok := expr.(*RegexExpr)
	if !ok {
		t.Fatalf("expected RegexExpr, got %T", expr)
	}
	if re.Pattern != "err.*" {
		t.Errorf("Pattern: %q", re.Pattern)
	}
}

func TestParseRegexInvalid(t *testing.T) {
	_, err := Parse(`/[invalid/`)
	if err == nil {
		t.Fatal("expected error for invalid regex")
	}
}

func TestParseRegexBroken(t *testing.T) {
	_, err := Parse(`/[bad(`)
	if err == nil {
		t.Fatal("expected error for broken regex")
	}
	pe := err.(*ParseError)
	if pe.Pos < 0 {
		t.Error("expected position in error")
	}
}

func TestParseParens(t *testing.T) {
	expr, err := Parse("(error warn)")
	if err != nil {
		t.Fatal(err)
	}
	and, ok := expr.(*AndExpr)
	if !ok {
		t.Fatalf("expected AndExpr, got %T", expr)
	}
	if len(and.Parts) != 2 {
		t.Fatalf("expected 2 parts, got %d", len(and.Parts))
	}
}

func TestParseParensWithOr(t *testing.T) {
	expr, err := Parse("error (warn OR info)")
	if err != nil {
		t.Fatal(err)
	}
	and := expr.(*AndExpr)
	if len(and.Parts) != 2 {
		t.Fatalf("expected 2 parts, got %d", len(and.Parts))
	}
	_ = and.Parts[0].(*TextContains)
	_ = and.Parts[1].(*OrExpr)
}

func TestParseNestedParens(t *testing.T) {
	expr, err := Parse("((error))")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := expr.(*TextContains); !ok {
		t.Fatalf("expected TextContains, got %T", expr)
	}
}

func TestParseComplexQuery(t *testing.T) {
	expr, err := Parse(`error -"timeout" /conn.*refused/ (warn OR info)`)
	if err != nil {
		t.Fatal(err)
	}
	and := expr.(*AndExpr)
	if len(and.Parts) != 4 {
		t.Fatalf("expected 4 parts, got %d", len(and.Parts))
	}
}

func TestParseLevelAtLeast(t *testing.T) {
	r, err := Parse("level>=warn")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	la, ok := r.(*LevelAtLeast)
	if !ok {
		t.Fatalf("expected LevelAtLeast, got %T", r)
	}
	if la.Level != 4 {
		t.Errorf("expected LevelWarn (4), got %d", la.Level)
	}

	r, err = Parse("level=info")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	fe, ok := r.(*FieldEq)
	if !ok {
		t.Fatalf("expected FieldEq, got %T", r)
	}
	if fe.Key != "level" || fe.Value != "info" {
		t.Errorf("got key=%s val=%s", fe.Key, fe.Value)
	}
}

func TestParseFieldEq(t *testing.T) {
	r, err := Parse("service=auth")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	fe, ok := r.(*FieldEq)
	if !ok {
		t.Fatalf("expected FieldEq, got %T", r)
	}
	if fe.Key != "service" || fe.Value != "auth" {
		t.Errorf("got key=%s val=%s, want service=auth", fe.Key, fe.Value)
	}

	r, err = Parse("service!=guest")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	not, ok := r.(*NotExpr)
	if !ok {
		t.Fatalf("expected NotExpr, got %T", r)
	}
	fe2, ok := not.Inner.(*FieldEq)
	if !ok {
		t.Fatalf("expected FieldEq inside Not, got %T", not.Inner)
	}
	if fe2.Key != "service" || fe2.Value != "guest" {
		t.Errorf("got key=%s val=%s", fe2.Key, fe2.Value)
	}
}

func TestParseFieldContains(t *testing.T) {
	r, err := Parse("msg~error")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	fc, ok := r.(*FieldContains)
	if !ok {
		t.Fatalf("expected FieldContains, got %T", r)
	}
	if fc.Key != "msg" || fc.Value != "error" {
		t.Errorf("got key=%s val=%s, want msg~error", fc.Key, fc.Value)
	}
}

func TestParseTimeRange(t *testing.T) {
	r, err := Parse("ts>=2026-07-01T10:00:00Z")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tr, ok := r.(*TimeRange)
	if !ok {
		t.Fatalf("expected TimeRange, got %T", r)
	}
	if tr.Op != ">=" {
		t.Errorf("got op %q", tr.Op)
	}
	if tr.TsMs == 0 {
		t.Error("expected non-zero timestamp")
	}
}

func TestParseAndReordered(t *testing.T) {
	r, err := Parse("error level>=warn timeout")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	and, ok := r.(*AndExpr)
	if !ok {
		t.Fatalf("expected AndExpr, got %T", r)
	}
	if len(and.Parts) != 3 {
		t.Fatalf("expected 3 parts, got %d", len(and.Parts))
	}
	_, ok = and.Parts[0].(*LevelAtLeast)
	if !ok {
		t.Errorf("LevelAtLeast should be first (cheapest), got %T", and.Parts[0])
	}
}

func TestParseUnclosedParen(t *testing.T) {
	_, err := Parse("(error")
	if err == nil {
		t.Fatal("expected error for unclosed paren")
	}
}

func TestParseOrAsTerm(t *testing.T) {
	_, err := Parse("or")
	if err == nil {
		t.Fatal("expected error for OR as term")
	}
}

func TestParseDanglingOr(t *testing.T) {
	_, err := Parse("error OR")
	if err == nil {
		t.Fatal("expected error for dangling OR")
	}
}

func TestParseDanglingMinus(t *testing.T) {
	_, err := Parse("-")
	if err == nil {
		t.Fatal("expected error for dangling minus")
	}
}

func TestParseMixedAndOr(t *testing.T) {
	expr, err := Parse("error warn OR info debug")
	if err != nil {
		t.Fatal(err)
	}
	or := expr.(*OrExpr)
	and1 := or.Left.(*AndExpr)
	if len(and1.Parts) != 2 {
		t.Fatalf("left AndExpr: expected 2 parts, got %d", len(and1.Parts))
	}
	and2 := or.Right.(*AndExpr)
	if len(and2.Parts) != 2 {
		t.Fatalf("right AndExpr: expected 2 parts, got %d", len(and2.Parts))
	}
}

func TestMatchTextContainsCaseInsensitive(t *testing.T) {
	tc := &TextContains{Token: "Error", TokenLC: []byte("error")}
	if !tc.Match([]byte("ERROR: something"), LineMeta{}, nil) {
		t.Error("should match case-insensitive")
	}
	if !tc.Match([]byte("an error occurred"), LineMeta{}, nil) {
		t.Error("should match")
	}
	if tc.Match([]byte("no match"), LineMeta{}, nil) {
		t.Error("should not match")
	}
}

func TestMatchExactPhrase(t *testing.T) {
	ep := &ExactPhrase{Phrase: []byte("exact phrase")}
	if !ep.Match([]byte("an exact phrase here"), LineMeta{}, nil) {
		t.Error("should match")
	}
	if ep.Match([]byte("Exact Phrase"), LineMeta{}, nil) {
		t.Error("should not match case-different")
	}
}

func TestMatchRegex(t *testing.T) {
	re := &RegexExpr{Compiled: regexp.MustCompile(`err.*`)}
	if !re.Match([]byte("error: failed"), LineMeta{}, nil) {
		t.Error("should match")
	}
	if re.Match([]byte("no match"), LineMeta{}, nil) {
		t.Error("should not match")
	}
}

func TestMatchNot(t *testing.T) {
	not := &NotExpr{Inner: &TextContains{Token: "error", TokenLC: []byte("error")}}
	if not.Match([]byte("error"), LineMeta{}, nil) {
		t.Error("NOT should not match")
	}
	if !not.Match([]byte("warn"), LineMeta{}, nil) {
		t.Error("NOT should match non-matching")
	}
}

func TestMatchAnd(t *testing.T) {
	and := &AndExpr{Parts: []FilterExpr{
		&TextContains{Token: "error", TokenLC: []byte("error")},
		&TextContains{Token: "timeout", TokenLC: []byte("timeout")},
	}}
	if !and.Match([]byte("error timeout"), LineMeta{}, nil) {
		t.Error("AND should match")
	}
	if and.Match([]byte("error only"), LineMeta{}, nil) {
		t.Error("AND should not match partial")
	}
}

func TestMatchOr(t *testing.T) {
	or := &OrExpr{
		Left:  &TextContains{Token: "error", TokenLC: []byte("error")},
		Right: &TextContains{Token: "warn", TokenLC: []byte("warn")},
	}
	if !or.Match([]byte("error"), LineMeta{}, nil) {
		t.Error("OR should match left")
	}
	if !or.Match([]byte("warn"), LineMeta{}, nil) {
		t.Error("OR should match right")
	}
	if or.Match([]byte("info"), LineMeta{}, nil) {
		t.Error("OR should not match neither")
	}
}

func TestMatchAllocationFree(t *testing.T) {
	tc := &TextContains{Token: "test", TokenLC: []byte("test")}
	line := []byte("this is a test line")
	result := testing.AllocsPerRun(10000, func() {
		tc.Match(line, LineMeta{}, nil)
	})
	if result > 0 {
		t.Errorf("TextContains.Match allocated %f allocs/op, expected 0", result)
	}
}
