package prepare

import (
	"github.com/ddd-online/hit-it/hit-it-cli/internal/market"
)

type CompactStock struct {
	Code                 string                   `json:"code"`
	Name                 string                   `json:"name"`
	Themes               []string                 `json:"themes"`
	Industry             string                   `json:"industry"`
	BoardCount           *int                     `json:"board_count"`
	ZtStat               string                   `json:"zt_stat"`
	Price                *float64                 `json:"price"`
	Pct                  *float64                 `json:"pct"`
	AmountYi             *float64                 `json:"amount_yi"`
	FloatCapYi           *float64                 `json:"float_cap_yi"`
	TotalCapYi           *float64                 `json:"total_cap_yi"`
	TurnoverPct          *float64                 `json:"turnover_pct"`
	FirstSeal            string                   `json:"first_seal"`
	LastSeal             string                   `json:"last_seal"`
	BreakCount           *int                     `json:"break_count"`
	SealFundYi           *float64                 `json:"seal_fund_yi"`
	SealFundRatioPct     *float64                 `json:"seal_fund_ratio_pct"`
	OneWord              *bool                    `json:"one_word"`
	BoardAmountYi        *float64                 `json:"board_amount_yi"`
	SealFundOverFloatPct *float64                 `json:"seal_fund_over_float_pct"`
	MinutesSinceFirst    *int                     `json:"minutes_since_first_seal"`
	MinutesSinceLast     *int                     `json:"minutes_since_last_seal"`
	IsReseal             bool                     `json:"is_reseal"`
	ReturnsPct           map[string]*float64      `json:"returns_pct"`
	MA                   map[string]*float64      `json:"ma"`
	OpenGapPct           *float64                 `json:"open_gap_pct"`
	LowGapPct            *float64                 `json:"low_gap_pct"`
	VolumeRatio5d        *float64                 `json:"volume_ratio_5d"`
	Chips                *market.ChipDistribution `json:"chips"`
	MetricSource         string                   `json:"metric_source"`
	MetricQuality        string                   `json:"metric_quality"`
	MetricLimitations    []string                 `json:"metric_limitations"`
	DataNotes            []string                 `json:"data_notes"`
}

type CompactPayload struct {
	Schema               string         `json:"schema"`
	GeneratedAt          string         `json:"generated_at"`
	RunWindow            string         `json:"run_window"`
	RunContext           string         `json:"run_context"`
	DataDate             string         `json:"data_date"`
	HistoricalBackfill   bool           `json:"historical_backfill,omitempty"`
	QuoteDate            *string        `json:"quote_date"`
	QuoteTime            *string        `json:"quote_time"`
	DataScope            string         `json:"data_scope"`
	MarketContext        MarketContext  `json:"market_context"`
	ReportPath           string         `json:"report_path"`
	DataReportPath       string         `json:"data_report_path"`
	DataJSONPath         string         `json:"data_json_path"`
	Market               MarketOverview `json:"market"`
	MetricQualitySummary map[string]int `json:"metric_quality_summary"`
	ThemeTotalCount      int            `json:"theme_total_count"`
	Themes               []ThemeSummary `json:"themes"`
	Stocks               []CompactStock `json:"stocks"`
	Limitations          []string       `json:"limitations"`
	Note                 string         `json:"note"`
}

func BuildCompactPayload(payload *PreparePayload) *CompactPayload {
	stocks := make([]CompactStock, 0, len(payload.Stocks))
	for _, row := range payload.Stocks {
		stocks = append(stocks, CompactStock{
			Code:                 row.Code,
			Name:                 row.Name,
			Themes:               append([]string{}, row.Themes...),
			Industry:             row.Industry,
			BoardCount:           row.BoardCount,
			ZtStat:               row.ZtStat,
			Price:                row.Price,
			Pct:                  row.Pct,
			AmountYi:             row.AmountYi,
			FloatCapYi:           row.FloatCapYi,
			TotalCapYi:           row.TotalCapYi,
			TurnoverPct:          row.TurnoverPct,
			FirstSeal:            row.FirstSeal,
			LastSeal:             row.LastSeal,
			BreakCount:           row.BreakCount,
			SealFundYi:           row.SealFundYi,
			SealFundRatioPct:     row.SealFundRatioPct,
			OneWord:              row.OneWord,
			BoardAmountYi:        row.BoardAmountYi,
			SealFundOverFloatPct: row.SealFundOverFloatPct,
			MinutesSinceFirst:    row.MinutesSinceFirstSeal,
			MinutesSinceLast:     row.MinutesSinceLastSeal,
			IsReseal:             row.IsReseal,
			ReturnsPct:           row.Metrics.ReturnsPct,
			MA:                   row.Metrics.MA,
			OpenGapPct:           row.Metrics.OpenGapPct,
			LowGapPct:            row.Metrics.LowGapPct,
			VolumeRatio5d:        row.Metrics.VolumeRatio5d,
			Chips:                row.Metrics.Chips,
			MetricSource:         row.Metrics.Source,
			MetricQuality:        row.Metrics.Quality,
			MetricLimitations:    append([]string{}, row.Metrics.Limitations...),
			DataNotes:            append([]string{}, row.DataNotes...),
		})
	}
	return &CompactPayload{
		Schema:               "limit-report.market-data.compact.v2",
		GeneratedAt:          payload.GeneratedAt,
		RunWindow:            payload.RunWindow,
		RunContext:           payload.RunContext,
		DataDate:             payload.DataDate,
		HistoricalBackfill:   payload.HistoricalBackfill,
		QuoteDate:            payload.QuoteDate,
		QuoteTime:            payload.QuoteTime,
		DataScope:            payload.DataScope,
		MarketContext:        payload.MarketContext,
		ReportPath:           payload.ReportPath,
		DataReportPath:       payload.DataReportPath,
		DataJSONPath:         payload.DataJSONPath,
		Market:               payload.Market,
		MetricQualitySummary: payload.MetricQualitySummary,
		ThemeTotalCount:      len(payload.Themes),
		Themes:               payload.Themes,
		Stocks:               stocks,
		Limitations:          payload.Limitations,
		Note:                 "全部当日涨停股已扁平化和四舍五入；未做阈值筛选；完整原始字段使用 --json",
	}
}
