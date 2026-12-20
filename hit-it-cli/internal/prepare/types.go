package prepare

import (
	"time"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/limitup"
	"github.com/ddd-online/hit-it/hit-it-cli/internal/market"
	"github.com/ddd-online/hit-it/hit-it-cli/internal/sector"
)

type MarketContext struct {
	QuoteTime       *string  `json:"quote_time"`
	ZtCount         *float64 `json:"zt_count"`
	DtCount         *float64 `json:"dt_count"`
	ZbCount         *float64 `json:"zb_count"`
	SealRatePct     *float64 `json:"seal_rate_pct"`
	BreakRatePct    *float64 `json:"break_rate_pct"`
	CurrentMaxBoard *float64 `json:"current_max_board"`
	Note            string   `json:"note"`
}

type MarketOverview struct {
	ZtCount      int            `json:"zt_count"`
	DtCount      int            `json:"dt_count"`
	ZbCount      int            `json:"zb_count"`
	SealRatePct  *float64       `json:"seal_rate_pct"`
	BreakRatePct *float64       `json:"break_rate_pct"`
	MaxBoard     *int           `json:"max_board"`
	TwoPlusCount int            `json:"two_plus_count"`
	BoardCounts  map[string]int `json:"board_counts"`
}

type ThemeSummary struct {
	Theme       string         `json:"theme"`
	Count       int            `json:"count"`
	MaxBoard    int            `json:"max_board"`
	BoardCounts map[string]int `json:"board_counts"`
	Codes       []string       `json:"codes"`
}

type PrepareStock struct {
	Code                  string           `json:"code"`
	Name                  string           `json:"name"`
	Themes                []string         `json:"themes"`
	Industry              string           `json:"industry"`
	BoardCount            *int             `json:"board_count"`
	ZtStat                string           `json:"zt_stat"`
	Price                 *float64         `json:"price"`
	Pct                   *float64         `json:"pct"`
	AmountYi              *float64         `json:"amount_yi"`
	FloatCapYi            *float64         `json:"float_cap_yi"`
	TotalCapYi            *float64         `json:"total_cap_yi"`
	TurnoverPct           *float64         `json:"turnover_pct"`
	FirstSeal             string           `json:"first_seal"`
	LastSeal              string           `json:"last_seal"`
	BreakCount            *int             `json:"break_count"`
	SealFundYi            *float64         `json:"seal_fund_yi"`
	OneWord               *bool            `json:"one_word"`
	BoardAmountYi         *float64         `json:"board_amount_yi"`
	SealFundRatioPct      *float64         `json:"seal_fund_ratio_pct"`
	SealFundOverFloatPct  *float64         `json:"seal_fund_over_float_pct"`
	MinutesSinceFirstSeal *int             `json:"minutes_since_first_seal"`
	MinutesSinceLastSeal  *int             `json:"minutes_since_last_seal"`
	IsReseal              bool             `json:"is_reseal"`
	Metrics               market.MetricRow `json:"metrics"`
	DataNotes             []string         `json:"data_notes"`
}

type SectorRow struct {
	MatchedThemes []string        `json:"matched_themes"`
	Row           sector.BoardRow `json:"row"`
	Source        string          `json:"source,omitempty"`
}

type SectorSnapshot struct {
	Themes          []string                            `json:"themes,omitempty"`
	Rows            []SectorRow                         `json:"rows"`
	UnmatchedThemes []string                            `json:"unmatched_themes,omitempty"`
	Source          *string                             `json:"source,omitempty"`
	SourceName      *string                             `json:"source_name,omitempty"`
	QuoteTime       *string                             `json:"quote_time,omitempty"`
	FieldQuality    map[string]sector.BoardFieldQuality `json:"field_quality,omitempty"`
	Limitations     []string                            `json:"limitations,omitempty"`
}

type DataFile struct {
	Schema         string          `json:"schema"`
	Payload        PreparePayload  `json:"payload"`
	SectorSnapshot *SectorSnapshot `json:"sector_snapshot,omitempty"`
}

type PreparePayload struct {
	Schema               string                 `json:"schema"`
	GeneratedAt          string                 `json:"generated_at"`
	RunWindow            string                 `json:"run_window"`
	RunContext           string                 `json:"run_context"`
	DataDate             string                 `json:"data_date"`
	HistoricalBackfill   bool                   `json:"historical_backfill,omitempty"`
	ReportPath           string                 `json:"report_path"`
	DataReportPath       string                 `json:"data_report_path"`
	DataJSONPath         string                 `json:"data_json_path"`
	QuoteDate            *string                `json:"quote_date"`
	QuoteTime            *string                `json:"quote_time"`
	DataScope            string                 `json:"data_scope"`
	CurrentSource        string                 `json:"current_source"`
	MarketContext        MarketContext          `json:"market_context"`
	Market               MarketOverview         `json:"market"`
	IndustryDist         []limitup.IndustryDist `json:"industry_dist"`
	ZbRows               []limitup.PoolRow      `json:"zb_rows"`
	DtRows               []limitup.PoolRow      `json:"dt_rows"`
	MetricQualitySummary map[string]int         `json:"metric_quality_summary"`
	Themes               []ThemeSummary         `json:"themes"`
	Stocks               []PrepareStock         `json:"stocks"`
	Limitations          []string               `json:"limitations"`
}

func NowShanghai() time.Time {
	return time.Now().In(time.FixedZone("Asia/Shanghai", 8*3600))
}
