package comparison

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/prepare"
)

func NormalizeDate(value string) (string, error) {
	text := strings.TrimSpace(value)
	if text == "" {
		return "", fmt.Errorf("日期不能为空")
	}
	if len(text) == 8 && allDigits(text) {
		text = text[:4] + "-" + text[4:6] + "-" + text[6:]
	}
	parsed, err := time.Parse("2006-01-02", text)
	if err != nil {
		return "", fmt.Errorf("日期格式应为 YYYY-MM-DD 或 YYYYMMDD：%s", value)
	}
	return parsed.Format("2006-01-02"), nil
}

func BuildDataJSONPath(dataDate string) string {
	cwd, _ := os.Getwd()
	return filepath.Join(cwd, "report", "涨停复盘", "数据", "JSON", dataDate+".json")
}

func LoadDateReport(dateArg string) (*Report, error) {
	date, err := NormalizeDate(dateArg)
	if err != nil {
		return nil, err
	}
	report, err := LoadDataFile(BuildDataJSONPath(date))
	if err != nil {
		return nil, fmt.Errorf("%s 数据 JSON 未找到或不合法：%w；请先生成该日数据报告", date, err)
	}
	if report.DataDate != date {
		return nil, fmt.Errorf("%s 对应 JSON 的数据日期为 %s，日期不一致", date, report.DataDate)
	}
	return report, nil
}

func LoadDataFile(path string) (*Report, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file prepare.DataFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, err
	}
	if file.Schema != "limit-report.data-file.v1" {
		return nil, fmt.Errorf("不支持的 JSON schema：%s", file.Schema)
	}
	if strings.TrimSpace(file.Payload.DataDate) == "" {
		return nil, fmt.Errorf("JSON payload 缺少 data_date")
	}
	return reportFromDataFile(path, &file), nil
}

func reportFromDataFile(path string, file *prepare.DataFile) *Report {
	payload := file.Payload
	quoteDate := stringValue(payload.QuoteDate)
	quoteTime := stringValue(payload.QuoteTime)
	report := &Report{
		Path:           filepath.ToSlash(path),
		DataDate:       payload.DataDate,
		GeneratedAt:    payload.GeneratedAt,
		QuoteDate:      quoteDate,
		QuoteTime:      quoteTime,
		RunWindow:      payload.RunWindow,
		RunContext:     payload.RunContext,
		CurrentSource:  payload.CurrentSource,
		Limitations:    append([]string{}, payload.Limitations...),
		MetricCounts:   cloneIntMap(payload.MetricQualitySummary),
		LimitUpCodes:   make(map[string]bool),
		LimitDownCodes: make(map[string]bool),
	}
	report.Market = MarketPoint{
		Date:         payload.DataDate,
		ZtCount:      payload.Market.ZtCount,
		DtCount:      payload.Market.DtCount,
		ZbCount:      payload.Market.ZbCount,
		SealRatePct:  cloneFloatPointer(payload.Market.SealRatePct),
		BreakRatePct: cloneFloatPointer(payload.Market.BreakRatePct),
		MaxBoard:     cloneIntPointer(payload.Market.MaxBoard),
		TwoPlusCount: payload.Market.TwoPlusCount,
		BoardCounts:  cloneIntMap(payload.Market.BoardCounts),
		QuoteTime:    quoteTime,
	}
	for _, row := range payload.IndustryDist {
		report.Industries = append(report.Industries, IndustryRow{
			Industry: row.Industry,
			Count:    row.Count,
		})
	}
	for _, row := range payload.Themes {
		report.Themes = append(report.Themes, ThemeRow{
			Theme:       row.Theme,
			Count:       row.Count,
			MaxBoard:    row.MaxBoard,
			BoardCounts: cloneIntMap(row.BoardCounts),
			Codes:       append([]string{}, row.Codes...),
		})
	}
	for _, row := range payload.Stocks {
		report.Stocks = append(report.Stocks, StockRow{
			Code:        row.Code,
			Name:        row.Name,
			Industry:    row.Industry,
			BoardCount:  cloneIntPointer(row.BoardCount),
			ZtStat:      row.ZtStat,
			Price:       cloneFloatPointer(row.Price),
			Pct:         cloneFloatPointer(row.Pct),
			AmountYi:    cloneFloatPointer(row.AmountYi),
			FloatCapYi:  cloneFloatPointer(row.FloatCapYi),
			TurnoverPct: cloneFloatPointer(row.TurnoverPct),
			FirstSeal:   row.FirstSeal,
			LastSeal:    row.LastSeal,
			BreakCount:  cloneIntPointer(row.BreakCount),
			SealFundYi:  cloneFloatPointer(row.SealFundYi),
			Themes:      append([]string{}, row.Themes...),
		})
		report.LimitUpCodes[row.Code] = true
	}
	for _, row := range payload.DtRows {
		if row.Code != "" {
			report.LimitDownCodes[row.Code] = true
		}
	}
	if file.SectorSnapshot != nil {
		sectorQuoteTime := stringValue(file.SectorSnapshot.QuoteTime)
		fieldQuality := make(map[string]string, len(file.SectorSnapshot.FieldQuality))
		for key, value := range file.SectorSnapshot.FieldQuality {
			fieldQuality[key] = value.Status
		}
		for _, item := range file.SectorSnapshot.Rows {
			row := item.Row
			report.Sectors = append(report.Sectors, SectorRow{
				Themes:          append([]string{}, item.MatchedThemes...),
				Code:            row.Code,
				Name:            row.Name,
				ChangePct:       cloneFloatPointer(row.ChangePct),
				Change5Pct:      cloneFloatPointer(row.Change5Pct),
				Change10Pct:     cloneFloatPointer(row.Change10Pct),
				TurnoverPct:     cloneFloatPointer(row.TurnoverPct),
				AmountYi:        cloneFloatPointer(row.AmountYi),
				MainInflowYi:    cloneFloatPointer(row.MainInflowYi),
				UpCount:         floatToIntPointer(row.UpCount),
				DownCount:       floatToIntPointer(row.DownCount),
				LeaderName:      row.LeaderName,
				LeaderChangePct: cloneFloatPointer(row.LeaderChangePct),
				Source:          item.Source,
				QuoteTime:       sectorQuoteTime,
				FieldQuality:    cloneStringMap(fieldQuality),
				Limitations:     append([]string{}, file.SectorSnapshot.Limitations...),
			})
		}
	}
	return report
}

func metadata(report *Report) ReportMeta {
	return ReportMeta{
		Path:         filepath.ToSlash(report.Path),
		DataDate:     report.DataDate,
		GeneratedAt:  report.GeneratedAt,
		QuoteDate:    report.QuoteDate,
		QuoteTime:    report.QuoteTime,
		RunWindow:    report.RunWindow,
		RunContext:   report.RunContext,
		Limitations:  append([]string{}, report.Limitations...),
		MetricCounts: cloneIntMap(report.MetricCounts),
	}
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func floatToIntPointer(value *float64) *int {
	if value == nil {
		return nil
	}
	converted := int(math.Round(*value))
	return &converted
}

func cloneIntMap(input map[string]int) map[string]int {
	out := make(map[string]int, len(input))
	for key, value := range input {
		out[key] = value
	}
	return out
}

func allDigits(text string) bool {
	if text == "" {
		return false
	}
	for _, r := range text {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
