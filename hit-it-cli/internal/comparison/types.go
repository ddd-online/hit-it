package comparison

type ReportMeta struct {
	Path         string         `json:"path"`
	DataDate     string         `json:"data_date"`
	GeneratedAt  string         `json:"generated_at"`
	QuoteDate    string         `json:"quote_date"`
	QuoteTime    string         `json:"quote_time"`
	RunWindow    string         `json:"run_window"`
	RunContext   string         `json:"run_context"`
	Limitations  []string       `json:"limitations"`
	MetricCounts map[string]int `json:"metric_counts"`
}

type MarketPoint struct {
	Date         string         `json:"date"`
	ZtCount      int            `json:"zt_count"`
	DtCount      int            `json:"dt_count"`
	ZbCount      int            `json:"zb_count"`
	SealRatePct  *float64       `json:"seal_rate_pct"`
	BreakRatePct *float64       `json:"break_rate_pct"`
	MaxBoard     *int           `json:"max_board"`
	TwoPlusCount int            `json:"two_plus_count"`
	BoardCounts  map[string]int `json:"board_counts"`
	QuoteTime    string         `json:"quote_time"`
}

type ThemePoint struct {
	Date        string         `json:"date"`
	Count       int            `json:"count"`
	MaxBoard    int            `json:"max_board"`
	BoardCounts map[string]int `json:"board_counts"`
	Codes       []string       `json:"codes"`
}

type ThemeSeries struct {
	Theme                 string       `json:"theme"`
	ConsecutiveReportDays int          `json:"consecutive_report_days"`
	PreviousDate          string       `json:"previous_date"`
	PreviousCount         int          `json:"previous_count"`
	LatestDate            string       `json:"latest_date"`
	LatestCount           int          `json:"latest_count"`
	CountChange           int          `json:"count_change"`
	LatestMaxBoard        int          `json:"latest_max_board"`
	PreviousMaxBoard      int          `json:"previous_max_board"`
	MaxBoardChange        int          `json:"max_board_change"`
	Points                []ThemePoint `json:"points"`
}

type SectorPoint struct {
	Date            string            `json:"date"`
	Code            string            `json:"code"`
	Name            string            `json:"name"`
	Themes          []string          `json:"themes"`
	ChangePct       *float64          `json:"change_pct"`
	Change5Pct      *float64          `json:"change5_pct"`
	Change10Pct     *float64          `json:"change10_pct"`
	TurnoverPct     *float64          `json:"turnover_pct"`
	AmountYi        *float64          `json:"amount_yi"`
	MainInflowYi    *float64          `json:"main_inflow_yi"`
	UpCount         *int              `json:"up_count"`
	DownCount       *int              `json:"down_count"`
	LeaderName      string            `json:"leader_name"`
	LeaderChangePct *float64          `json:"leader_change_pct"`
	Source          string            `json:"source"`
	QuoteTime       string            `json:"quote_time"`
	FieldQuality    map[string]string `json:"field_quality"`
	Limitations     []string          `json:"limitations"`
}

type FeedbackBar struct {
	Code      string   `json:"code"`
	Date      string   `json:"date"`
	Source    string   `json:"source"`
	PrevClose *float64 `json:"prev_close"`
	Open      *float64 `json:"open"`
	High      *float64 `json:"high"`
	Low       *float64 `json:"low"`
	Close     *float64 `json:"close"`
	TodayPct  *float64 `json:"today_pct"`
	Suspended bool     `json:"suspended"`
	Unmatched bool     `json:"unmatched"`
	Missing   bool     `json:"missing"`
}

type FeedbackRow struct {
	Code          string   `json:"code"`
	Name          string   `json:"name"`
	Industry      string   `json:"industry"`
	BoardCount    *int     `json:"board_count"`
	OpenStatus    string   `json:"open_status"`
	OpenClass     string   `json:"open_class"`
	GapPct        *float64 `json:"gap_pct"`
	TodayPct      *float64 `json:"today_pct"`
	CloseState    string   `json:"close_state"`
	ContinueLimit bool     `json:"continue_limit"`
	Suspended     bool     `json:"suspended"`
	Source        string   `json:"source"`
}

type FeedbackSummary struct {
	Status       string   `json:"status"`
	Sample       int      `json:"sample"`
	Quoted       int      `json:"quoted"`
	MissingQuote int      `json:"missing_quote"`
	Suspended    int      `json:"suspended"`
	Unmatched    int      `json:"unmatched"`
	UpOpen       *int     `json:"up_open"`
	FlatOpen     *int     `json:"flat_open"`
	DownOpen     *int     `json:"down_open"`
	LimitUp      int      `json:"limit_up"`
	Up           int      `json:"up"`
	Flat         int      `json:"flat"`
	Down         int      `json:"down"`
	LimitDown    int      `json:"limit_down"`
	AvgGapPct    *float64 `json:"avg_gap_pct"`
	MedianGapPct *float64 `json:"median_gap_pct"`
	AvgPct       *float64 `json:"avg_pct"`
}

type ModeFeedbackRow struct {
	Mode             string   `json:"mode"`
	Sample           int      `json:"sample"`
	Suspended        int      `json:"suspended"`
	Quoted           int      `json:"quoted"`
	Promoted         int      `json:"promoted"`
	PromotionRatePct *float64 `json:"promotion_rate_pct"`
	HighOpen         int      `json:"high_open"`
	HighOpenRatePct  *float64 `json:"high_open_rate_pct"`
	AvgOpenPct       *float64 `json:"avg_open_pct"`
	AvgClosePct      *float64 `json:"avg_close_pct"`
}

type HighestBoardStock struct {
	Code          string   `json:"code"`
	Name          string   `json:"name"`
	Industry      string   `json:"industry"`
	BoardCount    int      `json:"board_count"`
	OpenStatus    string   `json:"open_status"`
	OpenClass     string   `json:"open_class"`
	GapPct        *float64 `json:"gap_pct"`
	TodayPct      *float64 `json:"today_pct"`
	CloseState    string   `json:"close_state"`
	ContinueLimit bool     `json:"continue_limit"`
	Suspended     bool     `json:"suspended"`
}

type PairFeedback struct {
	PreviousDate  string              `json:"previous_date"`
	CurrentDate   string              `json:"current_date"`
	Summary       FeedbackSummary     `json:"summary"`
	Rows          []FeedbackRow       `json:"rows"`
	Modes         []ModeFeedbackRow   `json:"modes"`
	HighestBoard  *int                `json:"highest_board"`
	HighestStocks []HighestBoardStock `json:"highest_stocks"`
	Notes         []string            `json:"notes"`
}

type Comparison struct {
	Schema        string         `json:"schema"`
	GeneratedAt   string         `json:"generated_at"`
	StartDate     string         `json:"start_date"`
	EndDate       string         `json:"end_date"`
	ThemeFilters  []string       `json:"theme_filters"`
	FetchFeedback bool           `json:"fetch_feedback"`
	Reports       []ReportMeta   `json:"reports"`
	MarketSeries  []MarketPoint  `json:"market_series"`
	ThemeSeries   []ThemeSeries  `json:"theme_series"`
	SectorSeries  []SectorPoint  `json:"sector_series"`
	Feedback      []PairFeedback `json:"feedback"`
	Notes         []string       `json:"notes"`
}

type IndustryRow struct {
	Industry string `json:"industry"`
	Count    int    `json:"count"`
}

type ThemeRow struct {
	Theme       string         `json:"theme"`
	Count       int            `json:"count"`
	MaxBoard    int            `json:"max_board"`
	BoardCounts map[string]int `json:"board_counts"`
	Codes       []string       `json:"codes"`
}

type SectorRow struct {
	Themes          []string
	Code            string
	Name            string
	ChangePct       *float64
	Change5Pct      *float64
	Change10Pct     *float64
	TurnoverPct     *float64
	AmountYi        *float64
	MainInflowYi    *float64
	UpCount         *int
	DownCount       *int
	LeaderName      string
	LeaderChangePct *float64
	Source          string
	QuoteTime       string
	FieldQuality    map[string]string
	Limitations     []string
}

type StockRow struct {
	Code        string
	Name        string
	Industry    string
	BoardCount  *int
	ZtStat      string
	Price       *float64
	Pct         *float64
	AmountYi    *float64
	FloatCapYi  *float64
	TurnoverPct *float64
	FirstSeal   string
	LastSeal    string
	BreakCount  *int
	SealFundYi  *float64
	Themes      []string
}

type Report struct {
	Path           string
	DataDate       string
	GeneratedAt    string
	QuoteDate      string
	QuoteTime      string
	RunWindow      string
	RunContext     string
	CurrentSource  string
	Limitations    []string
	MetricCounts   map[string]int
	Market         MarketPoint
	Industries     []IndustryRow
	Themes         []ThemeRow
	Sectors        []SectorRow
	Stocks         []StockRow
	LimitUpCodes   map[string]bool
	LimitDownCodes map[string]bool
}
