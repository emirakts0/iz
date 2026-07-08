package ipc

import "iz/internal/parse"

type ViewInfo struct {
	ViewID   string  `json:"v"`
	Total    int     `json:"n"`
	Gen      uint64  `json:"g"`
	Scanning bool    `json:"sc"`
	Progress float64 `json:"p,omitempty"`
}

type Row struct {
	ID    uint32     `json:"i"`
	Text  string     `json:"t"`
	Level uint8      `json:"l"`
	TsMs  int64      `json:"ts,omitempty"`
	Style uint8      `json:"s,omitempty"`
	SGR   []parse.SGRSpan `json:"sgr,omitempty"`
}

type RowBatch struct {
	Gen      uint64 `json:"g"`
	RulesGen uint64 `json:"rg,omitempty"`
	Rows     []Row  `json:"r"`
}

const (
	EventViewUpdate    = "view:update"
	EventSourceError   = "source:error"
	EventSourceRotated = "source:rotated"
	EventSourceStats   = "source:stats"
	EventRuleHit       = "rule:hit"
)

type ViewUpdatePayload struct {
	ViewID   string  `json:"v"`
	Total    int     `json:"n"`
	Gen      uint64  `json:"g"`
	RulesGen uint64  `json:"rg,omitempty"`
	Scanning bool    `json:"sc"`
	Progress float64 `json:"p,omitempty"`
}

type SourceErrorPayload struct {
	SrcID string `json:"src"`
	Error string `json:"msg"`
}

type SourceRotatedPayload struct {
	SrcID string `json:"src"`
}

type SourceStatsPayload struct {
	SrcID      string  `json:"src"`
	LinesPS    float64 `json:"lps"`
	BytesTotal int64   `json:"bytes"`
}

type RuleSpec struct {
	ID      string `json:"id"`
	Filter  string `json:"filter"`
	Style   int    `json:"style"`
	Notify  bool   `json:"notify"`
	Enabled bool   `json:"enabled"`
}

type RuleHitPayload struct {
	RuleID   string `json:"rule"`
	SourceID string `json:"src"`
	Count    int    `json:"count"`
	LastRow  uint32 `json:"lr"`
}

type SearchResult struct {
	Found   bool `json:"f"`
	Line    int  `json:"l"`
	Row     int  `json:"r"`
	Wrapped bool `json:"w"`
}

type FullLineResult struct {
	LineID    uint32 `json:"i"`
	Text      string `json:"t"`
	Level     uint8  `json:"l"`
	TsMs      int64  `json:"ts,omitempty"`
	Style     uint8  `json:"s,omitempty"`
	Format    uint8  `json:"fmt"`
	Truncated bool   `json:"tr"`
}
