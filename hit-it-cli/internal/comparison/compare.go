package comparison

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

type Options struct {
	Themes        []string
	FetchFeedback bool
	Fetcher       BarFetcher
}

const MaxPreviousTradingDays = 5

func Run(ctx context.Context, dates []string, opts Options) (*Comparison, error) {
	if len(dates) < 2 {
		return nil, fmt.Errorf("至少需要传入两份单日数据报告")
	}
	if len(dates) > MaxPreviousTradingDays+1 {
		return nil, fmt.Errorf("最多读取当前交易日及向前 %d 个交易日，共 %d 份数据报告",
			MaxPreviousTradingDays, MaxPreviousTradingDays+1)
	}
	reports := make([]*Report, 0, len(dates))
	seen := make(map[string]bool)
	for _, date := range dates {
		report, err := LoadDateReport(date)
		if err != nil {
			return nil, err
		}
		if seen[report.DataDate] {
			return nil, fmt.Errorf("数据报告日期重复：%s", report.DataDate)
		}
		seen[report.DataDate] = true
		reports = append(reports, report)
	}
	sort.SliceStable(reports, func(i, j int) bool { return reports[i].DataDate < reports[j].DataDate })
	return Build(ctx, reports, opts), nil
}

func Build(ctx context.Context, reports []*Report, opts Options) *Comparison {
	sort.SliceStable(reports, func(i, j int) bool { return reports[i].DataDate < reports[j].DataDate })
	filters := normalizeFilters(opts.Themes)
	filterSet := make(map[string]bool, len(filters))
	for _, theme := range filters {
		filterSet[theme] = true
	}

	comparison := &Comparison{
		Schema:        "limit-report.comparison.v1",
		GeneratedAt:   time.Now().In(shanghaiTZ).Format(time.RFC3339),
		ThemeFilters:  filters,
		FetchFeedback: opts.FetchFeedback,
		Notes: []string{
			"本对比只把输入的单日数据报告作为事实依据，不读取涨停池 JSON 或旧复盘结论",
			"连续出现天数按输入报告的相邻日期顺序计算；缺少某交易日报告时不会跨空缺自动补算",
		},
	}
	if len(reports) > 0 {
		comparison.StartDate = reports[0].DataDate
		comparison.EndDate = reports[len(reports)-1].DataDate
		for _, report := range reports {
			comparison.Reports = append(comparison.Reports, metadata(report))
			comparison.MarketSeries = append(comparison.MarketSeries, cloneMarketPoint(report.Market))
		}
	}

	comparison.ThemeSeries = buildThemeSeries(reports, filters)
	comparison.SectorSeries = buildSectorSeries(reports, filterSet)

	if opts.FetchFeedback && len(reports) >= 2 {
		fetcher := opts.Fetcher
		if fetcher == nil {
			fetcher = MarketBarFetcher{}
		}
		for i := 1; i < len(reports); i++ {
			prev, curr := reports[i-1], reports[i]
			codes := make([]string, 0, len(prev.Stocks))
			for _, stock := range prev.Stocks {
				codes = append(codes, stock.Code)
			}
			bars := fetcher.FetchBars(ctx, codes, curr.DataDate)
			comparison.Feedback = append(comparison.Feedback, BuildFeedback(prev, curr, bars))
		}
	} else if len(reports) >= 2 {
		comparison.Notes = append(comparison.Notes, "未拉取相邻日行情，接力反馈与行情缺失统计未生成")
	}
	return comparison
}

func buildThemeSeries(reports []*Report, filters []string) []ThemeSeries {
	themes := make([]string, 0)
	seen := make(map[string]bool)
	for _, report := range reports {
		for _, row := range report.Themes {
			if !seen[row.Theme] {
				seen[row.Theme] = true
				themes = append(themes, row.Theme)
			}
		}
	}
	if len(filters) > 0 {
		themes = append([]string{}, filters...)
	}
	out := make([]ThemeSeries, 0, len(themes))
	for _, theme := range themes {
		series := ThemeSeries{Theme: theme, PreviousMaxBoard: 0, LatestMaxBoard: 0}
		for _, report := range reports {
			point := ThemePoint{
				Date:        report.DataDate,
				BoardCounts: map[string]int{},
				Codes:       []string{},
			}
			for _, row := range report.Themes {
				if row.Theme != theme {
					continue
				}
				point.Count = row.Count
				point.MaxBoard = row.MaxBoard
				point.BoardCounts = cloneIntMap(row.BoardCounts)
				point.Codes = append([]string{}, row.Codes...)
				break
			}
			series.Points = append(series.Points, point)
		}
		if len(series.Points) > 0 {
			latest := series.Points[len(series.Points)-1]
			series.LatestDate = latest.Date
			series.LatestCount = latest.Count
			series.LatestMaxBoard = latest.MaxBoard
			if len(series.Points) >= 2 {
				previous := series.Points[len(series.Points)-2]
				series.PreviousDate = previous.Date
				series.PreviousCount = previous.Count
				series.PreviousMaxBoard = previous.MaxBoard
			}
			series.CountChange = series.LatestCount - series.PreviousCount
			series.MaxBoardChange = series.LatestMaxBoard - series.PreviousMaxBoard
			series.ConsecutiveReportDays = countTrailingPresence(series.Points)
		}
		out = append(out, series)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].LatestCount != out[j].LatestCount {
			return out[i].LatestCount > out[j].LatestCount
		}
		if out[i].LatestMaxBoard != out[j].LatestMaxBoard {
			return out[i].LatestMaxBoard > out[j].LatestMaxBoard
		}
		return out[i].Theme < out[j].Theme
	})
	return out
}

func countTrailingPresence(points []ThemePoint) int {
	count := 0
	for i := len(points) - 1; i >= 0; i-- {
		if points[i].Count == 0 {
			break
		}
		count++
	}
	return count
}

func buildSectorSeries(reports []*Report, filterSet map[string]bool) []SectorPoint {
	out := make([]SectorPoint, 0)
	for _, report := range reports {
		for _, row := range report.Sectors {
			if len(filterSet) > 0 && !intersects(row.Themes, filterSet) {
				continue
			}
			out = append(out, SectorPoint{
				Date:            report.DataDate,
				Code:            row.Code,
				Name:            row.Name,
				Themes:          append([]string{}, row.Themes...),
				ChangePct:       cloneFloatPointer(row.ChangePct),
				Change5Pct:      cloneFloatPointer(row.Change5Pct),
				Change10Pct:     cloneFloatPointer(row.Change10Pct),
				TurnoverPct:     cloneFloatPointer(row.TurnoverPct),
				AmountYi:        cloneFloatPointer(row.AmountYi),
				MainInflowYi:    cloneFloatPointer(row.MainInflowYi),
				UpCount:         cloneIntPointer(row.UpCount),
				DownCount:       cloneIntPointer(row.DownCount),
				LeaderName:      row.LeaderName,
				LeaderChangePct: cloneFloatPointer(row.LeaderChangePct),
				Source:          row.Source,
				QuoteTime:       row.QuoteTime,
				FieldQuality:    cloneStringMap(row.FieldQuality),
				Limitations:     append([]string{}, row.Limitations...),
			})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Code != out[j].Code {
			return out[i].Code < out[j].Code
		}
		return out[i].Date < out[j].Date
	})
	return out
}

func normalizeFilters(values []string) []string {
	out := make([]string, 0)
	seen := make(map[string]bool)
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			if part != "" && !seen[part] {
				seen[part] = true
				out = append(out, part)
			}
		}
	}
	return out
}

func intersects(values []string, set map[string]bool) bool {
	for _, value := range values {
		if set[value] {
			return true
		}
	}
	return false
}

func cloneMarketPoint(point MarketPoint) MarketPoint {
	point.BoardCounts = cloneIntMap(point.BoardCounts)
	return point
}

func cloneFloatPointer(value *float64) *float64 {
	if value == nil {
		return nil
	}
	copyValue := *value
	return &copyValue
}

func cloneIntPointer(value *int) *int {
	if value == nil {
		return nil
	}
	copyValue := *value
	return &copyValue
}

func cloneStringMap(input map[string]string) map[string]string {
	out := make(map[string]string, len(input))
	for key, value := range input {
		out[key] = value
	}
	return out
}
