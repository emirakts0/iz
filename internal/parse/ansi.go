package parse

var ansi16Colors = []string{
	"#000000", "#aa0000", "#00aa00", "#aa5500", "#0000aa", "#aa00aa", "#00aaaa", "#aaaaaa",
	"#555555", "#ff5555", "#55ff55", "#ffff55", "#5555ff", "#ff55ff", "#55ffff", "#ffffff",
}

var ansi256Colors = init256Colors()

func init256Colors() []string {
	colors := make([]string, 256)
	copy(colors, ansi16Colors)

	for i := 16; i < 232; i++ {
		r := ((i - 16) / 36) * 51
		g := (((i - 16) % 36) / 6) * 51
		b := ((i - 16) % 6) * 51
		colors[i] = rgbToHex(r, g, b)
	}

	grayStep := 0
	for i := 232; i < 256; i++ {
		v := 8 + grayStep
		colors[i] = rgbToHex(v, v, v)
		grayStep += 10
	}
	return colors
}

func rgbToHex(r, g, b int) string {
	buf := make([]byte, 7)
	buf[0] = '#'
	hexByte(buf, 1, byte(r))
	hexByte(buf, 3, byte(g))
	hexByte(buf, 5, byte(b))
	return string(buf)
}

func hexByte(buf []byte, off int, v byte) {
	const hex = "0123456789abcdef"
	buf[off] = hex[v>>4]
	buf[off+1] = hex[v&0xf]
}

type SGRSpan struct {
	Start     int    `json:"st"`
	End       int    `json:"en"`
	FG        string `json:"fg,omitempty"`
	BG        string `json:"bg,omitempty"`
	Bold      bool   `json:"b,omitempty"`
	Italic    bool   `json:"i,omitempty"`
	Underline bool   `json:"u,omitempty"`
}

type sgrState struct {
	fg        string
	bg        string
	bold      bool
	italic    bool
	underline bool
}

func (s *sgrState) apply(params []int) {
	for i := 0; i < len(params); i++ {
		p := params[i]
		switch {
		case p == 0:
			*s = sgrState{}
		case p == 1:
			s.bold = true
		case p == 2:
			s.bold = false
		case p == 3:
			s.italic = true
		case p == 4:
			s.underline = true
		case p == 22:
			s.bold = false
		case p == 23:
			s.italic = false
		case p == 24:
			s.underline = false
		case p >= 30 && p <= 37:
			s.fg = ansi16Colors[p-30]
		case p == 39:
			s.fg = ""
		case p >= 40 && p <= 47:
			s.bg = ansi16Colors[p-40]
		case p == 49:
			s.bg = ""
		case p >= 90 && p <= 97:
			s.fg = ansi16Colors[p-82]
		case p >= 100 && p <= 107:
			s.bg = ansi16Colors[p-92]
		case p == 38 && i+2 < len(params) && params[i+1] == 5:
			n := params[i+2]
			if n >= 0 && n < 256 {
				s.fg = ansi256Colors[n]
			}
			i += 2
		case p == 48 && i+2 < len(params) && params[i+1] == 5:
			n := params[i+2]
			if n >= 0 && n < 256 {
				s.bg = ansi256Colors[n]
			}
			i += 2
		case p == 38 && i+4 < len(params) && params[i+1] == 2:
			r, g, b := params[i+2], params[i+3], params[i+4]
			if r >= 0 && r <= 255 && g >= 0 && g <= 255 && b >= 0 && b <= 255 {
				s.fg = rgbToHex(r, g, b)
			}
			i += 4
		case p == 48 && i+4 < len(params) && params[i+1] == 2:
			r, g, b := params[i+2], params[i+3], params[i+4]
			if r >= 0 && r <= 255 && g >= 0 && g <= 255 && b >= 0 && b <= 255 {
				s.bg = rgbToHex(r, g, b)
			}
			i += 4
		}
	}
}

func (s *sgrState) isDefault() bool {
	return s.fg == "" && s.bg == "" && !s.bold && !s.italic && !s.underline
}

func ParseSGR(data []byte) (cleanText string, spans []SGRSpan) {
	if len(data) == 0 {
		return "", nil
	}

	var out []byte
	var state sgrState
	textStart := 0
	hasANSI := false

	i := 0
	for i < len(data) {
		if data[i] == 0x1b && i+1 < len(data) && data[i+1] == '[' {
			hasANSI = true
			if textStart < i {
				if out == nil {
					out = make([]byte, 0, len(data))
				}
				segStart := len(out)
				out = append(out, data[textStart:i]...)
				if !state.isDefault() {
					spans = append(spans, SGRSpan{
						Start: segStart,
						End:   len(out),
						FG:    state.fg,
						BG:    state.bg,
						Bold:  state.bold,
						Italic: state.italic,
						Underline: state.underline,
					})
				}
			}

			params, consumed := parseCSIParams(data[i+2:])
			state.apply(params)
			if consumed > 0 {
				i += 2 + consumed
			} else {
				i += 2
			}
			textStart = i
			continue
		}

		i++
	}

	if textStart < i {
		if out == nil {
			out = make([]byte, 0, len(data))
		}
		segStart := len(out)
		out = append(out, data[textStart:i]...)
		if !state.isDefault() {
			spans = append(spans, SGRSpan{
				Start: segStart,
				End:   len(out),
				FG:    state.fg,
				BG:    state.bg,
				Bold:  state.bold,
				Italic: state.italic,
				Underline: state.underline,
			})
		}
	}

	if out == nil {
		if hasANSI {
			return "", nil
		}
		return string(data), nil
	}
	return string(out), spans
}

func parseCSIParams(data []byte) (params []int, consumed int) {
	pos := 0
	val := -1

	for pos < len(data) {
		c := data[pos]
		if c >= '0' && c <= '9' {
			if val < 0 {
				val = 0
			}
			val = val*10 + int(c-'0')
			pos++
			continue
		}
		if c == ';' {
			params = append(params, val)
			val = -1
			pos++
			continue
		}
		if c == 'm' {
			params = append(params, val)
			pos++
			return params, pos
		}
		params = append(params, val)
		return params, pos
	}

	return params, pos
}
