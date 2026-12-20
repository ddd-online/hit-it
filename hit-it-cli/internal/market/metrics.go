package market

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
)

type MetricLast struct {
	Open        *float64 `json:"open"`
	High        *float64 `json:"high"`
	Low         *float64 `json:"low"`
	Close       *float64 `json:"close"`
	Volume      *float64 `json:"volume"`
	AmountYuan  *float64 `json:"amount_yuan"`
	TurnoverPct *float64 `json:"turnover_pct"`
}

type MetricRow struct {
	Code          string              `json:"code"`
	DataDate      string              `json:"data_date,omitempty"`
	Last          *MetricLast         `json:"last,omitempty"`
	ReturnsPct    map[string]*float64 `json:"returns_pct,omitempty"`
	MA            map[string]*float64 `json:"ma,omitempty"`
	OpenGapPct    *float64            `json:"open_gap_pct,omitempty"`
	LowGapPct     *float64            `json:"low_gap_pct,omitempty"`
	VolumeRatio5d *float64            `json:"volume_ratio_5d,omitempty"`
	OneWord       bool                `json:"one_word,omitempty"`
	Chips         *ChipDistribution   `json:"chips,omitempty"`
	Source        string              `json:"source,omitempty"`
	Quality       string              `json:"quality,omitempty"`
	Limitations   []string            `json:"limitations,omitempty"`
	Error         string              `json:"error,omitempty"`
}

type MetricsPayload struct {
	RequestedDate *string     `json:"requested_date"`
	DataDate      *string     `json:"data_date"`
	Rows          []MetricRow `json:"rows"`
	Count         int         `json:"count"`
	Note          string      `json:"note"`
}

func movingAverage(values []float64, span int) *float64 {
	if span <= 0 || len(values) < span {
		return nil
	}
	sum := 0.0
	for _, value := range values[len(values)-span:] {
		sum += value
	}
	return Round(sum/float64(span), 3)
}

func metricQuality(source string, limitations []string) string {
	if len(limitations) == 0 &&
		(strings.HasPrefix(source, "东方财富") || strings.HasPrefix(source, "腾讯日K（换手率与成交额原始口径）")) {
		return "exact"
	}
	return "degraded"
}

func normalizeISODate(value string) string {
	value = strings.TrimSpace(value)
	if len(value) == 8 && !strings.Contains(value, "-") {
		return value[:4] + "-" + value[4:6] + "-" + value[6:]
	}
	return value
}

func metricQualityForDate(source string, limitations []string, dataDate, cutoff string) string {
	expected := normalizeISODate(cutoff)
	actual := normalizeISODate(dataDate)
	if expected != "" && actual != expected {
		return "unavailable"
	}
	return metricQuality(source, limitations)
}

func roundPointer(value float64, digits int) *float64 {
	return Round(value, digits)
}

func BuildStockMetrics(ctx context.Context, code, cutoff string, days int) MetricRow {
	bars, source, limitations := FetchStructureKline(ctx, code, days, cutoff)
	bars = FilterBars(bars, cutoff)
	if len(bars) == 0 {
		return MetricRow{Code: code, Error: "未获取到日K", Quality: "unavailable"}
	}
	day := bars[len(bars)-1]
	expectedDate := normalizeISODate(cutoff)
	if expectedDate != "" && normalizeISODate(day.Date) != expectedDate {
		return MetricRow{Code: code, Error: "未获取到目标交易日日K", Quality: "unavailable"}
	}
	var previous *KlineBar
	if len(bars) > 1 {
		previous = &bars[len(bars)-2]
	}
	closes := make([]float64, 0, len(bars))
	for _, bar := range bars {
		if bar.Close != nil {
			closes = append(closes, *bar.Close)
		}
	}
	priorVolumes := make([]float64, 0, 5)
	start := max(0, len(bars)-6)
	end := max(0, len(bars)-1)
	for _, bar := range bars[start:end] {
		volume := bar.VolumeHands
		if volume == nil {
			volume = bar.Volume
		}
		if volume != nil {
			priorVolumes = append(priorVolumes, *volume)
		}
	}
	dayVolume := day.VolumeHands
	if dayVolume == nil {
		dayVolume = day.Volume
	}
	var avgVolume *float64
	if len(priorVolumes) > 0 {
		sum := 0.0
		for _, value := range priorVolumes {
			sum += value
		}
		v := sum / float64(len(priorVolumes))
		avgVolume = &v
	}
	var volumeRatio *float64
	if dayVolume != nil && avgVolume != nil && *dayVolume != 0 && *avgVolume != 0 {
		volumeRatio = Round(*dayVolume / *avgVolume, 2)
	}
	oneWord := day.Close != nil && day.Open != nil && day.High != nil && day.Low != nil &&
		*day.Open == *day.Close && *day.High == *day.Close && *day.Low == *day.Close
	var previousClose *float64
	if previous != nil {
		previousClose = previous.Close
	}
	var close5, close10, close20 *float64
	if len(closes) >= 6 {
		close5 = &closes[len(closes)-6]
	}
	if len(closes) >= 11 {
		close10 = &closes[len(closes)-11]
	}
	if len(closes) >= 21 {
		close20 = &closes[len(closes)-21]
	}
	limitations = append([]string(nil), limitations...)
	return MetricRow{
		Code:     code,
		DataDate: day.Date,
		Last: &MetricLast{
			Open:        day.Open,
			High:        day.High,
			Low:         day.Low,
			Close:       day.Close,
			Volume:      dayVolume,
			AmountYuan:  day.AmountYuan,
			TurnoverPct: day.TurnoverPct,
		},
		ReturnsPct: map[string]*float64{
			"5d":  PctChange(day.Close, close5),
			"10d": PctChange(day.Close, close10),
			"20d": PctChange(day.Close, close20),
		},
		MA: map[string]*float64{
			"5":  movingAverage(closes, 5),
			"10": movingAverage(closes, 10),
			"20": movingAverage(closes, 20),
		},
		OpenGapPct:    PctChange(day.Open, previousClose),
		LowGapPct:     PctChange(day.Low, previousClose),
		VolumeRatio5d: volumeRatio,
		OneWord:       oneWord,
		Chips:         ComputeChipDistribution(bars, day.Close),
		Source:        source,
		Quality:       metricQualityForDate(source, limitations, day.Date, cutoff),
		Limitations:   limitations,
	}
}

func ParseStockCodes(values []string) ([]string, error) {
	seen := make(map[string]bool)
	codes := make([]string, 0)
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			code := strings.ToLower(strings.TrimSpace(part))
			if code == "" {
				continue
			}
			normalized, err := NormalizeCode(code)
			if err != nil {
				return nil, fmt.Errorf("无效代码：%s", code)
			}
			if !seen[normalized] {
				seen[normalized] = true
				codes = append(codes, normalized)
			}
		}
	}
	return codes, nil
}

func FetchStockMetrics(ctx context.Context, codes []string, cutoff string, days, workers int) MetricsPayload {
	if workers < 1 {
		workers = 8
	}
	if workers > 16 {
		workers = 16
	}
	rows := make([]MetricRow, len(codes))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				rows[index] = BuildStockMetrics(ctx, codes[index], cutoff, days)
			}
		}()
	}
	for i := range codes {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	// 结果顺序固定为输入代码顺序。
	sort.SliceStable(rows, func(i, j int) bool {
		return indexOfCode(codes, rows[i].Code) < indexOfCode(codes, rows[j].Code)
	})
	var dataDate *string
	for _, row := range rows {
		if row.DataDate != "" {
			value := row.DataDate
			dataDate = &value
			break
		}
	}
	var requested *string
	if cutoff != "" {
		value := cutoff
		requested = &value
	}
	return MetricsPayload{
		RequestedDate: requested,
		DataDate:      dataDate,
		Rows:          rows,
		Count:         len(rows),
		Note:          "只提供指标，不判断好坏；筹码为推演值。",
	}
}

func indexOfCode(codes []string, code string) int {
	for i, value := range codes {
		if value == code {
			return i
		}
	}
	return len(codes)
}
