package prepare

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/limitup"
	"github.com/ddd-online/hit-it/hit-it-cli/internal/market"
	"github.com/ddd-online/hit-it/hit-it-cli/internal/sector"
)

func pf(v float64) *float64 { return &v }
func pi(v int) *int         { return &v }
func pb(v bool) *bool       { return &v }

func samplePayload() *PreparePayload {
	return &PreparePayload{
		Schema:         "limit-report.market-data.v2",
		GeneratedAt:    "2026-12-18T16:00:00+08:00",
		RunWindow:      "off",
		RunContext:     "收盘复盘",
		DataDate:       "2026-12-18",
		ReportPath:     "report/涨停复盘/2026-12-18.md",
		DataReportPath: "report/涨停复盘/数据/2026-12-18.md",
		QuoteDate:      strp("20261218"),
		QuoteTime:      strp("2026-12-18 15:00:00"),
		DataScope:      dataScope,
		CurrentSource:  "东方财富 push2ex 涨停池 + 腾讯行情",
		MarketContext: MarketContext{
			BreakRatePct:    pf(20),
			CurrentMaxBoard: pf(4),
		},
		Market: MarketOverview{
			ZtCount: 40, DtCount: 3, ZbCount: 10,
			SealRatePct: pf(80),
			MaxBoard:    pi(4), TwoPlusCount: 8,
			BoardCounts: map[string]int{"1": 32, "2": 5, "4": 3},
		},
		IndustryDist: []limitup.IndustryDist{{Industry: "测试行业", Count: 1, Pct: 100}},
		ZbRows: []limitup.PoolRow{{
			Code: "sh600003", Name: "炸板测试", Industry: "测试行业",
			Price: pf(10.2), Pct: pf(2), BreakCount: pi(1), ZtStat: "1天1板",
			AmountYi: pf(1.2), TurnoverPct: pf(5), FirstSeal: "09:35:00",
		}},
		DtRows: []limitup.PoolRow{{
			Code: "sz000001", Name: "跌停测试", Industry: "测试行业",
			Price: pf(5), Pct: pf(-10), AmountYi: pf(0.8), TurnoverPct: pf(4),
		}},
		MetricQualitySummary: map[string]int{"exact": 1},
		Themes: []ThemeSummary{
			{
				Theme: "一板题材", Count: 1, MaxBoard: 1,
				BoardCounts: map[string]int{"1": 1}, Codes: []string{"sh600001"},
			},
			{
				Theme: "二板题材", Count: 2, MaxBoard: 2,
				BoardCounts: map[string]int{"1": 1, "2": 1}, Codes: []string{"sh600002", "sh600003"},
			},
		},
		Stocks: []PrepareStock{{
			Code: "sh600002", Name: "涨停测试", Themes: []string{"机器人"},
			Industry: "测试行业", BoardCount: pi(1), ZtStat: "1天1板",
			Price: pf(10), Pct: pf(10), AmountYi: pf(2.5), FloatCapYi: pf(50),
			TurnoverPct: pf(8.5), FirstSeal: "09:35:00", LastSeal: "09:35:00",
			BreakCount: pi(0), SealFundYi: pf(0.8), OneWord: pb(false),
			BoardAmountYi: pf(2.5), SealFundRatioPct: pf(32), SealFundOverFloatPct: pf(1.6),
			Metrics: market.MetricRow{
				Code: "sh600002", DataDate: "2026-12-18",
				Source: "东方财富日K（精确换手率）", Quality: "exact",
				Last: &market.MetricLast{
					Open: pf(9.2), High: pf(10), Low: pf(9.1), Close: pf(10),
					Volume: pf(100000), AmountYuan: pf(250000000), TurnoverPct: pf(8.5),
				},
				ReturnsPct: map[string]*float64{"5d": pf(15), "10d": pf(20), "20d": pf(30)},
				MA:         map[string]*float64{"5": pf(9.5), "10": pf(9.2), "20": pf(8.8)},
				OpenGapPct: pf(1.1), LowGapPct: pf(0), VolumeRatio5d: pf(1.8),
				Chips: &market.ChipDistribution{
					DataDate: "2026-12-18", SampleDays: 120, CurrentPrice: 10,
					AvgCost: 9.1, PeakPrice: 9.3, Cost70Low: 8.5, Cost70High: 9.8,
					Cost90Low: 8, Cost90High: 10, Concentration70Pct: pf(7.1),
					Concentration90Pct: pf(11.1), ProfitRatioPct: 82, AboveAvgPct: pf(9.9),
				},
			},
		}},
		Limitations: []string{
			"本脚本只汇总采集数据、派生指标、来源限制与数据质量，不设置阈值、评分或候选过滤",
			"数据报告只包含数据日期当日的涨停、炸板、跌停、题材与板块行情，不包含其他交易日数据",
			"筹码为日K+换手率推演值",
		},
	}
}

func strp(value string) *string { return &value }

func TestDataReportSectionsMatchTemplateAndContainOnlyCurrentDay(t *testing.T) {
	templatePath := filepath.Join("..", "..", "..", "limit-report", "references", "data-report-template.md")
	templateBytes, err := os.ReadFile(templatePath)
	if err != nil {
		t.Fatal(err)
	}
	template := string(templateBytes)
	expected := []string{
		"## 数据范围与限制", "## 市场概览", "## 行业统计",
		"### 行业涨停分布", "### 炸板池", "### 跌停池",
		"## 题材聚合", "## 题材板块行情", "## 当日涨停股清单",
		"## 个股量价与趋势", "## 个股筹码推演", "## 一字板原始字段",
		"## 数据质量与缺口",
	}
	for _, section := range expected {
		if !strings.Contains(template, section) {
			t.Fatalf("template missing section %s", section)
		}
	}
	for _, forbidden := range []string{"昨日", "昨日涨停池摘要", "市场接力", "数据来源", "数据源", "指标来源", "非精确口径个股"} {
		if strings.Contains(template, forbidden) {
			t.Fatalf("current-day data report template must not contain %s", forbidden)
		}
	}
	sectorSnapshot := &SectorSnapshot{
		Source: strp("eastmoney"), SourceName: strp("东方财富板块行情"),
		QuoteTime: strp("2026-12-18 15:00:00"), FieldQuality: map[string]sector.BoardFieldQuality{},
		Rows: []SectorRow{{
			MatchedThemes: []string{"机器人"},
			Row: sector.BoardRow{
				Code: "BK0001", Name: "机器人概念", ChangePct: pf(2.5),
				UpCount: pf(8), DownCount: pf(2), LeaderName: "测试股份",
			},
			Source: "eastmoney",
		}},
	}
	text := RenderDataReport(samplePayload(), sectorSnapshot)
	last := -1
	for _, section := range expected {
		position := strings.Index(text, section)
		if position < 0 {
			t.Fatalf("rendered report missing %s", section)
		}
		if position <= last {
			t.Fatalf("section %s out of order", section)
		}
		last = position
	}
	for _, forbidden := range []string{
		"可打板", "生命周期", "推荐题材", "昨日", "历史数据报告",
		"数据来源", "数据源", "指标来源", "东方财富", "腾讯日K", "push2",
	} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("current-day data report must not contain %s", forbidden)
		}
	}
	themeStart := strings.Index(text, "## 题材聚合")
	themeEnd := strings.Index(text, "## 题材板块行情")
	if themeStart < 0 || themeEnd <= themeStart {
		t.Fatal("theme aggregation section missing")
	}
	themeSection := text[themeStart:themeEnd]
	if strings.Contains(themeSection, "一板题材") {
		t.Fatal("theme aggregation must exclude themes whose max board is 1")
	}
	if !strings.Contains(themeSection, "二板题材") {
		t.Fatal("theme aggregation must retain themes whose max board is at least 2")
	}
	if strings.Contains(text, "### 非精确口径个股") {
		t.Fatal("data report must not contain the non-exact stock subsection")
	}
}

func TestDataReportOmitsNonExactStockSubsection(t *testing.T) {
	payload := samplePayload()
	payload.MetricQualitySummary = map[string]int{"exact": 0, "degraded": 1}
	payload.Stocks[0].Metrics.Quality = "degraded"
	payload.Stocks[0].Metrics.Limitations = []string{"换手率采用近似口径"}
	text := RenderDataReport(payload, nil)
	if strings.Contains(text, "### 非精确口径个股") {
		t.Fatal("degraded stocks must not generate the removed non-exact stock subsection")
	}
	if !strings.Contains(text, "degraded：1") || !strings.Contains(text, "近似口径") {
		t.Fatal("quality summary and per-stock notes must remain available without the removed subsection")
	}
}

func TestCompactPayloadAndThemeHelpers(t *testing.T) {
	payload := samplePayload()
	payload.Themes = make([]ThemeSummary, 35)
	for i := range payload.Themes {
		payload.Themes[i] = ThemeSummary{Theme: "题材", Count: i}
	}
	compact := BuildCompactPayload(payload)
	if compact.Schema != "limit-report.market-data.compact.v2" ||
		len(compact.Themes) != 35 || len(compact.Stocks) != 1 {
		t.Fatalf("unexpected compact payload: %+v", compact)
	}
	current := []limitup.PoolRow{
		{Code: "sh600001", BoardCount: pi(1), Themes: []string{"机器人"}},
		{Code: "sh600002", BoardCount: pi(2), Themes: []string{"机器人"}},
		{Code: "sz300001", BoardCount: pi(1), Themes: []string{"单票题材"}},
	}
	themes := themeSummary(current)
	if len(themes) != 2 || themes[0].Theme != "机器人" || themes[0].Count != 2 || themes[0].MaxBoard != 2 {
		t.Fatalf("theme summary mismatch: %+v", themes)
	}
}

func TestWriteDataReportIgnoresOtherDayReportsAndUsesRelativePath(t *testing.T) {
	temp := t.TempDir()
	old, _ := os.Getwd()
	if err := os.Chdir(temp); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	previous := filepath.Join(temp, "report", "涨停复盘", "数据", "2026-12-17.md")
	if err := os.MkdirAll(filepath.Dir(previous), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(previous, []byte("# 其他交易日数据报告\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	payload := samplePayload()
	payload.DataReportPath = BuildDataReportPath("2026-12-18")
	path, err := WriteDataReport(payload, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if strings.Contains(text, "2026-12-17.md") {
		t.Fatalf("single-day data report must not list another day's report: %s", text)
	}
	if !strings.Contains(text, "report/涨停复盘/数据/2026-12-18.md") {
		t.Fatalf("relative data report path missing")
	}
	jsonPath := filepath.Join(temp, "report", "涨停复盘", "数据", "JSON", "2026-12-18.json")
	raw, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("CLI JSON file missing: %v", err)
	}
	var archive struct {
		Schema  string `json:"schema"`
		Payload struct {
			DataDate string `json:"data_date"`
			Themes   []struct {
				Theme    string `json:"theme"`
				MaxBoard int    `json:"max_board"`
			} `json:"themes"`
			Stocks []json.RawMessage `json:"stocks"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(raw, &archive); err != nil {
		t.Fatalf("CLI JSON invalid: %v", err)
	}
	if archive.Schema != "limit-report.data-file.v1" || archive.Payload.DataDate != "2026-12-18" || len(archive.Payload.Stocks) != 1 {
		t.Fatalf("unexpected CLI JSON content: %+v", archive)
	}
	if len(archive.Payload.Themes) != 1 || archive.Payload.Themes[0].Theme != "二板题材" {
		t.Fatalf("CLI JSON themes must mirror data report filtering: %+v", archive.Payload.Themes)
	}
}

func TestOneWordEvidenceKeepsRawZero(t *testing.T) {
	row := limitup.PoolRow{AmountYi: pf(0), SealFundYi: pf(1.29), FloatCapYi: pf(10)}
	boardAmount, sealFund, ratio, overFloat := oneWordEvidence(row, pb(true), nil)
	if boardAmount == nil || *boardAmount != 0 || sealFund == nil || *sealFund != 1.29 ||
		ratio != nil || overFloat == nil || *overFloat != 12.9 {
		t.Fatalf("unexpected evidence: %v %v %v %v", boardAmount, sealFund, ratio, overFloat)
	}
}

func TestBuildPayloadHistoricalBackfillUsesTargetDateOnly(t *testing.T) {
	shanghai := time.FixedZone("Asia/Shanghai", 8*3600)
	capturedCutoff := ""
	deps := payloadDependencies{
		now: func() time.Time {
			return time.Date(2026, 12, 20, 22, 56, 0, 0, shanghai)
		},
		fetchCurrentDay: func(context.Context, string) (*limitup.LimitUpPayload, error) {
			return &limitup.LimitUpPayload{
				BaseDate:           "20261214",
				HistoricalBackfill: true,
				DataAvailable:      true,
				OneWord:            map[string]*bool{"sh600126": pb(false)},
				Overview: limitup.Overview{
					ZtCount: 1, MaxBoard: pi(1), BoardCounts: map[string]int{"1": 1},
				},
				ZtRows: []limitup.PoolRow{{
					Code: "sh600126", Name: "杭钢股份", Themes: []string{"钢铁"},
					Industry: "钢铁", BoardCount: pi(1), ZtStat: "1天1板",
					Price: pf(10.05), Pct: pf(10), AmountYi: pf(8.19), FloatCapYi: pf(221),
					TurnoverPct: pf(1), FirstSeal: "09:25:00", LastSeal: "09:25:00",
					BreakCount: pi(0), SealFundYi: pf(2.45),
				}},
			}, nil
		},
		hydrateThemes: func(context.Context, []limitup.PoolRow) error { return nil },
		fetchMetrics: func(_ context.Context, _ []string, cutoff string, _, _ int) market.MetricsPayload {
			capturedCutoff = cutoff
			return market.MetricsPayload{Rows: []market.MetricRow{{
				Code: "sh600126", DataDate: "2026-12-14", OneWord: true,
				Last: &market.MetricLast{
					Open: pf(10.05), High: pf(10.05), Low: pf(10.05), Close: pf(10.05),
					AmountYuan: pf(177000000), TurnoverPct: pf(1),
				},
				Quality: "exact", Source: "腾讯日K（换手率与成交额原始口径）",
				Chips: &market.ChipDistribution{DataDate: "2026-12-14", CurrentPrice: 10.05},
			}}}
		},
	}

	payload, err := buildPayload(context.Background(), "20261214", deps)
	if err != nil {
		t.Fatal(err)
	}
	if capturedCutoff != "2026-12-14" {
		t.Fatalf("metrics cutoff=%q, want target date 2026-12-14", capturedCutoff)
	}
	if !payload.HistoricalBackfill || payload.QuoteDate != nil || payload.QuoteTime != nil {
		t.Fatalf("historical quote metadata mismatch: %+v", payload)
	}
	if len(payload.Stocks) != 1 {
		t.Fatalf("stocks=%d", len(payload.Stocks))
	}
	stock := payload.Stocks[0]
	if stock.OneWord == nil || !*stock.OneWord {
		t.Fatalf("historical one_word must come from target-day K-line: %v", stock.OneWord)
	}
	if stock.BoardAmountYi == nil || *stock.BoardAmountYi != 1.77 ||
		stock.SealFundRatioPct == nil || *stock.SealFundRatioPct != 138.42 {
		t.Fatalf("target-day board evidence mismatch: amount=%v ratio=%v",
			stock.BoardAmountYi, stock.SealFundRatioPct)
	}
	if stock.MinutesSinceFirstSeal == nil || *stock.MinutesSinceFirstSeal != 335 ||
		stock.MinutesSinceLastSeal == nil || *stock.MinutesSinceLastSeal != 335 {
		t.Fatalf("minutes must use target-day close: first=%v last=%v",
			stock.MinutesSinceFirstSeal, stock.MinutesSinceLastSeal)
	}
	if payload.MetricQualitySummary["exact"] != 1 || len(payload.MetricQualitySummary) != 1 {
		t.Fatalf("quality summary mismatch: %+v", payload.MetricQualitySummary)
	}
	limitations := strings.Join(payload.Limitations, "；")
	if !strings.Contains(limitations, "历史回补") || !strings.Contains(limitations, "行情时间未获取") {
		t.Fatalf("historical limitations missing: %s", limitations)
	}

	sector := CollectSectorSnapshot(context.Background(), payload)
	if sector == nil || len(sector.Rows) != 0 || sector.QuoteTime != nil {
		t.Fatalf("historical report must not use current sector snapshot: %+v", sector)
	}

	text := RenderDataReport(payload, sector)
	if !strings.Contains(text, "行情时间：未获取\n") || strings.Contains(text, "未获取 未获取") {
		t.Fatalf("historical quote time header mismatch:\n%s", text)
	}
	if !strings.Contains(text, "历史回补：目标交易日题材板块行情未获取") ||
		!strings.Contains(text, "| sh600126 | 杭钢股份 | 是 | 1.77亿 | 2.45亿 | 138.42% |") {
		t.Fatalf("historical report content mismatch:\n%s", text)
	}

	baseDir := t.TempDir()
	if _, err := WriteDataReport(payload, sector, baseDir); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(baseDir, "report", "涨停复盘", "数据", "JSON", "2026-12-14.json"))
	if err != nil {
		t.Fatal(err)
	}
	var archive DataFile
	if err := json.Unmarshal(raw, &archive); err != nil {
		t.Fatal(err)
	}
	if !archive.Payload.HistoricalBackfill || archive.Payload.QuoteDate != nil || archive.Payload.QuoteTime != nil ||
		archive.Payload.Stocks[0].Metrics.DataDate != "2026-12-14" ||
		archive.SectorSnapshot == nil || len(archive.SectorSnapshot.Rows) != 0 {
		t.Fatalf("historical JSON archive mismatch: %+v", archive)
	}
}

func TestBuildPayloadCurrentDayKeepsRealtimeEvidence(t *testing.T) {
	shanghai := time.FixedZone("Asia/Shanghai", 8*3600)
	capturedCutoff := ""
	deps := payloadDependencies{
		now: func() time.Time {
			return time.Date(2026, 12, 18, 15, 5, 0, 0, shanghai)
		},
		fetchCurrentDay: func(context.Context, string) (*limitup.LimitUpPayload, error) {
			return &limitup.LimitUpPayload{
				BaseDate:      "20261218",
				DataAvailable: true,
				QuoteDate:     strp("20261218"),
				QuoteTime:     strp("2026-12-18 15:00:00"),
				OneWord:       map[string]*bool{"sh600126": pb(false)},
				Overview:      limitup.Overview{ZtCount: 1, MaxBoard: pi(1), BoardCounts: map[string]int{"1": 1}},
				ZtRows: []limitup.PoolRow{{
					Code: "sh600126", Name: "杭钢股份", Themes: []string{"钢铁"},
					BoardCount: pi(1), Price: pf(10.05), Pct: pf(10), AmountYi: pf(8.19),
					FloatCapYi: pf(221), FirstSeal: "09:35:00", LastSeal: "09:40:00",
					BreakCount: pi(0), SealFundYi: pf(2.45),
				}},
			}, nil
		},
		hydrateThemes: func(context.Context, []limitup.PoolRow) error { return nil },
		fetchMetrics: func(_ context.Context, _ []string, cutoff string, _, _ int) market.MetricsPayload {
			capturedCutoff = cutoff
			return market.MetricsPayload{Rows: []market.MetricRow{{
				Code: "sh600126", DataDate: "2026-12-18", OneWord: false,
				Last: &market.MetricLast{
					Open: pf(9.2), High: pf(10.05), Low: pf(9.2), Close: pf(10.05),
					AmountYuan: pf(819000000),
				},
				Quality: "exact",
			}}}
		},
	}

	payload, err := buildPayload(context.Background(), "20261218", deps)
	if err != nil {
		t.Fatal(err)
	}
	if capturedCutoff != "2026-12-18" || payload.HistoricalBackfill {
		t.Fatalf("current-day path changed: cutoff=%q historical=%v", capturedCutoff, payload.HistoricalBackfill)
	}
	if payload.QuoteDate == nil || *payload.QuoteDate != "20261218" ||
		payload.QuoteTime == nil || *payload.QuoteTime != "2026-12-18 15:00:00" {
		t.Fatalf("current quote metadata missing: %+v", payload)
	}
	stock := payload.Stocks[0]
	if stock.OneWord == nil || *stock.OneWord {
		t.Fatalf("current-day one_word must retain realtime quote evidence: %v", stock.OneWord)
	}
	if stock.MinutesSinceFirstSeal == nil || *stock.MinutesSinceFirstSeal != 330 ||
		stock.MinutesSinceLastSeal == nil || *stock.MinutesSinceLastSeal != 325 {
		t.Fatalf("current-day minutes mismatch: first=%v last=%v",
			stock.MinutesSinceFirstSeal, stock.MinutesSinceLastSeal)
	}
	text := RenderDataReport(payload, nil)
	if !strings.Contains(text, "行情时间：20261218 2026-12-18 15:00:00") ||
		strings.Contains(text, "历史回补") {
		t.Fatalf("current-day report header/limitations mismatch:\n%s", text)
	}
}

func TestBuildPayloadRejectsCrossDateMetrics(t *testing.T) {
	shanghai := time.FixedZone("Asia/Shanghai", 8*3600)
	deps := payloadDependencies{
		now: func() time.Time {
			return time.Date(2026, 12, 20, 22, 56, 0, 0, shanghai)
		},
		fetchCurrentDay: func(context.Context, string) (*limitup.LimitUpPayload, error) {
			return &limitup.LimitUpPayload{
				BaseDate:           "20261214",
				HistoricalBackfill: true,
				DataAvailable:      true,
				Overview:           limitup.Overview{ZtCount: 1, MaxBoard: pi(1), BoardCounts: map[string]int{"1": 1}},
				ZtRows: []limitup.PoolRow{{
					Code: "sz000721", Name: "西安饮食", Themes: []string{"餐饮"},
					BoardCount: pi(1), Price: pf(10.05), Pct: pf(10), AmountYi: pf(1.77),
					FloatCapYi: pf(50), FirstSeal: "09:35:00", LastSeal: "09:35:00",
					BreakCount: pi(0), SealFundYi: pf(0.5),
				}},
			}, nil
		},
		hydrateThemes: func(context.Context, []limitup.PoolRow) error { return nil },
		fetchMetrics: func(context.Context, []string, string, int, int) market.MetricsPayload {
			return market.MetricsPayload{Rows: []market.MetricRow{{
				Code: "sz000721", DataDate: "2026-12-18", OneWord: true, Quality: "exact",
				Last: &market.MetricLast{
					Open: pf(9), High: pf(10.43), Low: pf(8.88), Close: pf(10.43),
					AmountYuan: pf(819000000),
				},
				Chips: &market.ChipDistribution{DataDate: "2026-12-18", CurrentPrice: 10.43},
			}}}
		},
	}

	payload, err := buildPayload(context.Background(), "20261214", deps)
	if err != nil {
		t.Fatal(err)
	}
	stock := payload.Stocks[0]
	if stock.Metrics.Quality != "unavailable" || stock.Metrics.Last != nil || stock.Metrics.Chips != nil {
		t.Fatalf("cross-date metrics leaked into payload: %+v", stock.Metrics)
	}
	if stock.OneWord != nil {
		t.Fatalf("cross-date K-line must not decide one_word: %v", stock.OneWord)
	}
	if stock.BoardAmountYi == nil || *stock.BoardAmountYi != 1.77 {
		t.Fatalf("board amount must fall back to target-day pool: %v", stock.BoardAmountYi)
	}
	if payload.MetricQualitySummary["unavailable"] != 1 || payload.MetricQualitySummary["exact"] != 0 {
		t.Fatalf("cross-date quality must not be exact: %+v", payload.MetricQualitySummary)
	}
	limitations := strings.Join(payload.Limitations, "；")
	if !strings.Contains(limitations, "1 只股票未获取到目标交易日日K") {
		t.Fatalf("historical metric limitation missing: %s", limitations)
	}
	text := RenderDataReport(payload, nil)
	if strings.Contains(text, "10.43") || !strings.Contains(text, "日K未获取到目标交易日数据") {
		t.Fatalf("cross-date values leaked into report:\n%s", text)
	}
}
