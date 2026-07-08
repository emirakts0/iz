package parse

import (
	"bytes"
	"strings"
)

const (
	LevelNone  uint8 = 0
	LevelTrace uint8 = 1
	LevelDebug uint8 = 2
	LevelInfo  uint8 = 3
	LevelWarn  uint8 = 4
	LevelError uint8 = 5
	LevelFatal uint8 = 6
)

const (
	FormatPlain uint8 = 0
	FormatJSON  uint8 = 1
)

type LineMeta struct {
	TsMs   int64
	Level  uint8
	Format uint8
	Style  uint8
}

type FieldAccessor interface {
	Field(raw []byte, key string) (val []byte, ok bool)
}

type LineCodec interface {
	Meta(raw []byte) LineMeta
	Field(raw []byte, key string) (val []byte, ok bool)
}

var levelNames = map[string]uint8{
	"trace":    LevelTrace,
	"debug":    LevelDebug,
	"info":     LevelInfo,
	"warn":     LevelWarn,
	"warning":  LevelWarn,
	"error":    LevelError,
	"fatal":    LevelFatal,
	"critical": LevelFatal,
	"panic":    LevelFatal,
	"10":       LevelTrace,
	"20":       LevelDebug,
	"30":       LevelInfo,
	"40":       LevelWarn,
	"50":       LevelError,
	"60":       LevelFatal,
}

func ParseLevel(s string) uint8 {
	if lvl, ok := levelNames[s]; ok {
		return lvl
	}
	lower := strings.ToLower(s)
	if lvl, ok := levelNames[lower]; ok {
		return lvl
	}
	switch strings.ToLower(s) {
	case "1":
		return LevelTrace
	case "2":
		return LevelDebug
	case "3":
		return LevelInfo
	case "4":
		return LevelWarn
	case "5":
		return LevelError
	case "6":
		return LevelFatal
	}
	return LevelNone
}

var tsKeys = map[string]bool{
	"time":       true,
	"ts":         true,
	"@timestamp": true,
	"timestamp":  true,
	"datetime":   true,
	"date":       true,
}

var levelKeys = map[string]bool{
	"level":      true,
	"severity":   true,
	"lvl":        true,
	"log.level":  true,
	"log_level":  true,
	"priority":   true,
	"levelname":  true,
	"level_name": true,
}

func DetectFormat(raw []byte) uint8 {
	trimmed := skipLeadingANSI(raw)
	if len(trimmed) == 0 {
		return FormatPlain
	}
	if trimmed[0] == '{' && likelyJSON(trimmed) {
		return FormatJSON
	}
	return FormatPlain
}

func likelyJSON(data []byte) bool {
	last := len(data) - 1
	for last >= 0 && (data[last] == '\n' || data[last] == '\r') {
		last--
	}
	return last >= 0 && data[last] == '}'
}

func skipLeadingANSI(data []byte) []byte {
	for len(data) > 0 {
		switch {
		case data[0] == '\x1b':
			if len(data) > 1 && data[1] == '[' {
				idx := bytes.IndexByte(data, 'm')
				if idx < 0 {
					return data
				}
				data = data[idx+1:]
				continue
			}
			if len(data) > 1 && data[1] == ']' {
				idx := bytes.IndexByte(data, '\x07')
				if idx < 0 {
					idx = bytes.IndexByte(data, '\x1b')
					if idx < 0 {
						return data
					}
				}
				data = data[idx+1:]
				continue
			}
			return data
		case data[0] == ' ' || data[0] == '\t':
			data = data[1:]
		default:
			return data
		}
	}
	return nil
}

func StripANSI(data []byte) []byte {
	var clean []byte
	j := 0
	for i := 0; i < len(data); i++ {
		if data[i] == '\x1b' && i+1 < len(data) && data[i+1] == '[' {
			if clean == nil {
				clean = make([]byte, j, len(data))
				copy(clean, data[:j])
			}
			end := bytes.IndexByte(data[i:], 'm')
			if end < 0 {
				remain := len(data) - i
				clean = append(clean, data[i:]...)
				return clean[:j+remain]
			}
			i += end
			continue
		}
		if clean != nil {
			clean = append(clean, data[i])
		}
		j++
	}
	if clean != nil {
		return clean
	}
	return data
}
