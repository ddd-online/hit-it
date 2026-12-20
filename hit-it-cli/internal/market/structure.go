package market

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/httpc"
)

const (
	eastmoneyKlineURLTpl = "https://%s/api/qt/stock/kline/get?secid=%s&fields1=f1,f2,f3,f4,f5,f6&fields2=f51,f52,f53,f54,f55,f56,f57,f58,f59,f60,f61&klt=101&fqt=1&lmt=%d&end=%s"
	holderURLTpl         = "https://emweb.securities.eastmoney.com/PC_HSF10/ShareholderResearch/PageAjax?code=%s"
	boardReportURLTpl    = "https://datacenter-web.eastmoney.com/api/data/v1/get?reportName=RPT_F10_CORETHEME_BOARDTYPE&columns=SECURITY_CODE,SECURITY_NAME_ABBR,BOARD_CODE,BOARD_NAME,NEW_BOARD_CODE,IS_PRECISE,BOARD_RANK&pageSize=500&pageNumber=%d&filter=%s"
)

var codeRE = regexp.MustCompile(`^(sh|sz|bj)\d{6}$`)

var (
	eastmoneyHostStateMu     sync.Mutex
	eastmoneyHostUnavailable = map[string]bool{}
	eastmoneyKlineHosts      = []string{"push2his.eastmoney.com", "push2.eastmoney.com", "push2delay.eastmoney.com"}
)

func NormalizeCode(value string) (string, error) {
	code := strings.ToLower(strings.TrimSpace(value))
	if !codeRE.MatchString(code) {
		return "", fmt.Errorf("代码格式应为 sh/sz/bj + 6位数字：%s", value)
	}
	return code, nil
}

func emSecID(code string) string {
	if strings.HasPrefix(code, "sh") {
		return "1." + code[2:]
	}
	return "0." + code[2:]
}

func parseEMKline(lines []any) []KlineBar {
	bars := make([]KlineBar, 0, len(lines))
	for _, raw := range lines {
		fields := strings.Split(ToString(raw), ",")
		if len(fields) < 11 {
			continue
		}
		bars = append(bars, KlineBar{
			Date:        fields[0],
			Open:        ToFloat(fields[1]),
			Close:       ToFloat(fields[2]),
			High:        ToFloat(fields[3]),
			Low:         ToFloat(fields[4]),
			VolumeHands: ToFloat(fields[5]),
			AmountYuan:  ToFloat(fields[6]),
			TurnoverPct: ToFloat(fields[10]),
		})
	}
	return bars
}

func FetchStructureKline(ctx context.Context, code string, days int, cutoff string) ([]KlineBar, string, []string) {
	if bars, ok := fetchEastmoneyKline(ctx, code, days, cutoff); ok {
		return bars, "东方财富日K（精确换手率）", []string{}
	}

	rawBars, _ := FetchTencentKline(ctx, code, max(days, 1))
	needsQuote := false
	for _, bar := range rawBars {
		if bar.TurnoverPct == nil {
			needsQuote = true
			break
		}
	}
	var quote *Quote
	if needsQuote {
		quotes := FetchTencentQuotes(ctx, []string{code}, 50)
		quote = quotes[code]
	}
	bars, limitations := prepareTencentKlineBars(rawBars, quote)
	source := "腾讯日K（换手率与成交额原始口径）"
	if len(limitations) > 0 {
		source = "腾讯日K（换手率≈）"
	}
	return bars, source, limitations
}

func fetchEastmoneyKline(ctx context.Context, code string, days int, cutoff string) ([]KlineBar, bool) {
	end := "20500101"
	if cutoff != "" {
		end = strings.ReplaceAll(cutoff, "-", "")
	}
	hosts := make([]string, 0, len(eastmoneyKlineHosts))
	for _, host := range eastmoneyKlineHosts {
		hosts = append(hosts, host)
	}
	return selectEastmoneyKline(hosts, func(host string) ([]KlineBar, bool) {
		url := fmt.Sprintf(eastmoneyKlineURLTpl, host, emSecID(code), max(days, 1), end)
		body, err := httpc.Default.Get(ctx, url, eastmoneyDataRef, 25*time.Second)
		if err != nil {
			return nil, false
		}
		var doc struct {
			Data struct {
				Klines []any `json:"klines"`
			} `json:"data"`
		}
		if decodeErr := json.Unmarshal(body, &doc); decodeErr != nil {
			return nil, false
		}
		bars := parseEMKline(doc.Data.Klines)
		return bars, validEastmoneyKline(bars, cutoff)
	})
}

func selectEastmoneyKline(hosts []string, fetch func(string) ([]KlineBar, bool)) ([]KlineBar, bool) {
	for _, host := range hosts {
		if eastmoneyHostDisabled(host) {
			continue
		}
		if bars, ok := fetch(host); ok {
			return bars, true
		}
		disableEastmoneyHost(host)
	}
	return nil, false
}

func eastmoneyHostDisabled(host string) bool {
	eastmoneyHostStateMu.Lock()
	defer eastmoneyHostStateMu.Unlock()
	return eastmoneyHostUnavailable[host]
}

func disableEastmoneyHost(host string) {
	eastmoneyHostStateMu.Lock()
	eastmoneyHostUnavailable[host] = true
	eastmoneyHostStateMu.Unlock()
}

func validEastmoneyKline(bars []KlineBar, cutoff string) bool {
	if len(bars) == 0 {
		return false
	}
	lastDate := bars[len(bars)-1].Date
	if lastDate == "" {
		return false
	}
	parsed, err := time.Parse("2006-01-02", lastDate)
	if err != nil || parsed.Weekday() == time.Saturday || parsed.Weekday() == time.Sunday {
		return false
	}
	if cutoff == "" {
		return true
	}
	cutoffISO := strings.TrimSpace(cutoff)
	if len(cutoffISO) == 8 && !strings.Contains(cutoffISO, "-") {
		cutoffISO = cutoffISO[:4] + "-" + cutoffISO[4:6] + "-" + cutoffISO[6:]
	}
	filtered := FilterBars(bars, cutoffISO)
	return len(filtered) > 0 && filtered[len(filtered)-1].Date == cutoffISO
}

func prepareTencentKlineBars(rawBars []KlineBar, quote *Quote) ([]KlineBar, []string) {
	bars := make([]KlineBar, 0, len(rawBars))
	missingTurnover := false
	for _, raw := range rawBars {
		volume := raw.VolumeHands
		if volume == nil {
			volume = raw.Volume
		}
		bar := KlineBar{
			Date:        raw.Date,
			Open:        raw.Open,
			Close:       raw.Close,
			High:        raw.High,
			Low:         raw.Low,
			VolumeHands: volume,
			AmountYuan:  raw.AmountYuan,
			TurnoverPct: raw.TurnoverPct,
		}
		if bar.TurnoverPct == nil {
			missingTurnover = true
		}
		bars = append(bars, bar)
	}
	if !missingTurnover {
		return bars, []string{}
	}
	var price, floatCapYi *float64
	if quote != nil {
		price = quote.Price
		floatCapYi = quote.FloatCapYi
	}
	var floatShares *float64
	if price != nil && floatCapYi != nil && *price != 0 {
		value := *floatCapYi * 1e8 / *price
		floatShares = &value
	}
	if floatShares != nil {
		for i := range bars {
			if bars[i].TurnoverPct == nil && bars[i].VolumeHands != nil {
				value := *bars[i].VolumeHands * 100.0 * 100.0 / *floatShares
				bars[i].TurnoverPct = Round(value, 4)
			}
		}
		return bars, []string{"东财日K不可用；腾讯日K缺少换手率，换手率按当前流通股本近似，筹码为推演值"}
	}
	return bars, []string{"东财日K不可用且腾讯日K缺少换手率与流通股本，换手率未获取"}
}

func FilterBars(bars []KlineBar, cutoff string) []KlineBar {
	if cutoff == "" {
		return bars
	}
	out := make([]KlineBar, 0, len(bars))
	for _, bar := range bars {
		if bar.Date != "" && bar.Date <= cutoff {
			out = append(out, bar)
		}
	}
	return out
}

type Holder struct {
	EndDate       *string  `json:"end_date"`
	HolderCount   any      `json:"holder_count"`
	HolderChange  *float64 `json:"holder_change_pct"`
	AvgFreeShares *float64 `json:"avg_free_shares"`
	HoldFocus     any      `json:"hold_focus"`
}

type Concept struct {
	SecurityName *string `json:"security_name"`
	BoardCode    *string `json:"board_code"`
	BoardName    *string `json:"board_name"`
	IsPrecise    bool    `json:"is_precise"`
	BoardRank    any     `json:"board_rank"`
}

type ChipDistribution struct {
	DataDate           string   `json:"data_date"`
	SampleDays         int      `json:"sample_days"`
	CurrentPrice       float64  `json:"current_price"`
	AvgCost            float64  `json:"avg_cost"`
	PeakPrice          float64  `json:"peak_price"`
	Cost70Low          float64  `json:"cost70_low"`
	Cost70High         float64  `json:"cost70_high"`
	Cost90Low          float64  `json:"cost90_low"`
	Cost90High         float64  `json:"cost90_high"`
	Concentration70Pct *float64 `json:"concentration70_pct"`
	Concentration90Pct *float64 `json:"concentration90_pct"`
	ProfitRatioPct     float64  `json:"profit_ratio_pct"`
	AboveAvgPct        *float64 `json:"above_avg_pct"`
	Note               string   `json:"note"`
}

type StructurePayload struct {
	Code        string            `json:"code"`
	Name        string            `json:"name"`
	DataDate    string            `json:"data_date"`
	Holders     []Holder          `json:"holders"`
	Chips       *ChipDistribution `json:"chips"`
	Concepts    []Concept         `json:"concepts"`
	Source      map[string]string `json:"source"`
	Limitations []string          `json:"limitations"`
}

func cleanDate(value any) *string {
	text := ToString(value)
	if len(text) < 10 {
		return nil
	}
	result := text[:10]
	return &result
}

func FetchHolders(ctx context.Context, code, cutoff string) ([]Holder, error) {
	var data struct {
		GDRS []map[string]any `json:"gdrs"`
	}
	link := fmt.Sprintf(holderURLTpl, strings.ToUpper(code))
	if err := httpc.Default.GetJSON(ctx, link, eastmoneyDataRef, 25*time.Second, &data); err != nil {
		return nil, err
	}
	rows := make([]Holder, 0, len(data.GDRS))
	for _, item := range data.GDRS {
		endDate := cleanDate(item["END_DATE"])
		if cutoff != "" && (endDate == nil || *endDate > cutoff) {
			continue
		}
		rows = append(rows, Holder{
			EndDate:       endDate,
			HolderCount:   item["HOLDER_TOTAL_NUM"],
			HolderChange:  ToFloat(item["TOTAL_NUM_RATIO"]),
			AvgFreeShares: ToFloat(item["AVG_FREE_SHARES"]),
			HoldFocus:     item["HOLD_FOCUS"],
		})
	}
	return rows, nil
}

func parseConceptRow(row map[string]any) Concept {
	code := ToString(row["NEW_BOARD_CODE"])
	if code == "" {
		code = ToString(row["BOARD_CODE"])
	}
	return Concept{
		SecurityName: StringPtrOrNil(ToString(row["SECURITY_NAME_ABBR"])),
		BoardCode:    StringPtrOrNil(code),
		BoardName:    StringPtrOrNil(ToString(row["BOARD_NAME"])),
		IsPrecise:    ToString(row["IS_PRECISE"]) == "1",
		BoardRank:    row["BOARD_RANK"],
	}
}

func FetchConcepts(ctx context.Context, codes []string) (map[string][]Concept, error) {
	digits := make([]string, 0, len(codes))
	for _, code := range codes {
		if len(code) >= 2 {
			digits = append(digits, code[2:])
		}
	}
	quoted := make([]string, 0, len(digits))
	for _, code := range digits {
		quoted = append(quoted, fmt.Sprintf(`"%s"`, code))
	}
	expr := fmt.Sprintf("(SECURITY_CODE in (%s))", strings.Join(quoted, ","))
	filter := withLiteralParens(url.QueryEscape(expr))
	result := make(map[string][]Concept, len(codes))
	for _, code := range codes {
		result[code] = []Concept{}
	}
	for page := 1; page <= 20; page++ {
		var data map[string]any
		link := fmt.Sprintf(boardReportURLTpl, page, filter)
		if err := httpc.Default.GetJSON(ctx, link, eastmoneyDataRef, 25*time.Second, &data); err != nil {
			return nil, err
		}
		rows := anyMapSlice(anyMap(data["result"])["data"])
		for _, row := range rows {
			code := InferSecCode(ToString(row["SECURITY_CODE"]))
			if _, ok := result[code]; ok {
				result[code] = append(result[code], parseConceptRow(row))
			}
		}
		if len(rows) < 500 {
			break
		}
	}
	return result, nil
}

func triangularWeight(price, low, mode, high float64) float64 {
	price = math.Max(low, math.Min(price, high))
	if high <= low {
		return 1.0
	}
	width := high - low
	if mode <= low {
		return 2.0 * (high - price) / (width * width)
	}
	if mode >= high {
		return 2.0 * (price - low) / (width * width)
	}
	if price <= mode {
		return 2.0 * (price - low) / (width * (mode - low))
	}
	return 2.0 * (high - price) / (width * (high - mode))
}

func weightedQuantile(prices, weights []float64, ratio float64) float64 {
	target := 0.0
	for _, weight := range weights {
		target += weight
	}
	target *= ratio
	cumulative := 0.0
	for i, price := range prices {
		cumulative += weights[i]
		if cumulative >= target {
			return price
		}
	}
	if len(prices) > 0 {
		return prices[len(prices)-1]
	}
	return 0
}

func ComputeChipDistribution(bars []KlineBar, currentPrice *float64) *ChipDistribution {
	usable := make([]KlineBar, 0, len(bars))
	for _, bar := range bars {
		if bar.Low == nil || bar.High == nil || bar.TurnoverPct == nil {
			continue
		}
		if *bar.High >= *bar.Low && *bar.Low > 0 && *bar.TurnoverPct > 0 {
			usable = append(usable, bar)
		}
	}
	if len(usable) == 0 {
		return nil
	}
	globalLow, globalHigh := math.Inf(1), math.Inf(-1)
	for _, bar := range usable {
		globalLow = math.Min(globalLow, *bar.Low)
		globalHigh = math.Max(globalHigh, *bar.High)
	}
	step := math.Max(0.01, (globalHigh-globalLow)/2000.0)
	count := max(1, int(math.Ceil((globalHigh-globalLow)/step))+1)
	prices := make([]float64, count)
	for i := range prices {
		prices[i] = globalLow + float64(i)*step
	}
	weights := make([]float64, count)
	for _, bar := range usable {
		turnover := math.Max(0, math.Min(*bar.TurnoverPct/100.0, 1.0))
		if turnover <= 0 {
			continue
		}
		for i := range weights {
			weights[i] *= 1.0 - turnover
		}
		low, high := *bar.Low, *bar.High
		closePrice := 0.0
		if bar.Close != nil {
			closePrice = *bar.Close
		}
		openPrice := closePrice
		if bar.Open != nil {
			openPrice = *bar.Open
		}
		avg := (openPrice + high + low + closePrice) / 4.0
		mode := math.Max(low, math.Min(avg, high))
		if high <= low {
			index := min(count-1, max(0, int(math.Round((low-globalLow)/step))))
			weights[index] += turnover
			continue
		}
		start := max(0, int((low-globalLow)/step))
		stop := min(count-1, int(math.Ceil((high-globalLow)/step)))
		total := 0.0
		values := make([]float64, stop-start+1)
		for index := start; index <= stop; index++ {
			value := triangularWeight(prices[index], low, mode, high)
			values[index-start] = value
			total += value
		}
		if total <= 0 {
			continue
		}
		for index, value := range values {
			weights[start+index] += turnover * value / total
		}
	}
	totalWeight := 0.0
	for _, weight := range weights {
		totalWeight += weight
	}
	if totalWeight <= 0 {
		return nil
	}
	for i := range weights {
		weights[i] /= totalWeight
	}
	priceNow := 0.0
	if currentPrice != nil {
		priceNow = *currentPrice
	} else if bars[len(bars)-1].Close != nil {
		priceNow = *bars[len(bars)-1].Close
	} else {
		return nil
	}
	p15 := weightedQuantile(prices, weights, 0.15)
	p5 := weightedQuantile(prices, weights, 0.05)
	p85 := weightedQuantile(prices, weights, 0.85)
	p95 := weightedQuantile(prices, weights, 0.95)
	avgCost := 0.0
	profitRatio := 0.0
	peakIndex := 0
	for i, price := range prices {
		avgCost += price * weights[i]
		if price <= priceNow {
			profitRatio += weights[i]
		}
		if weights[i] > weights[peakIndex] {
			peakIndex = i
		}
	}
	var concentration70, concentration90, aboveAvg *float64
	if p85+p15 != 0 {
		concentration70 = Round((p85-p15)*100.0/(p85+p15), 2)
	}
	if p95+p5 != 0 {
		concentration90 = Round((p95-p5)*100.0/(p95+p5), 2)
	}
	if avgCost != 0 {
		aboveAvg = Round((priceNow/avgCost-1.0)*100.0, 2)
	}
	return &ChipDistribution{
		DataDate:           usable[len(usable)-1].Date,
		SampleDays:         len(usable),
		CurrentPrice:       RoundValue(priceNow, 3),
		AvgCost:            RoundValue(avgCost, 3),
		PeakPrice:          RoundValue(prices[peakIndex], 3),
		Cost70Low:          RoundValue(p15, 3),
		Cost70High:         RoundValue(p85, 3),
		Cost90Low:          RoundValue(p5, 3),
		Cost90High:         RoundValue(p95, 3),
		Concentration70Pct: concentration70,
		Concentration90Pct: concentration90,
		ProfitRatioPct:     RoundValue(profitRatio*100.0, 2),
		AboveAvgPct:        aboveAvg,
		Note:               "按日K换手率衰减并以三角分布推演，非券商原始筹码",
	}
}

func BuildStructurePayload(ctx context.Context, code string, days int, cutoff string) (*StructurePayload, error) {
	bars, source, limitations := FetchStructureKline(ctx, code, days, cutoff)
	bars = FilterBars(bars, cutoff)
	if len(bars) == 0 {
		return nil, fmt.Errorf("%s 未获取到截止 %s 的日K", code, firstNonEmpty(cutoff, "最新交易日"))
	}
	if len(bars) < min(days, 120) {
		limitations = append(limitations, fmt.Sprintf("日K仅 %d 根，少于请求的 %d 根", len(bars), days))
	}
	holders, err := FetchHolders(ctx, code, cutoff)
	if err != nil {
		limitations = append(limitations, "股东户数未获取："+err.Error())
		holders = []Holder{}
	} else if cutoff != "" {
		limitations = append(limitations, "股东户数按截止日截断；F10未提供披露日，历史数据仍可能含公告滞后")
	}
	conceptMap, err := FetchConcepts(ctx, []string{code})
	concepts := []Concept{}
	if err != nil {
		limitations = append(limitations, "题材归属未获取："+err.Error())
	} else {
		concepts = conceptMap[code]
		if cutoff != "" {
			limitations = append(limitations, "题材归属取当前 F10，历史数据可能含事后归属偏差")
		}
	}
	name := code
	for _, row := range concepts {
		if row.SecurityName != nil && *row.SecurityName != "" {
			name = *row.SecurityName
			break
		}
	}
	return &StructurePayload{
		Code:        code,
		Name:        name,
		DataDate:    bars[len(bars)-1].Date,
		Holders:     holders,
		Chips:       ComputeChipDistribution(bars, bars[len(bars)-1].Close),
		Concepts:    concepts,
		Source:      map[string]string{"holders": "东方财富 F10 股东研究", "chips": source, "concepts": "东方财富 F10 所属板块"},
		Limitations: limitations,
	}, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
