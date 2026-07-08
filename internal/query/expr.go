package query

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"time"

	"iz/internal/parse"
)

type LineMeta = parse.LineMeta
type FieldAccessor = parse.FieldAccessor
type FormatPlain = uint8

const FormatPlainNone = parse.FormatPlain
const FormatJSON = parse.FormatJSON
const LevelNone = parse.LevelNone

type FilterExpr interface {
	Match(line []byte, meta LineMeta, fields FieldAccessor) bool
}

type TextContains struct {
	Token   string
	TokenLC []byte
}

func (t *TextContains) Match(line []byte, _ LineMeta, _ FieldAccessor) bool {
	return containsFold(line, t.TokenLC)
}

type ExactPhrase struct {
	Phrase []byte
}

func (e *ExactPhrase) Match(line []byte, _ LineMeta, _ FieldAccessor) bool {
	return bytes.Contains(line, e.Phrase)
}

type RegexExpr struct {
	Compiled *regexp.Regexp
	Pattern  string
}

func (r *RegexExpr) Match(line []byte, _ LineMeta, _ FieldAccessor) bool {
	return r.Compiled.Match(line)
}

type NotExpr struct {
	Inner FilterExpr
}

func (n *NotExpr) Match(line []byte, meta LineMeta, fields FieldAccessor) bool {
	return !n.Inner.Match(line, meta, fields)
}

type AndExpr struct {
	Parts []FilterExpr
}

func (a *AndExpr) Match(line []byte, meta LineMeta, fields FieldAccessor) bool {
	for _, p := range a.Parts {
		if !p.Match(line, meta, fields) {
			return false
		}
	}
	return true
}

type OrExpr struct {
	Left, Right FilterExpr
}

func (o *OrExpr) Match(line []byte, meta LineMeta, fields FieldAccessor) bool {
	return o.Left.Match(line, meta, fields) || o.Right.Match(line, meta, fields)
}

type LevelAtLeast struct {
	Level uint8
}

func (l *LevelAtLeast) Match(_ []byte, meta LineMeta, _ FieldAccessor) bool {
	return meta.Level >= l.Level
}

type FieldEq struct {
	Key, Value string
}

func (f *FieldEq) Match(line []byte, _ LineMeta, fields FieldAccessor) bool {
	if fields == nil {
		return false
	}
	val, ok := fields.Field(line, f.Key)
	return ok && string(val) == f.Value
}

type FieldContains struct {
	Key, Value string
}

func (f *FieldContains) Match(line []byte, _ LineMeta, fields FieldAccessor) bool {
	if fields == nil {
		return false
	}
	val, ok := fields.Field(line, f.Key)
	return ok && containsFold(val, bytes.ToLower([]byte(f.Value)))
}

type TimeRange struct {
	Op    string
	Value string
	TsMs  int64
}

func (t *TimeRange) Match(_ []byte, meta LineMeta, _ FieldAccessor) bool {
	if meta.TsMs == 0 {
		return false
	}
	switch t.Op {
	case ">=":
		return meta.TsMs >= t.TsMs
	case ">":
		return meta.TsMs > t.TsMs
	case "<=":
		return meta.TsMs <= t.TsMs
	case "<":
		return meta.TsMs < t.TsMs
	default:
		return false
	}
}

func Parse(s string) (FilterExpr, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	p := &parser{input: s}
	p.advance()
	expr, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.tok != tokEOF {
		return nil, &ParseError{Msg: fmt.Sprintf("unexpected token: %q", p.tokValue), Pos: p.tokPos}
	}
	return expr, nil
}

type ParseError struct {
	Msg string
	Pos int
}

func (e *ParseError) Error() string {
	if e.Pos >= 0 {
		return fmt.Sprintf("%s (pos %d)", e.Msg, e.Pos)
	}
	return e.Msg
}

type tokenType int

const (
	tokEOF tokenType = iota
	tokText
	tokQuoted
	tokRegex
	tokOr
	tokMinus
	tokLParen
	tokRParen
)

type parser struct {
	input    string
	pos      int
	tok      tokenType
	tokPos   int
	tokValue string
}

var fieldExprRe = regexp.MustCompile(`^([a-zA-Z_][a-zA-Z0-9_.]*)\s*((?:>=|<=|!=|==|~|>|<|=))\s*(.+)$`)

func (p *parser) advance() {
	for p.pos < len(p.input) {
		ch := p.input[p.pos]
		if ch != ' ' && ch != '\t' {
			break
		}
		p.pos++
	}
	if p.pos >= len(p.input) {
		p.tok = tokEOF
		p.tokPos = len(p.input)
		return
	}

	tokStart := p.pos
	ch := p.input[p.pos]

	switch ch {
	case '(':
		p.pos++
		p.tok = tokLParen
		p.tokPos = tokStart
	case ')':
		p.pos++
		p.tok = tokRParen
		p.tokPos = tokStart
	case '-':
		p.pos++
		p.tok = tokMinus
		p.tokPos = tokStart
	case '"':
		p.pos++
		end := strings.IndexByte(p.input[p.pos:], '"')
		if end < 0 {
			p.tok = tokEOF
			p.tokPos = tokStart
			p.tokValue = ""
			return
		}
		p.tok = tokQuoted
		p.tokPos = tokStart
		p.tokValue = p.input[p.pos : p.pos+end]
		p.pos += end + 1
	case '/':
		p.pos++
		end := strings.IndexByte(p.input[p.pos:], '/')
		if end < 0 {
			end = len(p.input[p.pos:])
		}
		p.tok = tokRegex
		p.tokPos = tokStart
		p.tokValue = p.input[p.pos : p.pos+end]
		p.pos += end + 1
	default:
		p.pos++
		for p.pos < len(p.input) {
			c := p.input[p.pos]
			if c == ' ' || c == '\t' || c == '(' || c == ')' || c == '"' || c == '/' {
				break
			}
			p.pos++
		}
		val := p.input[tokStart:p.pos]
		if strings.EqualFold(val, "OR") {
			p.tok = tokOr
			p.tokPos = tokStart
		} else {
			p.tok = tokText
			p.tokPos = tokStart
			p.tokValue = val
		}
	}
}

func (p *parser) parseOr() (FilterExpr, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	if left == nil {
		return nil, nil
	}
	for p.tok == tokOr {
		orPos := p.tokPos
		p.advance()
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		if right == nil {
			return nil, &ParseError{Msg: "expected expression after OR", Pos: orPos}
		}
		left = &OrExpr{Left: left, Right: right}
	}
	return left, nil
}

func (p *parser) parseAnd() (FilterExpr, error) {
	var parts []FilterExpr
	for {
		switch p.tok {
		case tokText, tokQuoted, tokRegex, tokLParen, tokMinus:
			expr, err := p.parseNot()
			if err != nil {
				return nil, err
			}
			if expr != nil {
				parts = append(parts, expr)
			}
		default:
			if len(parts) == 0 {
				return nil, nil
			}
			if len(parts) == 1 {
				return parts[0], nil
			}
			return reorderAndParts(parts), nil
		}
	}
}

func reorderAndParts(parts []FilterExpr) FilterExpr {
	if len(parts) <= 1 {
		if len(parts) == 1 {
			return parts[0]
		}
		return nil
	}

	metaParts := make([]FilterExpr, 0, len(parts))
	scanParts := make([]FilterExpr, 0, len(parts))
	heavyParts := make([]FilterExpr, 0, len(parts))

	for _, p := range parts {
		switch p.(type) {
		case *LevelAtLeast, *TimeRange:
			metaParts = append(metaParts, p)
		case *TextContains, *ExactPhrase:
			scanParts = append(scanParts, p)
		default:
			heavyParts = append(heavyParts, p)
		}
	}

	reordered := make([]FilterExpr, 0, len(parts))
	reordered = append(reordered, metaParts...)
	reordered = append(reordered, scanParts...)
	reordered = append(reordered, heavyParts...)

	if len(reordered) == 1 {
		return reordered[0]
	}
	return &AndExpr{Parts: reordered}
}

func (p *parser) parseNot() (FilterExpr, error) {
	negated := false
	for p.tok == tokMinus {
		negated = !negated
		p.advance()
	}
	expr, err := p.parseAtom()
	if err != nil {
		return nil, err
	}
	if expr == nil {
		if negated {
			return nil, &ParseError{Msg: "expected a term after '-'", Pos: p.tokPos}
		}
		return nil, nil
	}
	if negated {
		return &NotExpr{Inner: expr}, nil
	}
	return expr, nil
}

func (p *parser) parseAtom() (FilterExpr, error) {
	switch p.tok {
	case tokLParen:
		lparenPos := p.tokPos
		p.advance()
		inner, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if p.tok != tokRParen {
			return nil, &ParseError{Msg: "expected ')'", Pos: lparenPos}
		}
		p.advance()
		return inner, nil
	case tokText:
		return p.parseText()
	case tokQuoted:
		val := p.tokValue
		p.advance()
		return &ExactPhrase{Phrase: []byte(val)}, nil
	case tokRegex:
		return p.parseRegex()
	default:
		return nil, nil
	}
}

func (p *parser) parseText() (FilterExpr, error) {
	text := p.tokValue
	pos := p.tokPos

	if m := fieldExprRe.FindStringSubmatch(text); m != nil {
		op := m[2]
		key := m[1]
		val := strings.TrimSpace(m[3])
		p.advance()

		if strings.EqualFold(key, "level") && (op == ">=" || op == ">" || op == "<=" || op == "<" || op == "==" || op == "!=") {
			lvl := parse.ParseLevel(val)
			if lvl == LevelNone {
				return nil, &ParseError{Msg: fmt.Sprintf("unknown level: %q", val), Pos: pos}
			}
			if op == ">=" || op == ">" {
				threshold := lvl
				if op == ">" {
					threshold = lvl + 1
				}
				return &LevelAtLeast{Level: threshold}, nil
			}
			if op == "<=" || op == "<" {
				return &NotExpr{Inner: &LevelAtLeast{Level: lvl + 1}}, nil
			}
			return nil, &ParseError{Msg: fmt.Sprintf("level filter: %s not supported for non-JSON logs", op), Pos: pos}
		}

		if strings.EqualFold(key, "ts") || strings.EqualFold(key, "time") || strings.EqualFold(key, "timestamp") {
			tsMs := parseTimeRange(val)
			if tsMs == 0 && val != "" {
				return nil, &ParseError{Msg: fmt.Sprintf("invalid time range: %q", val), Pos: pos}
			}
			return &TimeRange{Op: op, Value: val, TsMs: tsMs}, nil
		}

		if op == "=" || op == "==" {
			return &FieldEq{Key: key, Value: val}, nil
		}
		if op == "!=" {
			return &NotExpr{Inner: &FieldEq{Key: key, Value: val}}, nil
		}
		if op == "~" {
			return &FieldContains{Key: key, Value: val}, nil
		}

		return nil, &ParseError{Msg: fmt.Sprintf("unsupported operator %q for field %q", op, key), Pos: pos}
	}

	p.advance()
	return &TextContains{
		Token:   text,
		TokenLC: bytes.ToLower([]byte(text)),
	}, nil
}

func (p *parser) parseRegex() (FilterExpr, error) {
	pattern := p.tokValue
	pos := p.tokPos
	if pattern == "" {
		p.advance()
		return nil, &ParseError{Msg: "empty regex pattern", Pos: pos}
	}
	compiled, err := regexp.Compile(pattern)
	if err != nil {
		p.advance()
		return nil, &ParseError{Msg: fmt.Sprintf("invalid regex: %s", stripRegexError(err.Error())), Pos: pos}
	}
	p.advance()
	return &RegexExpr{Compiled: compiled, Pattern: pattern}, nil
}

func containsFold(b, sub []byte) bool {
	if len(sub) == 0 {
		return true
	}
	if len(b) < len(sub) {
		return false
	}
	first := toLower(sub[0])
	limit := len(b) - len(sub) + 1
	for i := 0; i < limit; i++ {
		if toLower(b[i]) == first {
			match := true
			for j := 1; j < len(sub); j++ {
				if toLower(b[i+j]) != toLower(sub[j]) {
					match = false
					break
				}
			}
			if match {
				return true
			}
		}
	}
	return false
}

func toLower(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + 32
	}
	return b
}

func stripRegexError(msg string) string {
	msg = strings.TrimPrefix(msg, "error parsing regexp: ")
	msg = strings.TrimPrefix(msg, "regexp.Compile: ")
	return msg
}

func parseTimeRange(val string) int64 {
	val = strings.TrimSpace(val)
	if val == "" {
		return 0
	}
	t, err := time.Parse(time.RFC3339Nano, val)
	if err == nil {
		return t.UnixMilli()
	}
	t, err = time.Parse(time.RFC3339, val)
	if err == nil {
		return t.UnixMilli()
	}
	t, err = time.Parse("2006-01-02T15:04:05", val)
	if err == nil {
		return t.UnixMilli()
	}
	t, err = time.Parse("2006-01-02 15:04:05", val)
	if err == nil {
		return t.UnixMilli()
	}
	t, err = time.Parse("2006-01-02", val)
	if err == nil {
		return t.UnixMilli()
	}
	return 0
}
