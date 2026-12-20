package prepare

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/limitup"
	"github.com/ddd-online/hit-it/hit-it-cli/internal/market"
)

const dataScope = "数据日期当日的全部涨停股、炸板池、跌停池、股票题材与对应板块行情；不含其他交易日数据；采集层不按板块、板数、ST、停牌、一字板、题材或指标阈值过滤"

const missingTargetMetricNote = "日K未获取到目标交易日数据"

type payloadDependencies struct {
	now             func() time.Time
	fetchCurrentDay func(context.Context, string) (*limitup.LimitUpPayload, error)
	hydrateThemes   func(context.Context, []limitup.PoolRow) error
	fetchMetrics    func(context.Context, []string, string, int, int) market.MetricsPayload
}

func defaultPayloadDependencies() payloadDependencies {
	return payloadDependencies{
		now:             time.Now,
		fetchCurrentDay: limitup.FetchCurrentDay,
		hydrateThemes:   hydrateThemes,
		fetchMetrics:    market.FetchStockMetrics,
	}
}

func BuildReportPath(dataDate string) string {
	return filepath.Join(mustCwd(), "report", "涨停复盘", dataDate+".md")
}

func BuildDataReportPath(dataDate string) string {
	return filepath.Join(mustCwd(), "report", "涨停复盘", "数据", dataDate+".md")
}

func BuildDataJSONPath(dataDate string) string {
	return filepath.Join(mustCwd(), "report", "涨停复盘", "数据", "JSON", dataDate+".json")
}

func compactToISO(value string) string {
	if len(value) == 8 && !strings.Contains(value, "-") {
		return value[:4] + "-" + value[4:6] + "-" + value[6:]
	}
	return value
}

func mustCwd() string {
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return cwd
}

func tradingSession(snapshot time.Time) string {
	clock := snapshot.Hour()*60 + snapshot.Minute()
	switch {
	case clock < 9*60+30:
		return "盘前"
	case clock <= 11*60+30:
		return "上午"
	case clock < 13*60:
		return "午休"
	case clock < 15*60:
		return "下午"
	default:
		return "收盘"
	}
}

func runWindowState(snapshot time.Time) string {
	clock := snapshot.Hour()*60 + snapshot.Minute()
	session := tradingSession(snapshot)
	if session == "上午" || (session == "下午" && clock <= 14*60+30) {
		return "in"
	}
	return "off"
}

func runContext(snapshot time.Time) string {
	session := tradingSession(snapshot)
	if runWindowState(snapshot) == "in" {
		return "盘中快照"
	}
	switch session {
	case "午休":
		return "午间跟踪"
	case "收盘":
		return "收盘复盘"
	case "盘前":
		return "盘前跟踪"
	default:
		return "窗口外跟踪"
	}
}

func themesFor(code string, concepts map[string][]market.Concept) []string {
	rows := concepts[code]
	themes := make([]string, 0)
	seen := make(map[string]bool)
	name := ""
	for _, row := range rows {
		if row.IsPrecise && row.BoardName != nil && *row.BoardName != "" && !seen[*row.BoardName] {
			seen[*row.BoardName] = true
			themes = append(themes, *row.BoardName)
		}
		if row.SecurityName != nil && name == "" {
			name = *row.SecurityName
		}
	}
	if strings.Contains(name, "东方") && !seen["名称组:东方系"] {
		themes = append(themes, "名称组:东方系")
	}
	if strings.ContainsAny(name, "羊洋阳扬") && !seen["名称组:羊字辈"] {
		themes = append(themes, "名称组:羊字辈")
	}
	return themes
}

func hydrateThemes(ctx context.Context, rows []limitup.PoolRow) error {
	missing := make([]string, 0)
	seen := make(map[string]bool)
	for _, row := range rows {
		if len(row.Themes) == 0 && row.Code != "" && !seen[row.Code] {
			seen[row.Code] = true
			missing = append(missing, row.Code)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	concepts, err := market.FetchConcepts(ctx, missing)
	if err != nil {
		return err
	}
	for i := range rows {
		if len(rows[i].Themes) == 0 {
			rows[i].Themes = themesFor(rows[i].Code, concepts)
		}
	}
	return nil
}

func themeSummary(current []limitup.PoolRow) []ThemeSummary {
	currentByTheme := make(map[string][]limitup.PoolRow)
	for _, row := range current {
		for _, theme := range row.Themes {
			currentByTheme[theme] = append(currentByTheme[theme], row)
		}
	}
	output := make([]ThemeSummary, 0, len(currentByTheme))
	for theme, rows := range currentByTheme {
		boards := make(map[string]int)
		currentCodes := make([]string, 0, len(rows))
		for _, row := range rows {
			if row.BoardCount != nil {
				boards[fmt.Sprint(*row.BoardCount)]++
			} else {
				boards["0"]++
			}
			currentCodes = append(currentCodes, row.Code)
		}
		maxBoard := 0
		for _, row := range rows {
			if row.BoardCount != nil && *row.BoardCount > maxBoard {
				maxBoard = *row.BoardCount
			}
		}
		output = append(output, ThemeSummary{
			Theme:       theme,
			Count:       len(rows),
			MaxBoard:    maxBoard,
			BoardCounts: boards,
			Codes:       currentCodes,
		})
	}
	sort.SliceStable(output, func(i, j int) bool {
		if output[i].Count != output[j].Count {
			return output[i].Count > output[j].Count
		}
		if output[i].MaxBoard != output[j].MaxBoard {
			return output[i].MaxBoard > output[j].MaxBoard
		}
		return output[i].Theme > output[j].Theme
	})
	return output
}

func minutesSince(snapshot time.Time, clock string) *int {
	if clock == "" || clock == "-" {
		return nil
	}
	parts := strings.Split(clock, ":")
	if len(parts) != 3 {
		return nil
	}
	var hour, minute, second int
	if _, err := fmt.Sscanf(clock, "%d:%d:%d", &hour, &minute, &second); err != nil {
		return nil
	}
	seal := time.Date(snapshot.Year(), snapshot.Month(), snapshot.Day(), hour, minute, second, 0, snapshot.Location())
	if seal.After(snapshot) {
		return nil
	}
	minutes := int(snapshot.Sub(seal) / time.Minute)
	return &minutes
}

func reportReferenceTime(snapshot time.Time, dataDate string, historical bool) time.Time {
	if !historical {
		return snapshot
	}
	day, err := time.ParseInLocation("2006-01-02", compactToISO(dataDate), snapshot.Location())
	if err != nil {
		return snapshot
	}
	return time.Date(day.Year(), day.Month(), day.Day(), 15, 0, 0, 0, snapshot.Location())
}

func oneWordEvidence(row limitup.PoolRow, isOneWord *bool, amountYuan *float64) (*float64, *float64, *float64, *float64) {
	boardAmount := row.AmountYi
	if amountYuan != nil {
		value := *amountYuan / 1e8
		boardAmount = market.Round(value, 2)
	}
	sealFund := row.SealYi()
	var ratio, overFloat *float64
	if sealFund != nil && boardAmount != nil && *boardAmount != 0 {
		ratio = market.Round(*sealFund*100.0 / *boardAmount, 2)
	}
	if sealFund != nil && row.FloatCapYi != nil && *row.FloatCapYi != 0 {
		overFloat = market.Round(*sealFund*100.0 / *row.FloatCapYi, 2)
	}
	return boardAmount, sealFund, ratio, overFloat
}

func metricForTargetDate(metric market.MetricRow, dataDate string) (market.MetricRow, bool, string) {
	targetDate := compactToISO(strings.TrimSpace(dataDate))
	actualDate := compactToISO(strings.TrimSpace(metric.DataDate))
	if actualDate != "" && actualDate != targetDate {
		return market.MetricRow{Code: metric.Code, Quality: "unavailable"}, false, missingTargetMetricNote
	}
	if metric.Last == nil || metric.Quality == "unavailable" {
		if metric.Quality == "" {
			metric.Quality = "unavailable"
		}
		return metric, false, "日K或筹码未获取"
	}
	if actualDate == "" {
		return market.MetricRow{Code: metric.Code, Quality: "unavailable"}, false, missingTargetMetricNote
	}
	return metric, true, ""
}

func BuildPayload(ctx context.Context, dateArg string) (*PreparePayload, error) {
	return buildPayload(ctx, dateArg, defaultPayloadDependencies())
}

func buildPayload(ctx context.Context, dateArg string, deps payloadDependencies) (*PreparePayload, error) {
	snapshot := deps.now().In(time.FixedZone("Asia/Shanghai", 8*3600))
	limitPayload, err := deps.fetchCurrentDay(ctx, dateArg)
	if err != nil {
		return nil, err
	}
	if !limitPayload.DataAvailable {
		return nil, fmt.Errorf("%s 未取到当日涨停池数据（非交易日或超出接口覆盖范围）", compactToISO(limitPayload.BaseDate))
	}
	dataDate := compactToISO(limitPayload.BaseDate)
	currentRows := append([]limitup.PoolRow(nil), limitPayload.ZtRows...)
	if err := deps.hydrateThemes(ctx, currentRows); err != nil {
		return nil, err
	}
	themes := themeSummary(currentRows)

	codes := make([]string, 0, len(currentRows))
	for _, row := range currentRows {
		codes = append(codes, row.Code)
	}
	metricPayload := deps.fetchMetrics(ctx, codes, dataDate, 120, 12)
	metricByCode := make(map[string]market.MetricRow)
	for _, row := range metricPayload.Rows {
		metricByCode[row.Code] = row
	}

	historical := limitPayload.HistoricalBackfill
	minuteReference := reportReferenceTime(snapshot, dataDate, historical)
	stocks := make([]PrepareStock, 0, len(currentRows))
	quality := map[string]int{}
	missingMetricCount := 0
	for _, row := range currentRows {
		metric, metricUsable, metricNote := metricForTargetDate(metricByCode[row.Code], dataDate)
		var oneWord *bool
		if historical {
			if metricUsable {
				value := metric.OneWord
				oneWord = &value
			}
		} else if value, ok := limitPayload.OneWord[row.Code]; ok {
			oneWord = value
		}
		var amountYuan *float64
		if metricUsable && metric.Last != nil {
			amountYuan = metric.Last.AmountYuan
		}
		if amountYuan == nil && row.AmountYi != nil {
			value := *row.AmountYi * 1e8
			amountYuan = &value
		}
		boardAmount, sealFund, ratio, overFloat := oneWordEvidence(row, oneWord, amountYuan)
		metricQuality := metric.Quality
		if metricQuality == "" {
			metricQuality = "unavailable"
		}
		quality[metricQuality]++
		dataNotes := make([]string, 0)
		if metricNote != "" {
			dataNotes = append(dataNotes, metricNote)
			if metricNote == missingTargetMetricNote {
				missingMetricCount++
			}
		}
		stocks = append(stocks, PrepareStock{
			Code:                  row.Code,
			Name:                  row.Name,
			Themes:                append([]string{}, row.Themes...),
			Industry:              row.EffectiveIndustry(),
			BoardCount:            row.BoardCount,
			ZtStat:                row.ZtStat,
			Price:                 row.Price,
			Pct:                   row.PctValue(),
			AmountYi:              row.AmountYi,
			FloatCapYi:            row.FloatCapYi,
			TotalCapYi:            row.TotalCapYi,
			TurnoverPct:           row.TurnoverPct,
			FirstSeal:             row.FirstSeal,
			LastSeal:              row.LastSeal,
			BreakCount:            row.Break(),
			SealFundYi:            sealFund,
			OneWord:               oneWord,
			BoardAmountYi:         boardAmount,
			SealFundRatioPct:      ratio,
			SealFundOverFloatPct:  overFloat,
			MinutesSinceFirstSeal: minutesSince(minuteReference, row.FirstSeal),
			MinutesSinceLastSeal:  minutesSince(minuteReference, row.LastSeal),
			IsReseal:              row.Break() != nil && *row.Break() > 0,
			Metrics:               metric,
			DataNotes:             dataNotes,
		})
	}

	quoteDate := limitPayload.QuoteDate
	quoteTime := limitPayload.QuoteTime
	if historical {
		quoteDate = nil
		quoteTime = nil
	}
	marketContext := buildMarketContext(limitPayload)
	if historical {
		marketContext.QuoteTime = nil
	}
	window := runWindowState(snapshot)
	contextName := runContext(snapshot)
	limitations := []string{
		"本脚本只汇总采集数据、派生指标、口径限制与数据质量，不设置阈值、评分或候选过滤",
		"数据报告只包含数据日期当日的涨停、炸板、跌停、题材与板块行情，不包含其他交易日数据",
		"全部当日涨停股均保留在数据报告中，不做候选取舍",
		"题材归属按当前口径，历史归属可能有变动",
		"筹码为日K+换手率推演值",
	}
	if quality["degraded"] > 0 {
		limitations = append(limitations, fmt.Sprintf("%d 只股票的换手率与筹码使用近似值，筹码结构只能作为降级证据", quality["degraded"]))
	}
	if historical {
		limitations = append(limitations,
			"历史回补：目标交易日早于最新行情日，行情时间未获取",
			"历史回补：个股量价、均线、涨跌与筹码按目标交易日日K截断",
			"历史回补：目标交易日题材板块行情未获取",
		)
	}
	if missingMetricCount > 0 {
		limitations = append(limitations, fmt.Sprintf("%d 只股票未获取到目标交易日日K", missingMetricCount))
	}
	if window == "off" && contextName != "收盘复盘" {
		limitations = append(limitations, "当前运行窗口为 off；数据为窗口外快照，需结合行情时间解读")
	}
	reportPath := BuildReportPath(dataDate)
	dataReportPath := BuildDataReportPath(dataDate)
	dataJSONPath := BuildDataJSONPath(dataDate)
	marketOverview := MarketOverview{
		ZtCount:      limitPayload.Overview.ZtCount,
		DtCount:      limitPayload.Overview.DtCount,
		ZbCount:      limitPayload.Overview.ZbCount,
		SealRatePct:  limitPayload.Overview.SealRatePct,
		BreakRatePct: marketContext.BreakRatePct,
		MaxBoard:     limitPayload.Overview.MaxBoard,
		TwoPlusCount: limitPayload.Overview.TwoPlusCount,
		BoardCounts:  limitPayload.Overview.BoardCounts,
	}
	return &PreparePayload{
		Schema:               "limit-report.market-data.v2",
		GeneratedAt:          snapshot.Format(time.RFC3339),
		RunWindow:            window,
		RunContext:           contextName,
		DataDate:             dataDate,
		HistoricalBackfill:   historical,
		ReportPath:           reportPath,
		DataReportPath:       dataReportPath,
		DataJSONPath:         dataJSONPath,
		QuoteDate:            quoteDate,
		QuoteTime:            quoteTime,
		DataScope:            dataScope,
		CurrentSource:        firstNonEmpty(limitPayload.Note, "东方财富 push2ex 涨停池 + 腾讯行情"),
		MarketContext:        marketContext,
		Market:               marketOverview,
		IndustryDist:         limitPayload.IndustryDist,
		ZbRows:               limitPayload.ZbAllRows,
		DtRows:               limitPayload.DtRows,
		MetricQualitySummary: quality,
		Themes:               themes,
		Stocks:               stocks,
		Limitations:          limitations,
	}, nil
}

func buildMarketContext(payload *limitup.LimitUpPayload) MarketContext {
	marketFloat := func(value int) *float64 {
		v := float64(value)
		return &v
	}
	var breakRate *float64
	if payload.Overview.ZtCount+payload.Overview.ZbCount > 0 {
		breakRate = market.Round(float64(payload.Overview.ZbCount)*100.0/
			float64(payload.Overview.ZtCount+payload.Overview.ZbCount), 2)
	}
	var currentMax *float64
	if payload.Overview.MaxBoard != nil {
		v := float64(*payload.Overview.MaxBoard)
		currentMax = &v
	}
	quoteTime := payload.QuoteTime
	return MarketContext{
		QuoteTime:       quoteTime,
		ZtCount:         marketFloat(payload.Overview.ZtCount),
		DtCount:         marketFloat(payload.Overview.DtCount),
		ZbCount:         marketFloat(payload.Overview.ZbCount),
		SealRatePct:     payload.Overview.SealRatePct,
		BreakRatePct:    breakRate,
		CurrentMaxBoard: currentMax,
		Note:            "仅汇总原始行情数据与派生比例，不做阈值比较、情绪定级或候选否决。",
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
