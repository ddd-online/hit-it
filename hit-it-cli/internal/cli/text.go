package cli

import (
	"fmt"
	"strings"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/limitup"
	"github.com/ddd-online/hit-it/hit-it-cli/internal/market"
	"github.com/ddd-online/hit-it/hit-it-cli/internal/prepare"
	"github.com/ddd-online/hit-it/hit-it-cli/internal/sector"
)

func fnum(value *float64, digits int) string {
	if value == nil {
		return "-"
	}
	return fmt.Sprintf("%.*f", digits, *value)
}

func fintp(value *int) string {
	if value == nil {
		return "-"
	}
	return fmt.Sprint(*value)
}

func fpct(value *float64, digits int, signed bool) string {
	if value == nil {
		return "-"
	}
	if signed {
		return fmt.Sprintf("%+.*f%%", digits, *value)
	}
	return fmt.Sprintf("%.*f%%", digits, *value)
}

func fbool(value *bool) string {
	if value == nil {
		return "-"
	}
	if *value {
		return "是"
	}
	return "否"
}

func renderPrepareText(payload *prepare.PreparePayload) {
	fmt.Println(strings.Repeat("=", 100))
	fmt.Printf("hit-it-cli 涨停复盘数据上下文 · %s · 行情 %s %s · 快照 %s\n",
		payload.DataDate, strOrDash(payload.QuoteDate), strOrDash(payload.QuoteTime), payload.GeneratedAt)
	fmt.Printf("决策报告：%s\n", payload.ReportPath)
	fmt.Printf("数据报告：%s\n", payload.DataReportPath)
	fmt.Printf("数据范围：%s\n", payload.DataScope)
	fmt.Println(strings.Repeat("=", 100))
	fmt.Printf("市场：涨停 %d / 跌停 %d / 炸板 %d / 封板率 %s\n",
		payload.Market.ZtCount, payload.Market.DtCount, payload.Market.ZbCount,
		fpct(payload.Market.SealRatePct, 1, false))
	fmt.Printf("连板高度：最高 %s 板 / 2板及以上 %d 家 / 板数分布 %v\n",
		fintp(payload.Market.MaxBoard), payload.Market.TwoPlusCount, payload.Market.BoardCounts)
	fmt.Printf("\n题材聚合（全量）：%d 个\n", len(payload.Themes))
	fmt.Printf("%-28s %8s %8s %10s\n", "题材", "当日", "最高板", "板数结构")
	for _, row := range payload.Themes {
		fmt.Printf("%-28s %8d %8d %10s\n", row.Theme, row.Count, row.MaxBoard, fmt.Sprint(row.BoardCounts))
	}
	fmt.Printf("\n当日涨停股（全量）：%d 只\n", len(payload.Stocks))
	fmt.Printf("%-10s %-8s %4s %-8s %8s %8s %8s\n", "代码", "名称", "板", "首封", "换手%", "5日量比", "获利盘%")
	for _, row := range payload.Stocks {
		volumeRatio, profit := "-", "-"
		if row.Metrics.VolumeRatio5d != nil {
			volumeRatio = fnum(row.Metrics.VolumeRatio5d, 2)
		}
		if row.Metrics.Chips != nil {
			profit = fmt.Sprintf("%.2f", row.Metrics.Chips.ProfitRatioPct)
		}
		fmt.Printf("%-10s %-8s %4s %-8s %8s %8s %8s\n",
			row.Code, truncateRunes(row.Name, 6), fintp(row.BoardCount), row.FirstSeal,
			fnum(row.TurnoverPct, 2), volumeRatio, profit)
	}
	for _, note := range payload.Limitations {
		fmt.Printf("注：%s\n", note)
	}
}

func renderLimitUpText(payload *limitup.LimitUpPayload) {
	fmt.Printf("# 涨停板数据报告（数据日期 %s · 行情日期 %s · 快照 %s）\n",
		payload.BaseDate, strOrDash(payload.QuoteDate), strOrDash(payload.QuoteTime))
	fmt.Printf("今日：涨停 %d / 跌停 %d / 炸板 %d / 封板率 %s / 最高板 %s\n",
		payload.Overview.ZtCount, payload.Overview.DtCount, payload.Overview.ZbCount,
		fpct(payload.Overview.SealRatePct, 1, false), fintp(payload.Overview.MaxBoard))
	fmt.Printf("昨日：涨停 %d / 跌停 %s / 炸板 %s\n",
		payload.Overview.PrevZtCount, fintp(payload.Overview.PrevDtCount), fintp(payload.Overview.PrevZbCount))
	fmt.Printf("昨日涨停今日：%s，高开 %s / 平开 %s / 低开 %s，平均开盘 %s\n",
		payload.YesterdayOpenClose.Overall.Status, fintp(payload.YesterdayOpenClose.Overall.UpOpen),
		fintp(payload.YesterdayOpenClose.Overall.FlatOpen), fintp(payload.YesterdayOpenClose.Overall.DownOpen),
		fpct(payload.YesterdayOpenClose.Overall.AvgGapPct, 2, true))
	fmt.Println("\n连板高度与最高板")
	for _, row := range payload.BoardLevels {
		fmt.Printf("%s %s %s(%s) 首封 %s 换手 %s 封单 %s\n",
			row.Code, row.Name, fintp(row.BoardCount), row.ZtStat, row.FirstSeal,
			fpct(row.TurnoverPct, 2, false), fyi(row.SealYi()))
	}
	fmt.Println("\n分行业晋级与炸板")
	for _, row := range payload.IndustryPromotion {
		fmt.Printf("%s 昨日%d 今日%d 晋级%d 晋级率%s 炸板率%s\n",
			row.Industry, row.PrevZtCount, row.TodayZtCount, row.PromoteCount,
			fpct(row.PromoteRatePct, 1, false), fpct(row.BreakRatePct, 1, false))
	}
	fmt.Printf("\n涨停池全量：%d 只；炸板 %d；跌停 %d\n", len(payload.ZtRows), len(payload.ZbAllRows), len(payload.DtRows))
	for _, row := range payload.ZtRows {
		fmt.Printf("%-10s %-8s %4s %-8s %8s %8s\n",
			row.Code, truncateRunes(row.Name, 6), fintp(row.BoardCount), row.FirstSeal,
			fpct(row.PctValue(), 2, true), fnum(row.TurnoverPct, 2))
	}
}

func renderHistoryText(payload *limitup.HistoryPayload) {
	fmt.Printf("A股历史涨停池 · %s（%s）\n", payload.Date, payload.Source)
	if len(payload.Rows) == 0 {
		fmt.Println("数据未获取")
		return
	}
	fmt.Printf("%-10s %-10s %8s %8s %8s %-12s %s\n", "代码", "名称", "现价", "涨幅%", "换手%", "窗口统计", "题材原因")
	for _, row := range payload.Rows {
		fmt.Printf("%-10s %-10s %8s %8s %8s %-12s %s\n",
			row.Code, truncateRunes(row.Name, 8), fnum(row.Price, 2),
			fnum(row.ChangePct, 2), fnum(row.TurnoverPct, 2),
			fmt.Sprint(row.BoardWindow), strOrDash(row.ReasonText))
	}
	fmt.Printf("总计：%d 只\n", len(payload.Rows))
}

func renderStockMetricsText(payload market.MetricsPayload) {
	fmt.Printf("批量个股指标 · 数据日期 %s\n", strOrDash(payload.DataDate))
	fmt.Printf("%-10s %8s %8s %8s %8s %8s %8s\n", "代码", "现价", "5日%", "10日%", "20日%", "MA20", "获利盘%")
	for _, row := range payload.Rows {
		if row.Error != "" {
			fmt.Printf("%-10s %s\n", row.Code, row.Error)
			continue
		}
		closePrice, profit := "-", "-"
		if row.Last != nil {
			closePrice = fnum(row.Last.Close, 2)
		}
		if row.Chips != nil {
			profit = fmt.Sprintf("%.2f", row.Chips.ProfitRatioPct)
		}
		fmt.Printf("%-10s %8s %8s %8s %8s %8s %8s\n",
			row.Code, closePrice, fpct(row.ReturnsPct["5d"], 2, true),
			fpct(row.ReturnsPct["10d"], 2, true), fpct(row.ReturnsPct["20d"], 2, true),
			fnum(row.MA["20"], 2), profit)
	}
}

func renderConceptsText(codes []string, concepts map[string][]market.Concept) {
	for _, code := range codes {
		fmt.Printf("%s:\n", code)
		for _, row := range concepts[code] {
			precision := "宽口径"
			if row.IsPrecise {
				precision = "精确"
			}
			fmt.Printf("  %s %s（%s）\n", strOrDash(row.BoardCode), strOrDash(row.BoardName), precision)
		}
	}
}

func renderStructureText(payload *market.StructurePayload) {
	fmt.Printf("%s (%s) · 数据日期 %s\n", payload.Name, payload.Code, payload.DataDate)
	fmt.Printf("股东户数：%d 条；题材：%d 条\n", len(payload.Holders), len(payload.Concepts))
	if payload.Chips != nil {
		chip := payload.Chips
		fmt.Printf("平均成本 %.3f 筹码峰 %.3f 现价 %.3f 获利盘 %.2f%% 样本 %d 日\n",
			chip.AvgCost, chip.PeakPrice, chip.CurrentPrice, chip.ProfitRatioPct, chip.SampleDays)
		fmt.Printf("70%%成本 %.3f-%.3f 集中度 %s；90%%成本 %.3f-%.3f 集中度 %s\n",
			chip.Cost70Low, chip.Cost70High, fpct(chip.Concentration70Pct, 2, false),
			chip.Cost90Low, chip.Cost90High, fpct(chip.Concentration90Pct, 2, false))
	} else {
		fmt.Println("筹码分布：未获取")
	}
	for _, note := range payload.Limitations {
		fmt.Printf("注：%s\n", note)
	}
}

func renderNewsText(payload *market.NewsPayload) {
	fmt.Printf("公司新闻与公告 · %s（%s）\n", payload.Name, payload.Code)
	fmt.Printf("新闻（%d）：\n", len(payload.News))
	for _, item := range payload.News {
		fmt.Printf("  %s  %s\n", item.Time, item.Title)
	}
	fmt.Printf("公告（%d）：\n", len(payload.Announcements))
	for _, item := range payload.Announcements {
		fmt.Printf("  %s  [%s] %s\n", item.Date, item.Type, item.Title)
	}
}

func renderCapitalFlowText(payload *market.CapitalFlowPayload) {
	fmt.Printf("个股资金流向 · %s（%s）\n", strOrZero(payload.Name), payload.Code)
	if payload.LatestDay != nil {
		fmt.Printf("最新交易日 %s：主力净流入 %s 万元（部分日：%v）\n",
			strOrDash(payload.LatestDay.Date), fnum(payload.LatestDay.Main, 0),
			payload.LatestDay.IsPartialDay)
	} else {
		fmt.Println("最新交易日明细：无数据")
	}
	fmt.Printf("近5日主力净流入（%d 日，完整：%v）：\n", payload.Main5dAvailableDays, payload.Main5dComplete)
	for _, row := range payload.Main5d {
		fmt.Printf("  %s  %s 万元\n", row.Date, fnum(row.Main, 0))
	}
	fmt.Println(payload.Note)
	for _, note := range payload.Limitations {
		fmt.Printf("注：%s\n", note)
	}
}

func renderQuoteText(code string, payload *market.QuotePayload) {
	q := payload.Quote
	fmt.Printf("==============================================================\n")
	fmt.Printf("%s (%s) · 数据时间 %s\n", q.Name, code, market.FormatDateTime(q.DateTime))
	fmt.Printf("==============================================================\n")
	fmt.Printf("现价 %s  涨跌 %s (%s%%)  昨收 %s\n", fnum(q.Price, 2), fnum(q.Change, 2), fnum(q.ChangePct, 2), fnum(q.PrevClose, 2))
	fmt.Printf("今开 %s  最高 %s  最低 %s\n", fnum(q.Open, 2), fnum(q.High, 2), fnum(q.Low, 2))
	fmt.Printf("MA5 %s  MA10 %s  MA20 %s  MA60 %s\n",
		fnum(payload.MA["5"], 3), fnum(payload.MA["10"], 3), fnum(payload.MA["20"], 3), fnum(payload.MA["60"], 3))
	fmt.Printf("日K根数：%d\n", len(payload.Kline))
	for _, note := range payload.Notes {
		fmt.Printf("注：%s\n", note)
	}
}

func renderSectorBoardsText(payload *sector.BoardsPayload) {
	fmt.Printf("板块行情榜（%s · 排序：%s · Top %d · 数据时间 %s）\n\n",
		payload.BoardTypeName, payload.SortName, payload.Top, strOrDash(payload.QuoteTime))
	fmt.Println(payload.Note)
	fmt.Printf("%-4s %-10s %-18s %8s %8s %8s %10s %10s %12s\n", "#", "代码", "名称", "今日%", "5日%", "10日%", "成交额亿", "换手%", "主力净流入亿")
	for i, row := range payload.Rows {
		fmt.Printf("%-4d %-10s %-18s %8s %8s %8s %10s %10s %12s\n",
			i+1, row.Code, truncateRunes(row.Name, 16), fnum(row.ChangePct, 2),
			fnum(row.Change5Pct, 2), fnum(row.Change10Pct, 2), fnum(row.AmountYi, 2),
			fnum(row.TurnoverPct, 2), fnum(row.MainInflowYi, 2))
	}
}

func renderSectorLeadersText(payload *sector.LeadersPayload) {
	fmt.Printf("板块成分股榜（%s %s · 排序：%s · Top %d · 数据时间 %s）\n\n",
		payload.Board.Name, payload.Board.Code, payload.SortName, payload.Top, strOrDash(payload.QuoteTime))
	fmt.Printf("扩散 D=%s（上涨 %d / 下跌 %d / 平盘 %d；排除涨停 %d、炸板 %d、跌停 %d、停牌 %d、无行情 %d；完整样本：%v）\n\n",
		fpct(payload.Diffusion.RatePct, 2, false), payload.Diffusion.Up, payload.Diffusion.Down,
		payload.Diffusion.Flat, payload.Diffusion.ExcludedLimitUp, payload.Diffusion.ExcludedLimitTouched,
		payload.Diffusion.ExcludedLimitDown, payload.Diffusion.ExcludedSuspended,
		payload.Diffusion.ExcludedUnquoted, payload.Diffusion.SampleComplete)
	fmt.Printf("%-4s %-10s %-12s %8s %8s %8s %8s %8s\n", "#", "代码", "名称", "现价", "今日%", "5日%", "10日%", "换手%")
	for i, row := range payload.Rows {
		fmt.Printf("%-4d %-10s %-12s %8s %8s %8s %8s %8s\n",
			i+1, row.Code, truncateRunes(row.Name, 10), fnum(row.Price, 2), fnum(row.ChangePct, 2),
			fnum(row.Change5Pct, 2), fnum(row.Change10Pct, 2), fnum(row.TurnoverPct, 2))
	}
	if payload.Limitation != nil {
		fmt.Printf("注：%s\n", *payload.Limitation)
	}
}

func strOrDash(value *string) string {
	if value == nil || *value == "" {
		return "-"
	}
	return *value
}

func strOrZero(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func truncateRunes(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max])
}

func fyi(value *float64) string {
	if value == nil {
		return "-"
	}
	return fmt.Sprintf("%.2f亿", *value)
}
