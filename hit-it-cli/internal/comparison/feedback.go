package comparison

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/market"
)

type BarFetcher interface {
	FetchBars(ctx context.Context, codes []string, targetDate string) map[string]FeedbackBar
}

type MarketBarFetcher struct{}

var shanghaiTZ = time.FixedZone("Asia/Shanghai", 8*3600)

func (MarketBarFetcher) FetchBars(ctx context.Context, codes []string, targetDate string) map[string]FeedbackBar {
	result := make(map[string]FeedbackBar, len(codes))
	if len(codes) == 0 {
		return result
	}
	compact := strings.ReplaceAll(targetDate, "-", "")
	now := time.Now().In(shanghaiTZ)
	today := now.Format("2006-01-02")

	if targetDate == today {
		quotes := market.FetchTencentQuotes(ctx, codes, 50)
		for _, code := range codes {
			quote := quotes[code]
			if quote == nil || quote.QuoteDate != compact {
				continue
			}
			bar := FeedbackBar{
				Code:      code,
				Date:      targetDate,
				Source:    "腾讯实时行情",
				PrevClose: quote.PrevClose,
				Open:      quote.Open,
				High:      quote.High,
				Low:       quote.Low,
				Close:     quote.Price,
				TodayPct:  quote.ChangePct,
			}
			bar.Unmatched = quoteUnmatched(quote, now)
			bar.Suspended = !bar.Unmatched && quoteSuspended(quote, compact)
			if bar.Unmatched || bar.Suspended {
				bar.Open = nil
				bar.Close = nil
				bar.TodayPct = nil
			}
			result[code] = bar
		}
	}

	unresolved := make([]string, 0)
	for _, code := range codes {
		if _, ok := result[code]; !ok {
			unresolved = append(unresolved, code)
		}
	}
	if len(unresolved) == 0 {
		return result
	}

	days := historyDays(targetDate, now)
	jobs := make(chan string)
	var wg sync.WaitGroup
	var mu sync.Mutex
	workers := min(8, len(unresolved))
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for code := range jobs {
				bars, source, _ := market.FetchStructureKline(ctx, code, days, targetDate)
				bar := FeedbackBar{Code: code, Date: targetDate, Source: source}
				filtered := make([]market.KlineBar, 0, len(bars))
				for _, item := range bars {
					if item.Date != "" && item.Date <= targetDate {
						filtered = append(filtered, item)
					}
				}
				sort.SliceStable(filtered, func(i, j int) bool { return filtered[i].Date < filtered[j].Date })
				index := -1
				for i := range filtered {
					if filtered[i].Date == targetDate {
						index = i
						break
					}
				}
				if index < 0 {
					bar.Missing = true
				} else {
					day := filtered[index]
					bar.Open, bar.High, bar.Low, bar.Close = day.Open, day.High, day.Low, day.Close
					if index > 0 {
						bar.PrevClose = filtered[index-1].Close
					}
					if day.Close != nil && day.Open != nil {
						bar.TodayPct = market.PctChange(day.Close, bar.PrevClose)
					}
				}
				mu.Lock()
				result[code] = bar
				mu.Unlock()
			}
		}()
	}
	for _, code := range unresolved {
		jobs <- code
	}
	close(jobs)
	wg.Wait()
	return result
}

func historyDays(targetDate string, now time.Time) int {
	parsed, err := time.ParseInLocation("2006-01-02", targetDate, shanghaiTZ)
	if err != nil {
		return 60
	}
	calendarDays := int(now.Sub(parsed).Hours()/24) + 1
	if calendarDays < 1 {
		calendarDays = 1
	}
	days := calendarDays*5/7 + 20
	if days < 30 {
		days = 30
	}
	if days > 600 {
		days = 600
	}
	return days
}

func quoteSuspended(quote *market.Quote, targetCompact string) bool {
	if quote == nil || quote.QuoteDate != targetCompact {
		return false
	}
	for _, value := range []*float64{quote.Open, quote.High, quote.Low, quote.VolumeHands} {
		if value == nil || *value != 0 {
			return false
		}
	}
	return true
}

func quoteUnmatched(quote *market.Quote, now time.Time) bool {
	if quote == nil {
		return false
	}
	zeroOpen := quote.Open != nil && *quote.Open == 0
	if len(quote.DateTime) < 14 {
		return zeroOpen
	}
	parsed, err := time.ParseInLocation("20060102150405", quote.DateTime[:14], shanghaiTZ)
	if err != nil {
		return zeroOpen
	}
	if parsed.Format("2006-01-02") != now.Format("2006-01-02") {
		return zeroOpen
	}
	clock := parsed.Hour()*3600 + parsed.Minute()*60 + parsed.Second()
	return clock < 9*3600+25*60
}

func BuildFeedback(prev, curr *Report, bars map[string]FeedbackBar) PairFeedback {
	rows := make([]FeedbackRow, 0, len(prev.Stocks))
	for _, stock := range prev.Stocks {
		bar, ok := bars[stock.Code]
		if !ok {
			bar = FeedbackBar{Code: stock.Code, Date: curr.DataDate, Missing: true}
		}
		row := FeedbackRow{
			Code:       stock.Code,
			Name:       stock.Name,
			Industry:   stock.Industry,
			BoardCount: stock.BoardCount,
			Source:     bar.Source,
			Suspended:  bar.Suspended,
		}
		if bar.Missing {
			row.OpenStatus = "行情缺失"
			row.OpenClass = "-"
			row.CloseState = "-"
			rows = append(rows, row)
			continue
		}
		if bar.Unmatched {
			row.OpenStatus = "未撮合"
			row.OpenClass = "-"
			row.CloseState = "-"
			rows = append(rows, row)
			continue
		}
		if bar.Suspended {
			row.OpenStatus = "停牌"
			row.OpenClass = "-"
			row.CloseState = "停牌"
			rows = append(rows, row)
			continue
		}
		if bar.Open != nil && bar.PrevClose != nil && *bar.Open > 0 && *bar.PrevClose != 0 {
			row.GapPct = market.Round((*bar.Open-*bar.PrevClose)*100.0 / *bar.PrevClose, 2)
		}
		if bar.TodayPct != nil {
			value := *bar.TodayPct
			row.TodayPct = &value
		} else if bar.Close != nil && bar.PrevClose != nil && *bar.PrevClose != 0 {
			row.TodayPct = market.Round((*bar.Close-*bar.PrevClose)*100.0 / *bar.PrevClose, 2)
		}
		if row.GapPct != nil {
			row.OpenStatus = "有效"
			row.OpenClass = openClass(row.GapPct)
		} else {
			row.OpenStatus = "行情缺失"
			row.OpenClass = "-"
		}
		row.CloseState = closeState(stock.Code, row.TodayPct, curr.LimitUpCodes, curr.LimitDownCodes)
		row.ContinueLimit = curr.LimitUpCodes[stock.Code]
		rows = append(rows, row)
	}

	feedback := PairFeedback{
		PreviousDate: prev.DataDate,
		CurrentDate:  curr.DataDate,
		Rows:         rows,
		Summary:      summarizeFeedback(rows),
		Modes: []ModeFeedbackRow{
			summarizeMode("一进二", 1, prev, rows),
			summarizeMode("二进三", 2, prev, rows),
		},
		HighestBoard:  highestBoardOf(prev),
		HighestStocks: highestStocks(prev, rows, highestBoardOf(prev)),
	}
	missing := 0
	for _, row := range rows {
		if row.OpenStatus == "行情缺失" {
			missing++
		}
	}
	if missing > 0 {
		feedback.Notes = append(feedback.Notes,
			"目标日有历史行情缺失，未将缺失自动判定为停牌；停牌仅按当日实时行情零成交口径记录")
	}
	return feedback
}

func summarizeFeedback(rows []FeedbackRow) FeedbackSummary {
	suspended, unmatched, missingQuote := 0, 0, 0
	valid := make([]FeedbackRow, 0)
	for _, row := range rows {
		if row.Suspended {
			suspended++
		}
		if row.OpenStatus == "未撮合" {
			unmatched++
		}
		if row.OpenStatus == "行情缺失" {
			missingQuote++
		}
		if !row.Suspended && row.OpenStatus == "有效" && row.GapPct != nil {
			valid = append(valid, row)
		}
	}
	summary := FeedbackSummary{
		Sample:       len(rows),
		Quoted:       len(valid),
		MissingQuote: missingQuote,
		Suspended:    suspended,
		Unmatched:    unmatched,
	}
	gaps := make([]float64, 0, len(valid))
	upOpen, flatOpen, downOpen := 0, 0, 0
	for _, row := range valid {
		gaps = append(gaps, *row.GapPct)
		switch row.OpenClass {
		case "高开":
			upOpen++
		case "平开":
			flatOpen++
		case "低开":
			downOpen++
		}
	}
	if unmatched == 0 || len(valid) > 0 {
		summary.UpOpen = &upOpen
		summary.FlatOpen = &flatOpen
		summary.DownOpen = &downOpen
	}
	pcts := make([]float64, 0)
	for _, row := range rows {
		if row.TodayPct == nil {
			continue
		}
		pcts = append(pcts, *row.TodayPct)
		switch row.CloseState {
		case "涨停":
			summary.LimitUp++
		case "上涨":
			summary.Up++
		case "平":
			summary.Flat++
		case "下跌":
			summary.Down++
		case "跌停":
			summary.LimitDown++
		}
	}
	if len(gaps) > 0 {
		summary.AvgGapPct = market.Round(sum(gaps)/float64(len(gaps)), 2)
		summary.MedianGapPct = median(gaps)
	}
	if len(pcts) > 0 {
		summary.AvgPct = market.Round(sum(pcts)/float64(len(pcts)), 2)
	}
	summary.Status = "有效"
	switch {
	case unmatched > 0 && len(valid) == 0:
		summary.Status = "未撮合"
	case unmatched > 0:
		summary.Status = "部分未撮合"
	case len(rows) > 0 && missingQuote+suspended == len(rows):
		summary.Status = "行情缺失"
	}
	return summary
}

func summarizeMode(mode string, board int, prev *Report, rows []FeedbackRow) ModeFeedbackRow {
	rowByCode := make(map[string]FeedbackRow, len(rows))
	for _, row := range rows {
		rowByCode[row.Code] = row
	}
	group := make([]FeedbackRow, 0)
	for _, stock := range prev.Stocks {
		if stock.BoardCount != nil && *stock.BoardCount == board {
			if row, ok := rowByCode[stock.Code]; ok {
				group = append(group, row)
			}
		}
	}
	suspended := 0
	promoted := 0
	gaps := make([]float64, 0)
	pcts := make([]float64, 0)
	highOpen := 0
	for _, row := range group {
		if row.Suspended {
			suspended++
		}
		if row.ContinueLimit {
			promoted++
		}
		if row.GapPct != nil {
			gaps = append(gaps, *row.GapPct)
			if *row.GapPct > 0 {
				highOpen++
			}
		}
		if row.TodayPct != nil {
			pcts = append(pcts, *row.TodayPct)
		}
	}
	result := ModeFeedbackRow{
		Mode:      mode,
		Sample:    len(group) - suspended,
		Suspended: suspended,
		Quoted:    len(gaps),
		Promoted:  promoted,
		HighOpen:  highOpen,
	}
	if result.Sample > 0 {
		result.PromotionRatePct = market.Round(float64(promoted)*100.0/float64(result.Sample), 2)
	}
	if len(gaps) > 0 {
		result.HighOpenRatePct = market.Round(float64(highOpen)*100.0/float64(len(gaps)), 2)
		result.AvgOpenPct = market.Round(sum(gaps)/float64(len(gaps)), 2)
	}
	if len(pcts) > 0 {
		result.AvgClosePct = market.Round(sum(pcts)/float64(len(pcts)), 2)
	}
	return result
}

func highestBoardOf(report *Report) *int {
	if report.Market.MaxBoard != nil {
		value := *report.Market.MaxBoard
		return &value
	}
	maxBoard := 0
	for _, stock := range report.Stocks {
		if stock.BoardCount != nil && *stock.BoardCount > maxBoard {
			maxBoard = *stock.BoardCount
		}
	}
	if maxBoard == 0 {
		return nil
	}
	return &maxBoard
}

func highestStocks(prev *Report, rows []FeedbackRow, maxBoard *int) []HighestBoardStock {
	if maxBoard == nil {
		return nil
	}
	rowByCode := make(map[string]FeedbackRow, len(rows))
	for _, row := range rows {
		rowByCode[row.Code] = row
	}
	out := make([]HighestBoardStock, 0)
	for _, stock := range prev.Stocks {
		if stock.BoardCount == nil || *stock.BoardCount != *maxBoard {
			continue
		}
		row := rowByCode[stock.Code]
		out = append(out, HighestBoardStock{
			Code:          stock.Code,
			Name:          stock.Name,
			Industry:      stock.Industry,
			BoardCount:    *maxBoard,
			OpenStatus:    row.OpenStatus,
			OpenClass:     row.OpenClass,
			GapPct:        row.GapPct,
			TodayPct:      row.TodayPct,
			CloseState:    row.CloseState,
			ContinueLimit: row.ContinueLimit,
			Suspended:     row.Suspended,
		})
	}
	return out
}

func openClass(gap *float64) string {
	if gap == nil {
		return "-"
	}
	if *gap > 0 {
		return "高开"
	}
	if *gap < 0 {
		return "低开"
	}
	return "平开"
}

func closeState(code string, pct *float64, zt, dt map[string]bool) string {
	if zt[code] {
		return "涨停"
	}
	if dt[code] {
		return "跌停"
	}
	if pct == nil {
		return "-"
	}
	if *pct > 0 {
		return "上涨"
	}
	if *pct < 0 {
		return "下跌"
	}
	return "平"
}

func sum(values []float64) float64 {
	total := 0.0
	for _, value := range values {
		total += value
	}
	return total
}

func median(values []float64) *float64 {
	if len(values) == 0 {
		return nil
	}
	cloned := append([]float64(nil), values...)
	sort.Float64s(cloned)
	n := len(cloned)
	if n%2 == 1 {
		return market.Round(cloned[n/2], 2)
	}
	return market.Round((cloned[n/2-1]+cloned[n/2])/2, 2)
}
