package parse

import (
	"testing"
)

func TestParseSGRNoANSI(t *testing.T) {
	text, spans := ParseSGR([]byte("plain text"))
	if text != "plain text" {
		t.Errorf("expected 'plain text', got %q", text)
	}
	if len(spans) != 0 {
		t.Errorf("expected 0 spans, got %d", len(spans))
	}
}

func TestParseSGRRedForeground(t *testing.T) {
	text, spans := ParseSGR([]byte("\x1b[31mERROR\x1b[0m something"))
	if text != "ERROR something" {
		t.Errorf("expected 'ERROR something', got %q", text)
	}
	if len(spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(spans))
	}
	if spans[0].FG != "#aa0000" {
		t.Errorf("expected red, got %s", spans[0].FG)
	}
	if spans[0].Start != 0 || spans[0].End != 5 {
		t.Errorf("expected span [0,5), got [%d,%d)", spans[0].Start, spans[0].End)
	}
}

func TestParseSGRBoldAndColor(t *testing.T) {
	text, spans := ParseSGR([]byte("\x1b[1;33mWARN\x1b[0m"))
	if text != "WARN" {
		t.Errorf("expected 'WARN', got %q", text)
	}
	if len(spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(spans))
	}
	if !spans[0].Bold {
		t.Error("expected bold")
	}
	if spans[0].FG != "#aa5500" {
		t.Errorf("expected yellow, got %s", spans[0].FG)
	}
}

func TestParseSGRMultipleSpans(t *testing.T) {
	text, spans := ParseSGR([]byte("\x1b[31merror\x1b[0m and \x1b[32mok\x1b[0m"))
	if text != "error and ok" {
		t.Errorf("got %q", text)
	}
	if len(spans) != 2 {
		t.Fatalf("expected 2 spans, got %d", len(spans))
	}
}

func TestParseSGR256Color(t *testing.T) {
	text, spans := ParseSGR([]byte("\x1b[38;5;196mred256\x1b[0m"))
	if text != "red256" {
		t.Errorf("got %q", text)
	}
	if len(spans) != 1 || spans[0].FG == "" {
		t.Error("expected 256-color fg")
	}
}

func TestParseSGRBackground256(t *testing.T) {
	text, spans := ParseSGR([]byte("\x1b[48;5;21mbg\x1b[0m"))
	if text != "bg" {
		t.Errorf("got %q", text)
	}
	if len(spans) != 1 || spans[0].BG == "" {
		t.Error("expected 256-color bg")
	}
}

func TestParseSGRTrueColor(t *testing.T) {
	text, spans := ParseSGR([]byte("\x1b[38;2;255;0;100mtrue\x1b[0m"))
	if text != "true" {
		t.Errorf("got %q", text)
	}
	if len(spans) != 1 || spans[0].FG != "#ff0064" {
		t.Errorf("expected #ff0064, got %q", spans[0].FG)
	}
}

func TestParseSGRLeadingANSI(t *testing.T) {
	text, spans := ParseSGR([]byte("\x1b[32m\x1b[1mGREEN\x1b[0m text"))
	if text != "GREEN text" {
		t.Errorf("got %q", text)
	}
	if len(spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(spans))
	}
	if spans[0].FG != "#00aa00" || !spans[0].Bold {
		t.Error("expected green+bold")
	}
}

func TestParseSGREmptyInput(t *testing.T) {
	text, spans := ParseSGR([]byte{})
	if text != "" {
		t.Error("expected empty")
	}
	if len(spans) != 0 {
		t.Error("expected no spans")
	}
}

func TestParseSGRMidText(t *testing.T) {
	text, spans := ParseSGR([]byte("prefix \x1b[31mred\x1b[0m suffix"))
	if text != "prefix red suffix" {
		t.Errorf("got %q", text)
	}
	if len(spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(spans))
	}
	if spans[0].Start != 7 || spans[0].End != 10 {
		t.Errorf("expected [7,10), got [%d,%d)", spans[0].Start, spans[0].End)
	}
}

func TestParseSGRUnderline(t *testing.T) {
	text, spans := ParseSGR([]byte("\x1b[4munder\x1b[24m normal"))
	if text != "under normal" {
		t.Errorf("got %q", text)
	}
	if len(spans) != 1 || !spans[0].Underline {
		t.Error("expected underline")
	}
}

func TestParseSGRItalic(t *testing.T) {
	text, spans := ParseSGR([]byte("\x1b[3mitalic\x1b[23m"))
	if text != "italic" {
		t.Errorf("got %q", text)
	}
	if len(spans) != 1 || !spans[0].Italic {
		t.Error("expected italic")
	}
}

func TestParseSGROnlyAnsi(t *testing.T) {
	text, spans := ParseSGR([]byte("\x1b[0m"))
	if text != "" {
		t.Errorf("expected empty, got %q", text)
	}
	if len(spans) != 0 {
		t.Error("expected no spans for reset-only")
	}
}

func TestParseSGRDefaultStateSpan(t *testing.T) {
	text, spans := ParseSGR([]byte("\x1b[0mnormal text"))
	if text != "normal text" {
		t.Errorf("got %q", text)
	}
	if len(spans) != 0 {
		t.Errorf("expected no spans for default state, got %d", len(spans))
	}
}

func BenchmarkParseSGR(b *testing.B) {
	data := []byte("\x1b[32m\x1b[1m2026-01-15 10:30:45 ERROR\x1b[0m connection refused \x1b[31mtimeout\x1b[0m\n")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ParseSGR(data)
	}
}
