package parse

import (
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/valyala/fastjson"
)

type JSONCodec struct {
	parser fastjson.Parser
}

func (c *JSONCodec) Meta(raw []byte) LineMeta {
	var meta LineMeta
	meta.Format = FormatJSON
	scanJSONFields(raw, func(key, value []byte) {
		ks := string(key)
		if meta.Level == 0 && levelKeys[ks] {
			meta.Level = extractLevelFromValue(value)
		}
		if meta.TsMs == 0 && tsKeys[ks] {
			meta.TsMs = parseTsValue(value)
		}
	})
	return meta
}

func (c *JSONCodec) Field(raw []byte, key string) ([]byte, bool) {
	v, err := c.parser.ParseBytes(raw)
	if err != nil {
		return nil, false
	}
	val := v.GetStringBytes(splitDotPath(key)...)
	if val == nil {
		return nil, false
	}
	out := make([]byte, len(val))
	copy(out, val)
	return out, true
}

func splitDotPath(key string) []string {
	n := 1
	for _, ch := range key {
		if ch == '.' {
			n++
		}
	}
	parts := make([]string, 0, n)
	start := 0
	for i := range key {
		if key[i] == '.' {
			parts = append(parts, key[start:i])
			start = i + 1
		}
	}
	parts = append(parts, key[start:])
	return parts
}

func scanJSONFields(raw []byte, visit func(key, value []byte)) {
	pos := findByte(raw, '{')
	if pos < 0 {
		return
	}
	data := raw[pos+1:]

	for {
		data = skipWhitespaceComma(data)
		if len(data) == 0 || data[0] == '}' {
			return
		}
		if data[0] != '"' {
			return
		}
		key, rest, ok := scanString(data)
		if !ok {
			return
		}
		data = rest
		data = skipColon(data)
		if len(data) == 0 {
			return
		}
		val, rest, ok := scanValue(data)
		if !ok {
			return
		}
		data = rest
		visit(unquote(key), val)
	}
}

func extractLevelFromValue(val []byte) uint8 {
	if len(val) == 0 {
		return LevelNone
	}
	if val[0] == '"' {
		s := string(unquote(val))
		return ParseLevel(s)
	}
	if val[0] == '-' || (val[0] >= '0' && val[0] <= '9') {
		n, err := strconv.Atoi(string(val))
		if err == nil && n >= 1 && n <= 6 {
			return uint8(n)
		}
		if err == nil {
			switch {
			case n <= 10:
				return LevelTrace
			case n <= 20:
				return LevelDebug
			case n <= 30:
				return LevelInfo
			case n <= 40:
				return LevelWarn
			case n <= 50:
				return LevelError
			default:
				return LevelFatal
			}
		}
	}
	return LevelNone
}

func parseTsValue(val []byte) int64 {
	if len(val) == 0 {
		return 0
	}
	if val[0] == '"' {
		s := string(unquote(val))
		return parseTimestamp(s)
	}
	n, err := strconv.ParseInt(string(val), 10, 64)
	if err != nil {
		return 0
	}
	switch {
	case n > 1_000_000_000_000_000:
		return n / 1_000_000
	case n > 1_000_000_000_000:
		return n
	case n > 1_000_000_000:
		return n * 1000
	default:
		return n * 1_000_000
	}
}

var timeFormats = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02 15:04:05",
	"2006/01/02 15:04:05",
	"2006-01-02",
}

func parseTimestamp(s string) int64 {
	for _, fmt := range timeFormats {
		t, err := time.Parse(fmt, s)
		if err == nil {
			return t.UnixMilli()
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err == nil {
		switch {
		case n > 1_000_000_000_000_000:
			return n / 1_000_000
		case n > 1_000_000_000_000:
			return n
		case n > 1_000_000_000:
			return n * 1000
		default:
			return n * 1_000_000
		}
	}
	return 0
}

func findByte(data []byte, b byte) int {
	for i, c := range data {
		if c == b {
			return i
		}
	}
	return -1
}

func skipWhitespaceComma(data []byte) []byte {
	for len(data) > 0 {
		switch data[0] {
		case ' ', '\t', '\n', '\r', ',':
			data = data[1:]
		default:
			return data
		}
	}
	return data
}

func skipColon(data []byte) []byte {
	for len(data) > 0 {
		switch data[0] {
		case ':', ' ', '\t', '\n', '\r':
			data = data[1:]
		default:
			return data
		}
	}
	return data
}

func scanString(data []byte) (raw, rest []byte, ok bool) {
	if len(data) == 0 || data[0] != '"' {
		return nil, data, false
	}
	for i := 1; i < len(data); i++ {
		if data[i] == '\\' {
			i++
			continue
		}
		if data[i] == '"' {
			return data[0 : i+1], data[i+1:], true
		}
	}
	return nil, data, false
}

func scanValue(data []byte) (raw, rest []byte, ok bool) {
	if len(data) == 0 {
		return nil, data, false
	}
	switch data[0] {
	case '"':
		return scanString(data)
	case '{':
		depth := 1
		inStr := false
		for i := 1; i < len(data); i++ {
			if inStr {
				if data[i] == '\\' {
					i++
					continue
				}
				if data[i] == '"' {
					inStr = false
				}
				continue
			}
			switch data[i] {
			case '"':
				inStr = true
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					return data[:i+1], data[i+1:], true
				}
			}
		}
		return nil, data, false
	case '[':
		depth := 1
		inStr := false
		for i := 1; i < len(data); i++ {
			if inStr {
				if data[i] == '\\' {
					i++
					continue
				}
				if data[i] == '"' {
					inStr = false
				}
				continue
			}
			switch data[i] {
			case '"':
				inStr = true
			case '[':
				depth++
			case ']':
				depth--
				if depth == 0 {
					return data[:i+1], data[i+1:], true
				}
			}
		}
		return nil, data, false
	default:
		end := len(data)
		for i := 0; i < len(data); i++ {
			if data[i] == ',' || data[i] == '}' || data[i] == ']' || data[i] == ' ' || data[i] == '\t' || data[i] == '\n' || data[i] == '\r' {
				end = i
				break
			}
		}
		return data[:end], data[end:], true
	}
}

func unquote(raw []byte) []byte {
	if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return raw
	}
	s := raw[1 : len(raw)-1]
	var buf []byte
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			if buf == nil {
				buf = make([]byte, len(s))
				copy(buf, s[:i])
			}
			switch s[i+1] {
			case 'n':
				buf = append(buf, '\n')
			case 'r':
				buf = append(buf, '\r')
			case 't':
				buf = append(buf, '\t')
			case '\\':
				buf = append(buf, '\\')
			case '"':
				buf = append(buf, '"')
			case 'u':
				if i+5 < len(s) {
					r, _ := utf8.DecodeRune(s[i+2 : i+6])
					if r != utf8.RuneError {
						buf = append(buf, string(r)...)
						i += 4
					}
				}
			default:
				buf = append(buf, s[i+1])
			}
			i++
			continue
		}
		if buf != nil {
			buf = append(buf, s[i])
		}
	}
	if buf != nil {
		return buf
	}
	return s
}
