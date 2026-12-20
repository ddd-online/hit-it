package prepare

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/market"
)

func fmtText(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || value == "-" || value == "未提供" {
		return "未获取"
	}
	return value
}

func fmtRelativePath(value string) string {
	if value == "" {
		return "未获取"
	}
	if filepath.IsAbs(value) {
		if wd, err := os.Getwd(); err == nil {
			if relative, relErr := filepath.Rel(wd, value); relErr == nil {
				return filepath.ToSlash(relative)
			}
		}
	}
	return filepath.ToSlash(value)
}

func fmtFloat(value *float64, digits int, signed bool) string {
	if value == nil {
		return "未获取"
	}
	layout := "%." + strconv.Itoa(digits) + "f"
	if signed {
		layout = "%+." + strconv.Itoa(digits) + "f"
	}
	return fmt.Sprintf(layout, *value)
}

func fmtInt(value *int) string {
	if value == nil {
		return "未获取"
	}
	return strconv.Itoa(*value)
}

func fmtIntValue(value int) string {
	return strconv.Itoa(value)
}

func fmtPct(value *float64, digits int, signed bool) string {
	text := fmtFloat(value, digits, signed)
	if text == "未获取" {
		return text
	}
	return text + "%"
}

func fmtYi(value *float64, signed bool) string {
	text := fmtFloat(value, 2, signed)
	if text == "未获取" {
		return text
	}
	return text + "亿"
}

func fmtBool(value *bool) string {
	if value == nil {
		return "未获取"
	}
	if *value {
		return "是"
	}
	return "否"
}

func fmtList(values []string) string {
	if len(values) == 0 {
		return "无"
	}
	return strings.Join(values, "、")
}

func fmtCodeList(values []string) string {
	if len(values) == 0 {
		return "无"
	}
	return strings.Join(values, ",")
}

func fmtQuoteDateTime(quoteDate, quoteTime *string) string {
	parts := make([]string, 0, 2)
	if quoteDate != nil && strings.TrimSpace(*quoteDate) != "" {
		parts = append(parts, strings.TrimSpace(*quoteDate))
	}
	if quoteTime != nil && strings.TrimSpace(*quoteTime) != "" {
		parts = append(parts, strings.TrimSpace(*quoteTime))
	}
	if len(parts) == 0 {
		return "未获取"
	}
	return strings.Join(parts, " ")
}

func fmtMappingInt(values map[string]int) string {
	if len(values) == 0 {
		return "无"
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s:%d", key, values[key]))
	}
	return strings.Join(parts, "、")
}

func markdownTable(headers []string, rows [][]string) []string {
	lines := []string{
		"| " + strings.Join(headers, " | ") + " |",
		"| " + strings.Join(repeatString("---", len(headers)), " | ") + " |",
	}
	for _, row := range rows {
		lines = append(lines, "| "+strings.Join(row, " | ")+" |")
	}
	return lines
}

func repeatString(value string, count int) []string {
	out := make([]string, count)
	for i := range out {
		out[i] = value
	}
	return out
}

func WriteDataReport(payload *PreparePayload, sectorSnapshot *SectorSnapshot, baseDir string) (string, error) {
	path := BuildDataReportPath(payload.DataDate)
	jsonPath := BuildDataJSONPath(payload.DataDate)
	if baseDir != "" {
		path = filepath.Join(baseDir, "report", "涨停复盘", "数据", payload.DataDate+".md")
		jsonPath = filepath.Join(baseDir, "report", "涨停复盘", "数据", "JSON", payload.DataDate+".json")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	text := RenderDataReport(payload, sectorSnapshot)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		return "", err
	}
	filePayload := *payload
	filePayload.DataReportPath = path
	filePayload.DataJSONPath = jsonPath
	filePayload.Themes = make([]ThemeSummary, 0, len(payload.Themes))
	for _, theme := range payload.Themes {
		if theme.MaxBoard != 1 {
			filePayload.Themes = append(filePayload.Themes, theme)
		}
	}
	archive := DataFile{
		Schema:         "limit-report.data-file.v1",
		Payload:        filePayload,
		SectorSnapshot: sectorSnapshot,
	}
	raw, err := json.MarshalIndent(archive, "", "  ")
	if err != nil {
		return "", err
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(filepath.Dir(jsonPath), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(jsonPath, raw, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func RenderDataReport(payload *PreparePayload, sectorSnapshot *SectorSnapshot) string {
	var b strings.Builder
	line := func(format string, args ...any) {
		b.WriteString(fmt.Sprintf(format, args...))
		b.WriteByte('\n')
	}
	appendLines := func(lines []string) {
		for _, item := range lines {
			b.WriteString(item)
			b.WriteByte('\n')
		}
	}

	line("# A 股涨停复盘数据报告 · %s\n", payload.DataDate)
	line("数据日期：%s\n", payload.DataDate)
	line("执行时间：%s\n", fmtText(payload.GeneratedAt))
	line("行情时间：%s\n", fmtQuoteDateTime(payload.QuoteDate, payload.QuoteTime))
	line("运行口径：%s（%s）\n", fmtText(payload.RunContext), fmtText(payload.RunWindow))
	line("数据范围：%s\n", fmtText(payload.DataScope))

	// 数据范围与限制
	line("## 数据范围与限制\n")
	line("- 数据日期口径：仅 %s 当日的涨停、炸板、跌停、题材与板块行情；不包含其他交易日数据", payload.DataDate)
	line("- 当前数据报告路径：%s\n", fmtRelativePath(payload.DataReportPath))
	if sectorSnapshot != nil && sectorSnapshot.QuoteTime != nil {
		line("- 板块行情时间：%s", textOr(sectorSnapshot.QuoteTime))
	} else {
		line("- 板块行情时间：未获取")
	}
	line("- 个股指标质量：%s", fmtMappingInt(payload.MetricQualitySummary))
	limitations := make([]string, 0, len(payload.Limitations)+2)
	for _, item := range payload.Limitations {
		if cleaned := sanitizeDataText(item); cleaned != "" {
			limitations = append(limitations, cleaned)
		}
	}
	if sectorSnapshot == nil || len(sectorSnapshot.Rows) == 0 {
		missingSectorNote := false
		for _, item := range limitations {
			if strings.Contains(item, "题材板块行情未获取") {
				missingSectorNote = true
				break
			}
		}
		if !missingSectorNote {
			limitations = append(limitations, "题材板块行情未获取")
		}
	} else if sectorHasMissing10(sectorSnapshot) {
		limitations = append(limitations, "题材板块 10 日涨幅存在未获取项")
	}
	limitations = uniqueStrings(limitations)
	if len(limitations) == 0 {
		line("- 数据限制：无\n")
	} else {
		line("- 数据限制：")
		for _, item := range limitations {
			line("  - %s", item)
		}
		b.WriteByte('\n')
	}

	// 市场概览
	line("## 市场概览\n")
	appendLines(markdownTable(
		[]string{"指标", "当日"},
		[][]string{
			{"涨停家数", fmtIntValue(payload.Market.ZtCount)},
			{"跌停家数", fmtIntValue(payload.Market.DtCount)},
			{"炸板家数", fmtIntValue(payload.Market.ZbCount)},
			{"封板率", fmtPct(payload.Market.SealRatePct, 2, false)},
			{"炸板率", fmtPct(payload.MarketContext.BreakRatePct, 2, false)},
			{"最高板", fmtInt(payload.Market.MaxBoard)},
			{"2 板及以上", fmtIntValue(payload.Market.TwoPlusCount)},
		},
	))
	line("")
	line("- 板数分布：%s", fmtMappingInt(payload.Market.BoardCounts))
	line("- 行情时间：%s\n", textOr(payload.QuoteTime))

	// 行业统计
	line("## 行业统计\n")
	line("### 行业涨停分布\n")
	distRows := make([][]string, 0, len(payload.IndustryDist))
	for _, row := range payload.IndustryDist {
		distRows = append(distRows, []string{fmtText(row.Industry), fmtIntValue(row.Count), fmtPct(&row.Pct, 2, false)})
	}
	appendLines(markdownTable([]string{"行业", "涨停家数", "占比"}, distRows))
	line("\n### 炸板池\n")
	if len(payload.ZbRows) > 0 {
		rows := make([][]string, 0, len(payload.ZbRows))
		for _, row := range payload.ZbRows {
			rows = append(rows, []string{fmtText(row.Code), fmtText(row.Name), fmtFloat(row.Price, 2, false),
				fmtPct(row.PctValue(), 2, true), fmtInt(row.Break()), fmtText(row.ZtStat), fmtYi(row.AmountYi, false),
				fmtPct(row.TurnoverPct, 2, false), fmtText(row.FirstSeal), fmtText(row.LastSeal), fmtText(row.Industry)})
		}
		appendLines(markdownTable([]string{"代码", "名称", "现价", "涨跌幅", "开板次数", "涨停统计", "成交额", "换手", "首封", "末封", "行业"}, rows))
	} else {
		line("无")
	}
	line("\n### 跌停池\n")
	if len(payload.DtRows) > 0 {
		rows := make([][]string, 0, len(payload.DtRows))
		for _, row := range payload.DtRows {
			rows = append(rows, []string{fmtText(row.Code), fmtText(row.Name), fmtFloat(row.Price, 2, false),
				fmtPct(row.PctValue(), 2, true), fmtYi(row.AmountYi, false), fmtPct(row.TurnoverPct, 2, false), fmtText(row.Industry)})
		}
		appendLines(markdownTable([]string{"代码", "名称", "现价", "涨跌幅", "成交额", "换手", "行业"}, rows))
	} else {
		line("无")
	}
	b.WriteByte('\n')

	// 题材聚合
	line("## 题材聚合\n")
	themeRows := make([][]string, 0, len(payload.Themes))
	for _, row := range payload.Themes {
		if row.MaxBoard == 1 {
			continue
		}
		themeRows = append(themeRows, []string{
			fmtText(row.Theme), fmtIntValue(row.Count), fmtIntValue(row.MaxBoard),
			fmtMappingInt(row.BoardCounts), fmtCodeList(row.Codes),
		})
	}
	appendLines(markdownTable([]string{"题材", "当日涨停", "最高板", "板数结构", "涨停代码"}, themeRows))
	b.WriteByte('\n')

	// 题材板块行情
	line("## 题材板块行情\n")
	if sectorSnapshot != nil && len(sectorSnapshot.Rows) > 0 {
		line("- 行情时间：%s", textOr(sectorSnapshot.QuoteTime))
		if len(sectorSnapshot.FieldQuality) > 0 {
			qualities := make([]string, 0, len(sectorSnapshot.FieldQuality))
			keys := make([]string, 0, len(sectorSnapshot.FieldQuality))
			for key := range sectorSnapshot.FieldQuality {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				qualities = append(qualities, key+"="+sectorSnapshot.FieldQuality[key].Status)
			}
			line("- 字段质量：%s", strings.Join(qualities, "；"))
		}
		if sectorHasMissing10(sectorSnapshot) {
			line("- 限制：部分题材 10 日涨幅未获取")
		}
		line("")
		rows := make([][]string, 0, len(sectorSnapshot.Rows))
		for _, item := range sectorSnapshot.Rows {
			row := item.Row
			rows = append(rows, []string{
				fmtList(item.MatchedThemes), fmtText(row.Code), fmtText(row.Name), fmtPct(row.ChangePct, 2, true),
				fmtPct(row.Change5Pct, 2, true), fmtPct(row.Change10Pct, 2, true), fmtPct(row.TurnoverPct, 2, false),
				fmtYi(row.AmountYi, false), fmtYi(row.MainInflowYi, true),
				fmtFloat(row.UpCount, 0, false) + "/" + fmtFloat(row.DownCount, 0, false), fmtText(row.LeaderName),
				fmtPct(row.LeaderChangePct, 2, true),
			})
		}
		appendLines(markdownTable([]string{"匹配题材", "板块代码", "板块名称", "今日", "5日", "10日", "换手", "成交额", "主力净流入", "涨/跌家数", "领涨股", "领涨股涨跌"}, rows))
		line("\n- 未匹配到板块的题材：%s", fmtList(sectorSnapshot.UnmatchedThemes))
	} else {
		line("未获取\n")
	}
	b.WriteByte('\n')

	// 个股清单
	line("## 当日涨停股清单\n")
	stockRows := make([][]string, 0, len(payload.Stocks))
	for _, row := range payload.Stocks {
		stockRows = append(stockRows, []string{
			fmtText(row.Code), fmtText(row.Name), fmtText(row.Industry), fmtInt(row.BoardCount),
			fmtText(row.ZtStat), fmtFloat(row.Price, 2, false), fmtPct(row.Pct, 2, true),
			fmtYi(row.AmountYi, false), fmtYi(row.FloatCapYi, false), fmtPct(row.TurnoverPct, 2, false),
			fmtText(row.FirstSeal), fmtText(row.LastSeal), fmtInt(row.BreakCount), fmtYi(row.SealFundYi, false),
			fmtList(row.Themes),
		})
	}
	appendLines(markdownTable([]string{"代码", "名称", "行业", "板数", "涨停统计", "现价", "涨幅", "成交额", "流通市值", "换手", "首封", "末封", "开板", "封单", "题材"}, stockRows))
	b.WriteByte('\n')

	line("## 个股量价与趋势\n")
	trendRows := make([][]string, 0, len(payload.Stocks))
	for _, row := range payload.Stocks {
		last := market.MetricLast{}
		if row.Metrics.Last != nil {
			last = *row.Metrics.Last
		}
		trendRows = append(trendRows, []string{
			fmtText(row.Code), fmtText(row.Name), fmtFloat(last.Open, 2, false), fmtFloat(last.High, 2, false),
			fmtFloat(last.Low, 2, false), fmtFloat(last.Close, 2, false), fmtFloat(last.Volume, 0, false),
			fmtYi(amountYi(last.AmountYuan), false), fmtPct(last.TurnoverPct, 2, false),
			fmtPct(row.Metrics.OpenGapPct, 2, true), fmtPct(row.Metrics.LowGapPct, 2, true),
			fmtFloat(row.Metrics.VolumeRatio5d, 2, false),
			fmtPct(row.Metrics.ReturnsPct["5d"], 2, true), fmtPct(row.Metrics.ReturnsPct["10d"], 2, true),
			fmtPct(row.Metrics.ReturnsPct["20d"], 2, true),
			fmtFloat(row.Metrics.MA["5"], 3, false), fmtFloat(row.Metrics.MA["10"], 3, false), fmtFloat(row.Metrics.MA["20"], 3, false),
			fmtText(row.Metrics.Quality),
			fmtList(mergeReportNotes(row.Metrics.Limitations, row.DataNotes)),
		})
	}
	appendLines(markdownTable([]string{"代码", "名称", "开盘", "最高", "最低", "收盘", "成交量", "成交额", "换手", "开盘差", "最低差", "5日量比", "5日涨跌", "10日涨跌", "20日涨跌", "MA5", "MA10", "MA20", "指标质量", "数据说明"}, trendRows))
	b.WriteByte('\n')

	line("## 个股筹码推演\n")
	chipRows := make([][]string, 0, len(payload.Stocks))
	for _, row := range payload.Stocks {
		if row.Metrics.Chips == nil {
			chipRows = append(chipRows, []string{
				fmtText(row.Code), fmtText(row.Name), "未获取", "未获取", "未获取", "未获取",
				"未获取", "未获取", "未获取", "未获取", "未获取", "未获取", fmtText(row.Metrics.Quality),
			})
			continue
		}
		chip := *row.Metrics.Chips
		chipRows = append(chipRows, []string{
			fmtText(row.Code), fmtText(row.Name), fmtFloat(&chip.AvgCost, 3, false), fmtFloat(&chip.PeakPrice, 3, false),
			fmtFloat(&chip.Cost70Low, 3, false), fmtFloat(&chip.Cost70High, 3, false),
			fmtPct(chip.Concentration70Pct, 2, false), fmtFloat(&chip.Cost90Low, 3, false),
			fmtFloat(&chip.Cost90High, 3, false), fmtPct(chip.Concentration90Pct, 2, false),
			fmtPct(&chip.ProfitRatioPct, 2, false), fmtPct(chip.AboveAvgPct, 2, true), fmtText(row.Metrics.Quality),
		})
	}
	appendLines(markdownTable([]string{"代码", "名称", "平均成本", "筹码峰", "70%成本低", "70%成本高", "70%集中度", "90%成本低", "90%成本高", "90%集中度", "获利盘", "高于均价", "指标质量"}, chipRows))
	b.WriteByte('\n')

	line("## 一字板原始字段\n")
	oneWordRows := make([][]string, 0, len(payload.Stocks))
	for _, row := range payload.Stocks {
		oneWordRows = append(oneWordRows, []string{
			fmtText(row.Code), fmtText(row.Name), fmtBool(row.OneWord), fmtYi(row.BoardAmountYi, false),
			fmtYi(row.SealFundYi, false), fmtPct(row.SealFundRatioPct, 2, false), fmtPct(row.SealFundOverFloatPct, 2, false),
		})
	}
	appendLines(markdownTable([]string{"代码", "名称", "一字板", "板上成交额", "封单", "封单/成交额", "封单/流通市值"}, oneWordRows))
	b.WriteByte('\n')

	line("## 数据质量与缺口\n")
	line("- exact：%d", payload.MetricQualitySummary["exact"])
	line("- degraded：%d", payload.MetricQualitySummary["degraded"])
	line("- unavailable：%d", payload.MetricQualitySummary["unavailable"])
	line("\n- 筹码为日K与换手率推演值，不是券商原始筹码。")
	line("- 盘中运行的数据为盘中部分量，需结合行情时间解释。")
	line("- 真实 0 与未获取分开记录。\n")
	return b.String()
}

func sectorHasMissing10(snapshot *SectorSnapshot) bool {
	if snapshot == nil {
		return false
	}
	for _, item := range snapshot.Rows {
		if item.Row.Change10Pct == nil {
			return true
		}
	}
	return false
}

func mergeReportNotes(limitations, notes []string) []string {
	out := make([]string, 0, len(limitations)+len(notes))
	seen := make(map[string]bool)
	for _, value := range append(append([]string{}, limitations...), notes...) {
		cleaned := sanitizeDataText(value)
		if cleaned == "" || cleaned == "无" || seen[cleaned] {
			continue
		}
		seen[cleaned] = true
		out = append(out, cleaned)
	}
	return out
}

func sanitizeDataText(value string) string {
	text := strings.TrimSpace(value)
	if text == "" || text == "无" {
		return text
	}
	switch {
	case strings.Contains(text, "换手率按当前流通股本近似"):
		return "换手率采用近似口径，筹码为推演值"
	case strings.Contains(text, "换手率未获取"):
		return "换手率未获取"
	case strings.Contains(text, "f160") && strings.Contains(text, "f109"):
		return "10 日涨幅字段质量不可用，已写“未获取”"
	case strings.Contains(text, "F10"):
		return "题材归属按当前口径，历史归属可能有变动"
	}
	text = strings.ReplaceAll(text, "来源限制", "口径限制")
	text = strings.ReplaceAll(text, "跨源", "跨口径")
	if strings.Contains(text, "数据源") || strings.Contains(text, "东方财富") ||
		strings.Contains(text, "腾讯") || strings.Contains(text, "push2") ||
		strings.Contains(text, "source") {
		return "数据口径受限"
	}
	return text
}

func textOr(value *string) string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return "未获取"
	}
	return *value
}

func amountYi(amountYuan *float64) *float64 {
	if amountYuan == nil {
		return nil
	}
	value := *amountYuan / 1e8
	return &value
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}
