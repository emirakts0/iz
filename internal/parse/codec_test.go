package parse

import (
	"testing"
)

func TestDetectFormatJSON(t *testing.T) {
	tests := []struct {
		line   string
		format uint8
	}{
		{`{"level":"info","msg":"hello"}`, FormatJSON},
		{`{"level":"error","time":"2026-01-01T00:00:00Z"`, FormatPlain},
		{`  {"a":1}`, FormatJSON},
		{"\x1b[32m{\"level\":\"info\"}", FormatJSON},
		{`INFO: something happened`, FormatPlain},
		{`2026-01-01 ERROR [main] failed`, FormatPlain},
		{``, FormatPlain},
		{`{}`, FormatJSON},
	}
	for _, tt := range tests {
		f := DetectFormat([]byte(tt.line))
		if f != tt.format {
			t.Errorf("DetectFormat(%q) = %d, want %d", tt.line, f, tt.format)
		}
	}
}

func TestJSONCodecMeta(t *testing.T) {
	codec := &JSONCodec{}
	meta := codec.Meta([]byte(`{"level":"warn","time":"2026-01-01T10:30:00Z","msg":"test"}`))
	if meta.Format != FormatJSON {
		t.Errorf("format: got %d, want JSON", meta.Format)
	}
	if meta.Level != LevelWarn {
		t.Errorf("level: got %d, want %d", meta.Level, LevelWarn)
	}
	if meta.TsMs != 1767263400000 {
		t.Errorf("ts: got %d, want 1767263400000", meta.TsMs)
	}
}

func TestJSONCodecMetaWithNumericLevel(t *testing.T) {
	codec := &JSONCodec{}
	tests := []struct {
		json  string
		level uint8
	}{
		{`{"level":40,"msg":"test"}`, LevelWarn},
		{`{"severity":"ERROR","msg":"test"}`, LevelError},
		{`{"lvl":"debug","msg":"test"}`, LevelDebug},
		{`{"level":3,"msg":"test"}`, LevelInfo},
		{`{"priority":"FATAL","msg":"test"}`, LevelFatal},
		{`{"level":"TRACE","msg":"test"}`, LevelTrace},
	}
	for _, tt := range tests {
		meta := codec.Meta([]byte(tt.json))
		if meta.Level != tt.level {
			t.Errorf("%s: level %d, want %d", tt.json, meta.Level, tt.level)
		}
	}
}

func TestJSONCodecMetaWithTimestamp(t *testing.T) {
	codec := &JSONCodec{}
	meta := codec.Meta([]byte(`{"ts":1767263400000,"msg":"test"}`))
	if meta.TsMs != 1767263400000 {
		t.Errorf("ts: got %d", meta.TsMs)
	}
	meta = codec.Meta([]byte(`{"timestamp":"2026-07-01T12:00:00Z","msg":"test"}`))
	if meta.TsMs == 0 {
		t.Error("expected non-zero timestamp")
	}
	meta = codec.Meta([]byte(`{"@timestamp":"2026-07-01T12:00:00Z","msg":"test"}`))
	if meta.TsMs == 0 {
		t.Error("expected non-zero timestamp for @timestamp")
	}
}

func TestPlaintextCodecNoMeta(t *testing.T) {
	codec := &PlaintextCodec{}
	tests := []string{
		"INFO: something happened",
		"2026-01-01 10:00:00 ERROR [main] failed",
		"192.168.1.1 - - [01/Jan/2026:10:00:00] GET /",
		"[WARN] disk usage 90%",
		`{"level":"error","msg":"fail"` + "\n",
	}
	for _, line := range tests {
		meta := codec.Meta([]byte(line))
		if meta.Level != LevelNone {
			t.Errorf("plaintext line %q got level %d, want 0", line, meta.Level)
		}
		if meta.TsMs != 0 {
			t.Errorf("plaintext line %q got ts %d, want 0", line, meta.TsMs)
		}
		if meta.Format != FormatPlain {
			t.Errorf("plaintext line %q got format %d, want Plain", line, meta.Format)
		}
		_, ok := codec.Field([]byte(line), "level")
		if ok {
			t.Errorf("plaintext Field should return ok=false")
		}
	}
}

func TestStripANSI(t *testing.T) {
	tests := []struct {
		input  string
		output string
	}{
		{"hello", "hello"},
		{"\x1b[32mhello\x1b[0m", "hello"},
		{"\x1b[1;31mfatal error\x1b[0m", "fatal error"},
		{"no ansi here", "no ansi here"},
	}
	for _, tt := range tests {
		got := string(StripANSI([]byte(tt.input)))
		if got != tt.output {
			t.Errorf("StripANSI(%q) = %q, want %q", tt.input, got, tt.output)
		}
	}
}

func TestParseLevel(t *testing.T) {
	tests := []struct {
		input string
		level uint8
	}{
		{"trace", LevelTrace},
		{"debug", LevelDebug},
		{"info", LevelInfo},
		{"warn", LevelWarn},
		{"error", LevelError},
		{"fatal", LevelFatal},
		{"TRACE", LevelTrace},
		{"DEBUG", LevelDebug},
		{"WARN", LevelWarn},
		{"CRITICAL", LevelFatal},
		{"10", LevelTrace},
		{"20", LevelDebug},
		{"30", LevelInfo},
		{"40", LevelWarn},
		{"50", LevelError},
		{"60", LevelFatal},
		{"unknown", LevelNone},
		{"", LevelNone},
	}
	for _, tt := range tests {
		lvl := ParseLevel(tt.input)
		if lvl != tt.level {
			t.Errorf("ParseLevel(%q) = %d, want %d", tt.input, lvl, tt.level)
		}
	}
}

func TestMetaStore(t *testing.T) {
	ms := NewMetaStore()
	if ms.Count() != 0 {
		t.Error("empty count should be 0")
	}
	idx := ms.AppendMeta(LineMeta{Level: LevelInfo, Format: FormatJSON})
	if idx != 0 {
		t.Errorf("first append: got idx %d, want 0", idx)
	}
	if ms.Count() != 1 {
		t.Errorf("count after append: got %d, want 1", ms.Count())
	}
	m, ok := ms.MetaAt(0)
	if !ok {
		t.Fatal("MetaAt(0) returned ok=false")
	}
	if m.Level != LevelInfo {
		t.Errorf("level: got %d, want %d", m.Level, LevelInfo)
	}
	ms.SetStyle(0, 5)
	m, _ = ms.MetaAt(0)
	if m.Style != 5 {
		t.Errorf("style after SetStyle: got %d, want 5", m.Style)
	}
	_, ok = ms.MetaAt(99)
	if ok {
		t.Error("MetaAt(99) should return ok=false")
	}
}

func TestMetaStoreBulkAppend(t *testing.T) {
	ms := NewMetaStore()
	metas := []LineMeta{
		{Level: LevelDebug},
		{Level: LevelInfo},
		{Level: LevelWarn},
	}
	from, to := ms.AppendMetas(metas)
	if from != 0 || to != 3 {
		t.Errorf("AppendMetas: got (%d,%d), want (0,3)", from, to)
	}
	if ms.Count() != 3 {
		t.Errorf("count: got %d, want 3", ms.Count())
	}
}

func TestJSONCodecField(t *testing.T) {
	codec := &JSONCodec{}
	raw := []byte(`{"service":"auth","user":{"name":"alice"}}`)
	val, ok := codec.Field(raw, "service")
	if !ok {
		t.Fatal("expected service field")
	}
	if string(val) != "auth" {
		t.Errorf("service: got %q, want auth", val)
	}
	val, ok = codec.Field(raw, "user.name")
	if !ok {
		t.Fatal("expected user.name field")
	}
	if string(val) != "alice" {
		t.Errorf("user.name: got %q, want alice", val)
	}
	_, ok = codec.Field(raw, "nonexistent")
	if ok {
		t.Error("nonexistent field should return ok=false")
	}
}

func TestLogrusFormat(t *testing.T) {
	codec := &JSONCodec{}
	meta := codec.Meta([]byte(`{"level":"error","msg":"connection refused","time":"2026-07-01T12:00:00Z"}`))
	if meta.Level != LevelError {
		t.Errorf("logrus level: got %d, want %d", meta.Level, LevelError)
	}
	if meta.TsMs == 0 {
		t.Error("logrus timestamp should be non-zero")
	}
	if meta.Format != FormatJSON {
		t.Errorf("logrus format: got %d, want JSON", meta.Format)
	}
}

func TestZerologFormat(t *testing.T) {
	codec := &JSONCodec{}
	meta := codec.Meta([]byte(`{"level":"info","time":"2026-07-01T12:00:00Z","message":"start"}`))
	if meta.Level != LevelInfo {
		t.Errorf("zerolog level: got %d, want %d", meta.Level, LevelInfo)
	}
}

func TestPinoFormat(t *testing.T) {
	codec := &JSONCodec{}
	meta := codec.Meta([]byte(`{"level":30,"time":1767263400000,"msg":"hello"}`))
	if meta.Level != LevelInfo {
		t.Errorf("pino level: got %d, want %d", meta.Level, LevelInfo)
	}
	if meta.TsMs != 1767263400000 {
		t.Errorf("pino ts: got %d, want 1767263400000", meta.TsMs)
	}
}

func TestFuzzMetaNoPanic(t *testing.T) {
	codec := &JSONCodec{}
	inputs := [][]byte{
		nil,
		{},
		{'{'},
		{'{', '"'},
		[]byte(`{`),
		[]byte(`{"`),
		[]byte(`{"key":`),
		[]byte(`{"invalid`),
		[]byte(`{"level":true}`),
		[]byte(`{"time":null}`),
		[]byte(`{` + "\x00" + `}`),
	}
	for _, inp := range inputs {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("panic on input %q: %v", inp, r)
				}
			}()
			codec.Meta(inp)
		}()
	}
}

func TestFuzzFieldNoPanic(t *testing.T) {
	codec := &JSONCodec{}
	inputs := [][]byte{
		nil,
		{},
		[]byte(`{`),
		[]byte(`{"a":`),
	}
	keys := []string{"", ".", "a.b", ".."}
	for _, inp := range inputs {
		for _, key := range keys {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("panic on Field(%q, %q): %v", inp, key, r)
					}
				}()
				codec.Field(inp, key)
			}()
		}
	}
}

func BenchmarkJSONMeta(b *testing.B) {
	codec := &JSONCodec{}
	raw := []byte(`{"level":"info","ts":1767263400000,"msg":"request processed","service":"api","method":"GET","path":"/users","status":200,"duration_ms":15}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		codec.Meta(raw)
	}
}

func BenchmarkPlaintextMeta(b *testing.B) {
	codec := &PlaintextCodec{}
	raw := []byte("2026-07-01 10:00:00 INFO [main] Application started")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		codec.Meta(raw)
	}
}
