package comparison

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

func RenderMarkdown(c *Comparison) string {
	var b strings.Builder
	line := func(format string, args ...any) {
		b.WriteString(fmt.Sprintf(format, args...))
		b.WriteByte('\n')
	}
	table := func(headers []string, rows [][]string) {
		line("| %s |", strings.Join(headers, " | "))
		sep := make([]string, len(headers))
		for i := range sep {
			sep[i] = "---"
		}
		line("| %s |", strings.Join(sep, " | "))
		for _, row := range rows {
			cells := make([]string, len(row))
			for i := range row {
				cells[i] = markdownCell(row[i])
			}
			line("| %s |", strings.Join(cells, " | "))
		}
		line("")
	}

	line("# 涨停复盘多日数据对比 · %s 至 %s\n", c.StartDate, c.EndDate)
	line("生成时间：%s\n", c.GeneratedAt)
	line("输入报告：%d 份\n", len(c.Reports))
	if len(c.ThemeFilters) > 0 {
		line("题材过滤：%s\n", strings.Join(c.ThemeFilters, "、"))
	} else {
		line("题材过滤：无（输出输入报告中的全部题材）\n")
	}
	line("对比口径：只解析输入的单日数据报告；相邻日接力反馈由 CLI 按上一份报告的涨停股清单和下一日行情计算。\n")
	for _, note := range c.Notes {
		line("- %s", note)
	}
	b.WriteByte('\n')

	line("## 输入报告\n")
	reportRows := make([][]string, 0, len(c.Reports))
	for _, report := range c.Reports {
		reportRows = append(reportRows, []string{
			report.DataDate, report.Path, report.GeneratedAt, report.QuoteTime,
			report.RunContext, report.RunWindow,
			fmt.Sprintf("exact:%d、degraded:%d、unavailable:%d",
				report.MetricCounts["exact"], report.MetricCounts["degraded"], report.MetricCounts["unavailable"]),
			strings.Join(report.Limitations, "；"),
		})
	}
	table([]string{"数据日期", "报告路径", "执行时间", "行情时间", "运行口径", "窗口", "指标质量", "限制"}, reportRows)

	line("## 市场多日序列\n")
	marketRows := make([][]string, 0, len(c.MarketSeries))
	for _, point := range c.MarketSeries {
		marketRows = append(marketRows, []string{
			point.Date, strconv.Itoa(point.ZtCount), strconv.Itoa(point.DtCount),
			strconv.Itoa(point.ZbCount), formatPct(point.SealRatePct), formatPct(point.BreakRatePct),
			formatInt(point.MaxBoard), strconv.Itoa(point.TwoPlusCount),
			formatMapping(point.BoardCounts), point.QuoteTime,
		})
	}
	table([]string{"数据日期", "涨停", "跌停", "炸板", "封板率", "炸板率", "最高板", "2板及以上", "板数分布", "行情时间"}, marketRows)

	line("## 题材多日对比\n")
	themeRows := make([][]string, 0, len(c.ThemeSeries))
	for _, series := range c.ThemeSeries {
		themeRows = append(themeRows, []string{
			series.Theme, strconv.Itoa(series.ConsecutiveReportDays),
			fmt.Sprintf("%s（%d）", fallback(series.PreviousDate, "无"), series.PreviousCount),
			fmt.Sprintf("%s（%d）", fallback(series.LatestDate, "无"), series.LatestCount),
			signedInt(series.CountChange),
			fmt.Sprintf("%d→%d（%s）", series.PreviousMaxBoard, series.LatestMaxBoard, signedInt(series.MaxBoardChange)),
		})
	}
	if len(themeRows) == 0 {
		line("无\n")
	} else {
		table([]string{"题材", "连续出现报告数", "上次日期（家数）", "最新日期（家数）", "家数变化", "最高板变化"}, themeRows)
	}

	line("## 题材逐日序列\n")
	detailRows := make([][]string, 0)
	for _, series := range c.ThemeSeries {
		for _, point := range series.Points {
			detailRows = append(detailRows, []string{
				series.Theme, point.Date, strconv.Itoa(point.Count), strconv.Itoa(point.MaxBoard),
				formatMapping(point.BoardCounts), fallback(strings.Join(point.Codes, ","), "无"),
			})
		}
	}
	if len(detailRows) == 0 {
		line("无\n")
	} else {
		table([]string{"题材", "数据日期", "涨停家数", "最高板", "板数结构", "涨停代码"}, detailRows)
	}

	line("## 题材板块行情多日序列\n")
	sectorRows := make([][]string, 0, len(c.SectorSeries))
	for _, point := range c.SectorSeries {
		sectorRows = append(sectorRows, []string{
			point.Date, point.Code, point.Name, strings.Join(point.Themes, "、"),
			formatPctSigned(point.ChangePct), formatPctSigned(point.Change5Pct), formatPctSigned(point.Change10Pct),
			formatPct(point.TurnoverPct), formatYi(point.AmountYi), formatYiSigned(point.MainInflowYi),
			fmt.Sprintf("%s/%s", formatInt(point.UpCount), formatInt(point.DownCount)),
			point.LeaderName, formatPctSigned(point.LeaderChangePct), point.QuoteTime,
			formatStringMap(point.FieldQuality),
		})
	}
	if len(sectorRows) == 0 {
		line("无\n")
	} else {
		table([]string{"数据日期", "板块代码", "板块名称", "匹配题材", "今日", "5日", "10日", "换手", "成交额", "主力净流入", "涨/跌家数", "领涨股", "领涨股涨跌", "行情时间", "字段质量"}, sectorRows)
	}

	line("## 相邻日接力反馈\n")
	if len(c.Feedback) == 0 {
		line("未生成。\n")
	} else {
		for _, pair := range c.Feedback {
			line("### %s → %s\n", pair.PreviousDate, pair.CurrentDate)
			s := pair.Summary
			line("#### 上一交易日涨停今日表现\n")
			table(
				[]string{"状态", "总样本", "有效开盘", "未撮合", "行情缺失", "停牌", "高开", "平开", "低开", "平均开盘", "中位开盘", "涨停", "上涨", "平", "下跌", "跌停", "平均涨跌"},
				[][]string{{
					fallback(s.Status, "未获取"), strconv.Itoa(s.Sample), strconv.Itoa(s.Quoted),
					strconv.Itoa(s.Unmatched), strconv.Itoa(s.MissingQuote), strconv.Itoa(s.Suspended),
					formatInt(s.UpOpen), formatInt(s.FlatOpen), formatInt(s.DownOpen),
					formatPctSigned(s.AvgGapPct), formatPctSigned(s.MedianGapPct),
					strconv.Itoa(s.LimitUp), strconv.Itoa(s.Up), strconv.Itoa(s.Flat),
					strconv.Itoa(s.Down), strconv.Itoa(s.LimitDown), formatPctSigned(s.AvgPct),
				}},
			)

			line("#### 分模式反馈\n")
			modeRows := make([][]string, 0, len(pair.Modes))
			for _, row := range pair.Modes {
				modeRows = append(modeRows, []string{
					row.Mode, strconv.Itoa(row.Sample), strconv.Itoa(row.Suspended),
					strconv.Itoa(row.Promoted), formatPct(row.PromotionRatePct),
					strconv.Itoa(row.HighOpen), formatPct(row.HighOpenRatePct),
					formatPctSigned(row.AvgOpenPct), formatPctSigned(row.AvgClosePct),
				})
			}
			table([]string{"模式", "样本", "停牌", "今日晋级", "晋级率", "高开家数", "高开率", "平均开盘", "平均收盘"}, modeRows)

			line("#### 上一交易日最高板今日状态\n")
			highestRows := make([][]string, 0, len(pair.HighestStocks))
			for _, row := range pair.HighestStocks {
				highestRows = append(highestRows, []string{
					strconv.Itoa(row.BoardCount), fmt.Sprintf("%s（%s）", row.Name, row.Code),
					row.Industry, row.OpenStatus, row.OpenClass, formatPctSigned(row.GapPct),
					formatPctSigned(row.TodayPct), row.CloseState, yesNo(row.ContinueLimit), yesNo(row.Suspended),
				})
			}
			if len(highestRows) == 0 {
				line("未获取最高板股票。\n")
			} else {
				table([]string{"板数", "股票", "行业", "开盘状态", "开盘分类", "开盘差", "今日涨跌", "收盘状态", "继续涨停", "停牌"}, highestRows)
			}

			line("#### 明细\n")
			detailRows := make([][]string, 0, len(pair.Rows))
			for _, row := range pair.Rows {
				detailRows = append(detailRows, []string{
					row.Code, row.Name, row.Industry, formatInt(row.BoardCount),
					row.OpenStatus, row.OpenClass, formatPctSigned(row.GapPct),
					formatPctSigned(row.TodayPct), row.CloseState, yesNo(row.ContinueLimit),
					yesNo(row.Suspended),
				})
			}
			table([]string{"代码", "名称", "行业", "板数", "开盘状态", "开盘分类", "开盘差", "今日涨跌", "收盘状态", "继续涨停", "停牌"}, detailRows)
			for _, note := range pair.Notes {
				line("- %s", note)
			}
			b.WriteByte('\n')
		}
	}

	line("不构成投资建议")
	return b.String()
}

func markdownCell(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "未获取"
	}
	return strings.ReplaceAll(value, "|", "/")
}

func formatInt(value *int) string {
	if value == nil {
		return "未获取"
	}
	return strconv.Itoa(*value)
}

func formatPct(value *float64) string {
	if value == nil {
		return "未获取"
	}
	return fmt.Sprintf("%.2f%%", *value)
}

func formatPctSigned(value *float64) string {
	if value == nil {
		return "未获取"
	}
	return fmt.Sprintf("%+.2f%%", *value)
}

func formatYi(value *float64) string {
	if value == nil {
		return "未获取"
	}
	return fmt.Sprintf("%.2f亿", *value)
}

func formatYiSigned(value *float64) string {
	if value == nil {
		return "未获取"
	}
	return fmt.Sprintf("%+.2f亿", *value)
}

func formatMapping(values map[string]int) string {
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

func formatStringMap(values map[string]string) string {
	if len(values) == 0 {
		return "未获取"
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+values[key])
	}
	return strings.Join(parts, "；")
}

func signedInt(value int) string {
	if value > 0 {
		return fmt.Sprintf("+%d", value)
	}
	return strconv.Itoa(value)
}

func fallback(value, empty string) string {
	if strings.TrimSpace(value) == "" {
		return empty
	}
	return value
}

func yesNo(value bool) string {
	if value {
		return "是"
	}
	return "否"
}
