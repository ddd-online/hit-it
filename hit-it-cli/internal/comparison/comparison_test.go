package comparison

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fp(v float64) *float64 { return &v }
func ip(v int) *int         { return &v }

type stubFetcher struct {
	bars map[string]FeedbackBar
}

func (s stubFetcher) FetchBars(_ context.Context, _ []string, _ string) map[string]FeedbackBar {
	return s.bars
}

func TestLoadDataFileReadsJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "2026-12-18.json")
	raw := `{
  "schema": "limit-report.data-file.v1",
  "payload": {
    "schema": "limit-report.market-data.v2",
    "generated_at": "2026-12-18T16:00:00+08:00",
    "run_window": "off",
    "run_context": "收盘复盘",
    "data_date": "2026-12-18",
    "quote_date": "20261218",
    "quote_time": "2026-12-18 16:15:00",
    "market": {
      "zt_count": 3, "dt_count": 1, "zb_count": 2,
      "seal_rate_pct": 60, "break_rate_pct": 40,
      "max_board": 2, "two_plus_count": 1,
      "board_counts": {"1": 2, "2": 1}
    },
    "industry_dist": [{"industry": "机器人", "count": 3, "pct": 100}],
    "themes": [{
      "theme": "机器人", "count": 3, "max_board": 2,
      "board_counts": {"1": 2, "2": 1},
      "codes": ["sh600001", "sh600002", "sh600003"]
    }],
    "stocks": [
      {"code": "sh600001", "name": "涨停甲", "industry": "机器人", "board_count": 1},
      {"code": "sh600002", "name": "涨停乙", "industry": "机器人", "board_count": 1},
      {"code": "sh600003", "name": "涨停丙", "industry": "机器人", "board_count": 2}
    ],
    "dt_rows": [{"code": "sz000002", "name": "跌停甲", "industry": "机器人"}],
    "metric_quality_summary": {"exact": 3}
  },
  "sector_snapshot": {
    "quote_time": "2026-12-18 15:00:00",
    "rows": [{
      "matched_themes": ["机器人"],
      "row": {
        "code": "BK0001", "name": "机器人概念",
        "change_pct": 3.2, "change5_pct": 1.0,
        "turnover_pct": 2.0, "amount_yi": 10.0, "main_inflow_yi": 1.5,
        "up_count": 8, "down_count": 2,
        "leader_name": "测试股份", "leader_change_pct": 10.0
      },
      "source": "internal"
    }],
    "field_quality": {"change_pct": {"available": 1, "missing": 0, "status": "exact"}},
    "limitations": ["示例限制"]
  }
}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := LoadDataFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if report.DataDate != "2026-12-18" || report.Market.ZtCount != 3 || report.Market.MaxBoard == nil || *report.Market.MaxBoard != 2 {
		t.Fatalf("market parse mismatch: %+v", report.Market)
	}
	if len(report.Themes) != 1 || report.Themes[0].Count != 3 || report.Themes[0].MaxBoard != 2 {
		t.Fatalf("theme parse mismatch: %+v", report.Themes)
	}
	if len(report.Sectors) != 1 || report.Sectors[0].Code != "BK0001" ||
		report.Sectors[0].UpCount == nil || *report.Sectors[0].UpCount != 8 {
		t.Fatalf("sector parse mismatch: %+v", report.Sectors)
	}
	if len(report.Stocks) != 3 || !report.LimitUpCodes["sh600001"] || !report.LimitDownCodes["sz000002"] {
		t.Fatalf("stock or pool parse mismatch: %+v", report.Stocks)
	}
}

func TestBuildComparisonAndAdjacentFeedback(t *testing.T) {
	prev := &Report{
		Path:      "2026-12-17.md",
		DataDate:  "2026-12-17",
		QuoteTime: "2026-12-17 15:00:00",
		Market: MarketPoint{
			Date: "2026-12-17", ZtCount: 3, DtCount: 0, ZbCount: 1,
			MaxBoard: ip(2), TwoPlusCount: 1, BoardCounts: map[string]int{"1": 2, "2": 1},
		},
		Themes:  []ThemeRow{{Theme: "机器人", Count: 1, MaxBoard: 1, BoardCounts: map[string]int{"1": 1}, Codes: []string{"sh600001"}}},
		Sectors: []SectorRow{{Code: "BK0001", Name: "机器人概念", Themes: []string{"机器人"}, ChangePct: fp(1.0)}},
		Stocks: []StockRow{
			{Code: "sh600001", Name: "涨停甲", Industry: "机器人", BoardCount: ip(1)},
			{Code: "sh600002", Name: "涨停乙", Industry: "机器人", BoardCount: ip(1)},
			{Code: "sh600003", Name: "涨停丙", Industry: "机器人", BoardCount: ip(2)},
		},
		LimitUpCodes:   map[string]bool{"sh600001": true, "sh600003": true},
		LimitDownCodes: map[string]bool{},
	}
	curr := &Report{
		Path:      "2026-12-18.md",
		DataDate:  "2026-12-18",
		QuoteTime: "2026-12-18 15:00:00",
		Market: MarketPoint{
			Date: "2026-12-18", ZtCount: 2, DtCount: 1, ZbCount: 2,
			MaxBoard: ip(2), TwoPlusCount: 1, BoardCounts: map[string]int{"1": 1, "2": 1},
		},
		Themes: []ThemeRow{
			{Theme: "机器人", Count: 2, MaxBoard: 2, BoardCounts: map[string]int{"1": 1, "2": 1}, Codes: []string{"sh600001", "sh600004"}},
			{Theme: "其他", Count: 1, MaxBoard: 1, BoardCounts: map[string]int{"1": 1}, Codes: []string{"sh600004"}},
		},
		Sectors: []SectorRow{{Code: "BK0001", Name: "机器人概念", Themes: []string{"机器人"}, ChangePct: fp(3.0)}},
		Stocks: []StockRow{
			{Code: "sh600001", Name: "涨停甲", Industry: "机器人", BoardCount: ip(2)},
			{Code: "sh600004", Name: "涨停丁", Industry: "机器人", BoardCount: ip(1)},
		},
		LimitUpCodes:   map[string]bool{"sh600001": true, "sh600004": true},
		LimitDownCodes: map[string]bool{"sh600002": true},
	}
	fetcher := stubFetcher{bars: map[string]FeedbackBar{
		"sh600001": {Code: "sh600001", Date: "2026-12-18", PrevClose: fp(10), Open: fp(10.2), Close: fp(11), TodayPct: fp(10), Source: "stub"},
		"sh600002": {Code: "sh600002", Date: "2026-12-18", PrevClose: fp(10), Open: fp(9.8), Close: fp(9), TodayPct: fp(-10), Source: "stub"},
		"sh600003": {Code: "sh600003", Date: "2026-12-18", PrevClose: fp(10), Open: fp(10), Close: fp(10.5), TodayPct: fp(5), Source: "stub"},
	}}
	result := Build(context.Background(), []*Report{curr, prev}, Options{
		Themes:        []string{"机器人"},
		FetchFeedback: true,
		Fetcher:       fetcher,
	})
	if result.StartDate != "2026-12-17" || result.EndDate != "2026-12-18" {
		t.Fatalf("date ordering mismatch: %+v", result)
	}
	if len(result.MarketSeries) != 2 || result.MarketSeries[0].ZtCount != 3 || result.MarketSeries[1].ZtCount != 2 {
		t.Fatalf("market series mismatch: %+v", result.MarketSeries)
	}
	if len(result.ThemeSeries) != 1 || result.ThemeSeries[0].CountChange != 1 ||
		result.ThemeSeries[0].ConsecutiveReportDays != 2 {
		t.Fatalf("theme series mismatch: %+v", result.ThemeSeries)
	}
	if len(result.SectorSeries) != 2 || result.SectorSeries[0].Code != "BK0001" {
		t.Fatalf("sector series mismatch: %+v", result.SectorSeries)
	}
	if len(result.Feedback) != 1 {
		t.Fatalf("feedback missing: %+v", result.Feedback)
	}
	feedback := result.Feedback[0]
	if feedback.Summary.Sample != 3 || feedback.Summary.Quoted != 3 ||
		feedback.Summary.UpOpen == nil || *feedback.Summary.UpOpen != 1 ||
		feedback.Summary.FlatOpen == nil || *feedback.Summary.FlatOpen != 1 ||
		feedback.Summary.DownOpen == nil || *feedback.Summary.DownOpen != 1 ||
		feedback.Summary.LimitUp != 1 || feedback.Summary.LimitDown != 1 || feedback.Summary.Up != 1 {
		t.Fatalf("feedback summary mismatch: %+v", feedback.Summary)
	}
	if len(feedback.Modes) != 2 {
		t.Fatalf("mode feedback missing: %+v", feedback.Modes)
	}
	if feedback.Modes[0].Mode != "一进二" || feedback.Modes[0].Sample != 2 ||
		feedback.Modes[0].Promoted != 1 || feedback.Modes[0].PromotionRatePct == nil ||
		*feedback.Modes[0].PromotionRatePct != 50 {
		t.Fatalf("one-to-two feedback mismatch: %+v", feedback.Modes[0])
	}
	if len(feedback.HighestStocks) != 1 || feedback.HighestStocks[0].Code != "sh600003" ||
		feedback.HighestStocks[0].CloseState != "上涨" {
		t.Fatalf("highest board feedback mismatch: %+v", feedback.HighestStocks)
	}
	rendered := RenderMarkdown(result)
	for _, needle := range []string{"## 市场多日序列", "## 题材多日对比", "## 相邻日接力反馈", "机器人", "BK0001", "不构成投资建议"} {
		if !strings.Contains(rendered, needle) {
			t.Fatalf("rendered comparison missing %s", needle)
		}
	}
	if strings.Contains(rendered, "数据源") || strings.Contains(rendered, "数据来源") || strings.Contains(rendered, "来源") {
		t.Fatalf("comparison output must not expose market data sources: %s", rendered)
	}
}

func TestRunLimitsHistoryToFivePreviousTradingDays(t *testing.T) {
	dir := t.TempDir()
	jsonDir := filepath.Join(dir, "report", "涨停复盘", "数据", "JSON")
	if err := os.MkdirAll(jsonDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeReport := func(date string) {
		path := filepath.Join(jsonDir, date+".json")
		body := fmt.Sprintf(`{"schema":"limit-report.data-file.v1","payload":{"data_date":"%s","generated_at":"%sT15:00:00+08:00","quote_time":"%s 15:00:00","market":{"zt_count":1,"dt_count":0,"zb_count":0,"max_board":1,"two_plus_count":0,"board_counts":{"1":1}}}}`, date, date, date)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	six := []string{"2026-12-11", "2026-12-14", "2026-12-15", "2026-12-16", "2026-12-17", "2026-12-18"}
	for _, date := range six {
		writeReport(date)
	}
	if _, err := Run(context.Background(), six, Options{FetchFeedback: false}); err != nil {
		t.Fatalf("current day plus five previous days must be accepted: %v", err)
	}
	writeReport("2026-12-10")
	seven := append([]string{"2026-12-10"}, six...)
	if _, err := Run(context.Background(), seven, Options{FetchFeedback: false}); err == nil ||
		!strings.Contains(err.Error(), "向前 5 个交易日") {
		t.Fatalf("more than five previous trading days must be rejected, got %v", err)
	}
}
