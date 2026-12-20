package limitup

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/httpc"
	"github.com/ddd-online/hit-it/hit-it-cli/internal/market"
)

const (
	poolUT             = "7eea3edcaed734bea9cbfc24409ed989"
	eastmoneyRef       = "https://data.eastmoney.com/"
	indexKlineURL      = "https://proxy.finance.qq.com/ifzqgtimg/appstock/app/newfqkline/get?param=sh000001,day,,,20,"
	poolDateTimeLayout = "20060102"
)

var (
	poolHosts = []string{
		"https://push2ex.eastmoney.com",
		"http://push2ex.eastmoney.com",
	}
	poolEndpoints = map[string]string{
		"zt": "getTopicZTPool",
		"dt": "getTopicDTPool",
		"zb": "getTopicZBPool",
	}
	poolSorts = map[string]string{
		"zt": "fbt:asc",
		"dt": "fund:asc",
		"zb": "fbt:asc",
	}
	chinaTZ = time.FixedZone("Asia/Shanghai", 8*3600)
)

type Overview struct {
	ZtCount         int            `json:"zt_count"`
	DtCount         int            `json:"dt_count"`
	ZbCount         int            `json:"zb_count"`
	PrevZtCount     int            `json:"prev_zt_count"`
	PrevDtCount     *int           `json:"prev_dt_count"`
	PrevZbCount     *int           `json:"prev_zb_count"`
	SealRatePct     *float64       `json:"seal_rate_pct"`
	PrevSealRatePct *float64       `json:"prev_seal_rate_pct"`
	MaxBoard        *int           `json:"max_board"`
	TwoPlusCount    int            `json:"two_plus_count"`
	BoardCounts     map[string]int `json:"board_counts"`
}

type YesterdayRow struct {
	Code          string   `json:"code"`
	Name          string   `json:"name"`
	Industry      string   `json:"industry"`
	BoardCount    *int     `json:"board_count"`
	LastAmountYi  *float64 `json:"last_amount_yi"`
	TodayOpen     *float64 `json:"today_open"`
	PrevClose     *float64 `json:"prev_close"`
	GapPct        *float64 `json:"gap_pct"`
	OpenClass     string   `json:"open_class"`
	OpenStatus    string   `json:"open_status"`
	TodayPct      *float64 `json:"today_pct"`
	CloseState    string   `json:"close_state"`
	ContinueLimit bool     `json:"continue_limit"`
	Suspended     bool     `json:"suspended"`
}

type YesterdayPerformance struct {
	PrevZtCount   int            `json:"prev_zt_count"`
	EligibleCount int            `json:"eligible_count"`
	SuspendedCnt  int            `json:"suspended_count"`
	PromoteCount  int            `json:"promote_count"`
	Rows          []YesterdayRow `json:"rows"`
}

type OpenCloseSummary struct {
	Status       string   `json:"status"`
	Sample       int      `json:"sample"`
	Quoted       int      `json:"quoted"`
	MissingQuote int      `json:"missing_quote"`
	Suspended    int      `json:"suspended"`
	Unmatched    int      `json:"unmatched"`
	UpOpen       *int     `json:"up_open"`
	FlatOpen     *int     `json:"flat_open"`
	DownOpen     *int     `json:"down_open"`
	LimitUp      int      `json:"limit_up"`
	Up           int      `json:"up"`
	Flat         int      `json:"flat"`
	Down         int      `json:"down"`
	LimitDown    int      `json:"limit_down"`
	AvgGapPct    *float64 `json:"avg_gap_pct"`
	MedianGapPct *float64 `json:"median_gap_pct"`
	AvgPct       *float64 `json:"avg_pct"`
}

type IndustryOpenClose struct {
	Industry string `json:"industry"`
	OpenCloseSummary
}

type YesterdayOpenClose struct {
	Overall    OpenCloseSummary    `json:"overall"`
	ByIndustry []IndustryOpenClose `json:"by_industry"`
}

type IndustryDist struct {
	Industry string  `json:"industry"`
	Count    int     `json:"count"`
	Pct      float64 `json:"pct"`
}

type IndustryPromotion struct {
	Industry       string         `json:"industry"`
	PrevZtCount    int            `json:"prev_zt_count"`
	TodayZtCount   int            `json:"today_zt_count"`
	PromoteCount   int            `json:"promote_count"`
	TodayZbCount   int            `json:"today_zb_count"`
	MaxBoard       int            `json:"max_board"`
	BoardCounts    map[string]int `json:"board_counts"`
	PromoteRatePct *float64       `json:"promote_rate_pct"`
	BreakRatePct   *float64       `json:"break_rate_pct"`
}

type LimitUpPayload struct {
	BaseDate             string               `json:"base_date"`
	PrevDate             string               `json:"prev_date"`
	HistoricalBackfill   bool                 `json:"historical_backfill,omitempty"`
	QuoteDate            *string              `json:"quote_date"`
	QuoteTime            *string              `json:"quote_time"`
	DataAvailable        bool                 `json:"data_available"`
	DataNotes            []string             `json:"data_notes"`
	PrevDataAvailable    bool                 `json:"prev_data_available"`
	Overview             Overview             `json:"overview"`
	BoardLevels          []PoolRow            `json:"board_levels"`
	ZtRows               []PoolRow            `json:"zt_rows"`
	PrevZtRows           []PoolRow            `json:"prev_zt_rows"`
	PrevMaxBoard         *int                 `json:"prev_max_board"`
	OneWord              map[string]*bool     `json:"one_word"`
	YesterdayPerformance YesterdayPerformance `json:"yesterday_performance"`
	YesterdayOpenClose   YesterdayOpenClose   `json:"yesterday_open_close"`
	IndustryPromotion    []IndustryPromotion  `json:"industry_promotion"`
	IndustryDist         []IndustryDist       `json:"industry_dist"`
	ZbRows               []PoolRow            `json:"zb_rows"`
	ZbAllRows            []PoolRow            `json:"zb_all_rows"`
	DtRows               []PoolRow            `json:"dt_rows"`
	DtIndustryDist       []IndustryDist       `json:"dt_industry_dist"`
	Note                 string               `json:"note"`
}

type poolResponse struct {
	Pool  []map[string]any
	TC    int
	QDate string
}

type LimitUpOptions struct {
	Date            string
	CurrentOnly     bool
	PreviousPoolDir string
}

func toInt(value any) *int {
	return market.ToInt(value)
}

func fmtTime(raw any) string {
	value := toInt(raw)
	if value == nil {
		return "-"
	}
	text := fmt.Sprintf("%06d", *value)
	if len(text) < 6 {
		return "-"
	}
	return text[0:2] + ":" + text[2:4] + ":" + text[4:6]
}

func fmtZtStat(raw any) string {
	node, ok := raw.(map[string]any)
	if !ok {
		return "-"
	}
	days := market.ToInt(node["days"])
	ct := market.ToInt(node["ct"])
	if days == nil || ct == nil || *days <= 0 || *ct <= 0 {
		return "-"
	}
	return fmt.Sprintf("%d天%d板", *days, *ct)
}

func toYiOrNil(value any) *float64 {
	num := market.ToFloat(value)
	if num == nil {
		return nil
	}
	return market.Round(*num/1e8, 2)
}

func normalizePoolRow(raw map[string]any) *PoolRow {
	digits := market.ToString(raw["c"])
	if len(digits) != 6 || !allDigits(digits) {
		return nil
	}
	price := market.ToFloat(raw["p"])
	if price != nil {
		price = market.Round(*price/1000.0, 2)
	}
	industry := market.ToString(raw["hybk"])
	if industry == "" {
		industry = "-"
	}
	row := &PoolRow{
		Code:        market.ToSecCode(market.ToString(raw["m"]), digits),
		Name:        firstNonEmpty(market.ToString(raw["n"]), "-"),
		Price:       price,
		Pct:         market.ToFloat(raw["zdp"]),
		AmountYi:    toYiOrNil(raw["amount"]),
		FloatCapYi:  toYiOrNil(raw["ltsz"]),
		TotalCapYi:  toYiOrNil(raw["tshare"]),
		TurnoverPct: market.ToFloat(raw["hs"]),
		BoardCount:  toInt(raw["lbc"]),
		FirstSeal:   fmtTime(raw["fbt"]),
		LastSeal:    fmtTime(raw["lbt"]),
		BreakCount:  toInt(raw["zbc"]),
		SealFundYi:  toYiOrNil(raw["fund"]),
		Industry:    industry,
		ZtStat:      fmtZtStat(raw["zttj"]),
	}
	return row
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

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func fetchPool(ctx context.Context, kind, date string) (*poolResponse, error) {
	var lastErr error
	urlTpl := "%s/%s?ut=%s&dpt=wz.ztzt&Pageindex=0&pagesize=10000&sort=%s&date=%s"
	for _, host := range poolHosts {
		link := fmt.Sprintf(urlTpl, host, poolEndpoints[kind], poolUT, poolSorts[kind], date)
		var doc map[string]any
		if err := httpc.Default.GetJSON(ctx, link, eastmoneyRef, 25*time.Second, &doc); err != nil {
			lastErr = err
			continue
		}
		if int(market.ToFloat64(doc["rc"])) != 0 {
			lastErr = fmt.Errorf("接口无数据 rc=%v", doc["rc"])
			continue
		}
		node := anyMap(doc["data"])
		pool := anyMapSlice(node["pool"])
		return &poolResponse{
			Pool:  pool,
			TC:    int(market.ToFloat64(node["tc"])),
			QDate: market.ToString(node["qdate"]),
		}, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("接口无数据")
	}
	return nil, fmt.Errorf("东方财富涨停板接口（%s）拉取失败：%v", kind, lastErr)
}

func poolHasRows(payload *poolResponse) bool {
	return payload != nil && (len(payload.Pool) > 0 || payload.TC > 0)
}

func walkDate(ctx context.Context, start time.Time, maxBack int) (time.Time, *poolResponse) {
	if maxBack <= 0 {
		maxBack = 15
	}
	for i := 0; i < maxBack; i++ {
		day := start.AddDate(0, 0, -i)
		if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
			continue
		}
		payload, err := fetchPool(ctx, "zt", day.Format(poolDateTimeLayout))
		if err != nil {
			continue
		}
		if poolHasRows(payload) {
			return day, payload
		}
	}
	return start, &poolResponse{}
}

func parseDateArg(text string) (time.Time, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		now := time.Now().In(chinaTZ)
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, chinaTZ), nil
	}
	day, err := time.ParseInLocation(poolDateTimeLayout, text, chinaTZ)
	if err != nil {
		return time.Time{}, fmt.Errorf("--date 格式应为 YYYYMMDD（如 20260908）")
	}
	return day, nil
}

func latestQuoteDate(ctx context.Context) string {
	quotes := market.FetchTencentQuotes(ctx, []string{"sh000001"}, 50)
	if quote := quotes["sh000001"]; quote != nil {
		return quote.QuoteDate
	}
	return ""
}

func compactDateKey(value string) string {
	value = strings.TrimSpace(value)
	return strings.ReplaceAll(value, "-", "")
}

func isHistoricalBackfill(targetDate, latestDate string) bool {
	target := compactDateKey(targetDate)
	latest := compactDateKey(latestDate)
	return len(target) == 8 && len(latest) == 8 && allDigits(target) && allDigits(latest) && target < latest
}

func resolveCurrentDate(ctx context.Context, dateArg string) (time.Time, *poolResponse, map[string]any) {
	baseDate, err := parseDateArg(dateArg)
	if err != nil {
		baseDate = time.Now().In(chinaTZ)
	}
	found, basePayload := walkDate(ctx, baseDate, 15)
	qdate := latestQuoteDate(ctx)
	status := map[string]any{"qdate": qdate}
	if qdate != "" && found.Format(poolDateTimeLayout) > qdate {
		parsed, _ := time.ParseInLocation(poolDateTimeLayout, qdate, chinaTZ)
		baseDate = parsed
		payload, fetchErr := fetchPool(ctx, "zt", qdate)
		if fetchErr == nil {
			basePayload = payload
		} else {
			basePayload = &poolResponse{}
		}
	} else {
		baseDate = found
	}
	available := poolHasRows(basePayload)
	status["base_available"] = available
	if !available {
		basePayload = &poolResponse{}
		status["base_available"] = false
	}
	return baseDate, basePayload, status
}

func resolveDates(ctx context.Context, dateArg string) (time.Time, time.Time, *poolResponse, *poolResponse, map[string]any) {
	baseDate, basePayload, status := resolveCurrentDate(ctx, dateArg)
	prevDay, prevPayload := walkDate(ctx, baseDate.AddDate(0, 0, -1), 15)
	status["prev_available"] = poolHasRows(prevPayload)
	return baseDate, prevDay, basePayload, prevPayload, status
}

func previousTradingDate(ctx context.Context, baseDate time.Time) (time.Time, error) {
	body, err := httpc.Default.Get(ctx, indexKlineURL, "https://finance.qq.com", 20*time.Second)
	if err != nil {
		return time.Time{}, err
	}
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		return time.Time{}, err
	}
	node := anyMap(anyMap(doc["data"])["sh000001"])
	rows := anySlice(node["day"])
	if rows == nil {
		rows = anySlice(node["qfqday"])
	}
	dates := make([]time.Time, 0)
	for _, raw := range rows {
		row := anySlice(raw)
		if len(row) == 0 {
			continue
		}
		day, err := time.ParseInLocation("2006-01-02", market.ToString(row[0]), chinaTZ)
		if err == nil && day.Before(baseDate) {
			dates = append(dates, day)
		}
	}
	if len(dates) == 0 {
		return time.Time{}, fmt.Errorf("无法获取基准日前的交易日")
	}
	maxDate := dates[0]
	for _, d := range dates[1:] {
		if d.After(maxDate) {
			maxDate = d
		}
	}
	return maxDate, nil
}

func fetchCurrentRelated(ctx context.Context, baseDate string) map[string]*poolResponse {
	result := make(map[string]*poolResponse)
	for _, kind := range []string{"dt", "zb"} {
		payload, err := fetchPool(ctx, kind, baseDate)
		if err == nil {
			result[kind] = payload
		} else {
			result[kind] = &poolResponse{}
		}
	}
	return result
}

func fetchRelatedPools(ctx context.Context, baseDate, prevDate string) map[string]*poolResponse {
	jobs := map[string][2]string{
		"dt":      {"dt", baseDate},
		"zb":      {"zb", baseDate},
		"prev_zb": {"zb", prevDate},
		"prev_dt": {"dt", prevDate},
	}
	result := make(map[string]*poolResponse)
	for key, job := range jobs {
		payload, err := fetchPool(ctx, job[0], job[1])
		if err == nil {
			result[key] = payload
		} else {
			result[key] = &poolResponse{}
		}
	}
	return result
}

func fetchQuotes(ctx context.Context, codes []string) map[string]*market.Quote {
	raw := market.FetchTencentQuotes(ctx, codes, 40)
	result := make(map[string]*market.Quote)
	for code, quote := range raw {
		if len(code) >= 8 {
			result[code[2:]] = quote
		}
	}
	return result
}

func resolveQuoteDate(quotes map[string]*market.Quote) *string {
	for _, quote := range quotes {
		if quote != nil && quote.QuoteDate != "" {
			value := quote.QuoteDate
			return &value
		}
	}
	return nil
}

func resolveQuoteTime(quotes map[string]*market.Quote) *string {
	var best time.Time
	for _, quote := range quotes {
		if quote == nil || len(quote.DateTime) < 14 {
			continue
		}
		parsed, err := time.ParseInLocation("20060102150405", quote.DateTime[:14], chinaTZ)
		if err == nil && parsed.After(best) {
			best = parsed
		}
	}
	if best.IsZero() {
		return nil
	}
	value := best.Format("2006-01-02 15:04:05")
	return &value
}

func oneWordCheckRows(rows []PoolRow) []PoolRow {
	return append([]PoolRow(nil), rows...)
}

func oneWordCheck(rows []PoolRow, quotes map[string]*market.Quote) map[string]*bool {
	result := make(map[string]*bool)
	for _, row := range rows {
		quote := quotes[digitsOf(row.Code)]
		if quote == nil {
			continue
		}
		vals := []*float64{quote.Open, quote.High, quote.Low, quote.Price}
		allPresent := true
		minVal, maxVal := math.Inf(1), math.Inf(-1)
		for _, value := range vals {
			if value == nil {
				allPresent = false
				break
			}
			if *value < minVal {
				minVal = *value
			}
			if *value > maxVal {
				maxVal = *value
			}
		}
		mark := allPresent && maxVal-minVal < 0.005 && quote.ChangePct != nil && *quote.ChangePct > 0
		result[row.Code] = &mark
	}
	return result
}

func digitsOf(code string) string {
	if len(code) >= 8 {
		return code[2:]
	}
	return code
}

func openClass(gapPct *float64) string {
	if gapPct == nil {
		return "-"
	}
	if *gapPct > 0 {
		return "高开"
	}
	if *gapPct < 0 {
		return "低开"
	}
	return "平开"
}

func closeState(code string, pct *float64, ztCodes, dtCodes map[string]bool) string {
	if ztCodes[code] {
		return "涨停"
	}
	if dtCodes[code] {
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

func quoteIsSuspended(quote *market.Quote, dataDate string) bool {
	if quote == nil || quote.QuoteDate != dataDate {
		return false
	}
	values := []*float64{quote.Open, quote.High, quote.Low, quote.VolumeHands}
	for _, value := range values {
		if value == nil || *value != 0 {
			return false
		}
	}
	return true
}

func quoteIsUnmatched(quote *market.Quote) bool {
	if quote == nil {
		return false
	}
	zeroOpen := quote.Open != nil && *quote.Open == 0
	if len(quote.DateTime) < 14 {
		return zeroOpen
	}
	parsed, err := time.ParseInLocation("20060102150405", quote.DateTime[:14], chinaTZ)
	if err != nil {
		return zeroOpen
	}
	clock := parsed.Hour()*3600 + parsed.Minute()*60 + parsed.Second()
	return clock < 9*3600+25*60
}

func prevZTTodayRows(prev []PoolRow, quotes map[string]*market.Quote, ztCodes, dtCodes map[string]bool, dataDate string) []YesterdayRow {
	if dataDate == "" {
		if quoteDate := resolveQuoteDate(quotes); quoteDate != nil {
			dataDate = *quoteDate
		}
	}
	rows := make([]YesterdayRow, 0, len(prev))
	for _, r := range prev {
		quote := quotes[digitsOf(r.Code)]
		if quote == nil {
			quote = &market.Quote{}
		}
		suspended := quoteIsSuspended(quote, dataDate)
		unmatched := quoteIsUnmatched(quote)
		var openPx *float64
		if !suspended && !unmatched {
			openPx = quote.Open
		}
		invalidOpen := openPx != nil && *openPx <= 0
		if invalidOpen {
			openPx = nil
		}
		var gapPct *float64
		if !suspended && !unmatched && openPx != nil && quote.PrevClose != nil && *quote.PrevClose != 0 {
			gapPct = market.Round((*openPx-*quote.PrevClose)*100.0 / *quote.PrevClose, 2)
		}
		var pct *float64
		if !suspended && !unmatched {
			pct = quote.ChangePct
		}
		openStatus := "行情缺失"
		switch {
		case suspended:
			openStatus = "停牌"
		case unmatched:
			openStatus = "未撮合"
		case invalidOpen:
			openStatus = "行情缺失"
		case gapPct != nil:
			openStatus = "有效"
		}
		state := closeState(r.Code, pct, ztCodes, dtCodes)
		if suspended {
			state = "停牌"
		} else if unmatched {
			state = "-"
		}
		rows = append(rows, YesterdayRow{
			Code:         r.Code,
			Name:         r.Name,
			Industry:     r.EffectiveIndustry(),
			BoardCount:   r.BoardCount,
			LastAmountYi: r.AmountYi,
			TodayOpen: func() *float64 {
				if suspended {
					return nil
				}
				return openPx
			}(),
			PrevClose:     quote.PrevClose,
			GapPct:        gapPct,
			OpenClass:     openClass(gapPct),
			OpenStatus:    openStatus,
			TodayPct:      pct,
			CloseState:    state,
			ContinueLimit: !suspended && !unmatched && ztCodes[r.Code],
			Suspended:     suspended,
		})
	}
	return rows
}

func median(values []float64) *float64 {
	if len(values) == 0 {
		return nil
	}
	copyValues := append([]float64(nil), values...)
	sort.Float64s(copyValues)
	n := len(copyValues)
	var result float64
	if n%2 == 1 {
		result = copyValues[n/2]
	} else {
		result = (copyValues[n/2-1] + copyValues[n/2]) / 2
	}
	return market.Round(result, 2)
}

func openCloseSummary(rows []YesterdayRow) OpenCloseSummary {
	suspended, unmatched := 0, 0
	quoted := make([]YesterdayRow, 0)
	for _, row := range rows {
		if row.Suspended {
			suspended++
		}
		if row.OpenStatus == "未撮合" {
			unmatched++
		}
		if !row.Suspended && row.OpenClass != "-" {
			quoted = append(quoted, row)
		}
	}
	gaps := make([]float64, 0, len(quoted))
	for _, row := range quoted {
		if row.GapPct != nil {
			gaps = append(gaps, *row.GapPct)
		}
	}
	pcts := make([]float64, 0)
	for _, row := range rows {
		if !row.Suspended && row.TodayPct != nil {
			pcts = append(pcts, *row.TodayPct)
		}
	}
	missingQuote := len(rows) - len(quoted) - suspended - unmatched
	status := "有效"
	if unmatched > 0 && len(quoted) == 0 {
		status = "未撮合"
	} else if unmatched > 0 {
		status = "部分未撮合"
	} else if missingQuote == len(rows)-suspended {
		status = "行情缺失"
	}
	countsAvailable := !(unmatched > 0 && len(quoted) == 0)
	var upOpen, flatOpen, downOpen *int
	if countsAvailable {
		up, flat, down := 0, 0, 0
		for _, row := range quoted {
			switch row.OpenClass {
			case "高开":
				up++
			case "平开":
				flat++
			case "低开":
				down++
			}
		}
		upOpen, flatOpen, downOpen = &up, &flat, &down
	}
	summary := OpenCloseSummary{
		Status:       status,
		Sample:       len(rows),
		Quoted:       len(quoted),
		MissingQuote: missingQuote,
		Suspended:    suspended,
		Unmatched:    unmatched,
		UpOpen:       upOpen,
		FlatOpen:     flatOpen,
		DownOpen:     downOpen,
	}
	for _, row := range rows {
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
	if len(gaps) > 0 && countsAvailable {
		sum := 0.0
		for _, gap := range gaps {
			sum += gap
		}
		summary.AvgGapPct = market.Round(sum/float64(len(gaps)), 2)
		summary.MedianGapPct = median(gaps)
	}
	if len(pcts) > 0 {
		sum := 0.0
		for _, pct := range pcts {
			sum += pct
		}
		summary.AvgPct = market.Round(sum/float64(len(pcts)), 2)
	}
	return summary
}

func openCloseByIndustry(rows []YesterdayRow) []IndustryOpenClose {
	groups := make(map[string][]YesterdayRow)
	for _, row := range rows {
		groups[row.Industry] = append(groups[row.Industry], row)
	}
	out := make([]IndustryOpenClose, 0, len(groups))
	for industry, group := range groups {
		out = append(out, IndustryOpenClose{
			Industry:         industry,
			OpenCloseSummary: openCloseSummary(group),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Sample != out[j].Sample {
			return out[i].Sample > out[j].Sample
		}
		left := out[i].LimitUp + out[i].Up
		right := out[j].LimitUp + out[j].Up
		if left != right {
			return left > right
		}
		return out[i].Industry < out[j].Industry
	})
	return out
}

func boardBucket(boardCount *int) string {
	if boardCount == nil {
		return "未获取"
	}
	switch {
	case *boardCount <= 1:
		return "一板"
	case *boardCount == 2:
		return "二板"
	case *boardCount == 3:
		return "三板"
	default:
		return "四板及以上"
	}
}

func boardStructure(rows []PoolRow) (maxBoard *int, twoPlus int, counts map[string]int) {
	counts = make(map[string]int)
	for _, row := range rows {
		if row.BoardCount == nil {
			counts["未获取"]++
			continue
		}
		counts[strconv.Itoa(*row.BoardCount)]++
		if maxBoard == nil || *row.BoardCount > *maxBoard {
			value := *row.BoardCount
			maxBoard = &value
		}
		if *row.BoardCount >= 2 {
			twoPlus++
		}
	}
	if maxBoard == nil {
		maxBoard = nil
	}
	return
}

func industryDistribution(rows []PoolRow) []IndustryDist {
	counts := make(map[string]int)
	for _, row := range rows {
		counts[row.EffectiveIndustry()]++
	}
	total := len(rows)
	if total == 0 {
		total = 1
	}
	out := make([]IndustryDist, 0, len(counts))
	for industry, count := range counts {
		out = append(out, IndustryDist{
			Industry: industry,
			Count:    count,
			Pct:      market.RoundValue(float64(count)*100.0/float64(total), 1),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Industry < out[j].Industry
	})
	return out
}

func industryPromotionStats(prev, zt, zb []PoolRow, suspended map[string]bool) []IndustryPromotion {
	groups := make(map[string]*IndustryPromotion)
	bucket := func(industry string) *IndustryPromotion {
		item := groups[industry]
		if item == nil {
			item = &IndustryPromotion{
				Industry: industry,
				BoardCounts: map[string]int{
					"一板": 0, "二板": 0, "三板": 0, "四板及以上": 0, "未获取": 0,
				},
			}
			groups[industry] = item
		}
		return item
	}
	prevByIndustry := make(map[string]map[string]bool)
	for _, row := range prev {
		if suspended[row.Code] {
			continue
		}
		item := bucket(row.EffectiveIndustry())
		item.PrevZtCount++
		if prevByIndustry[item.Industry] == nil {
			prevByIndustry[item.Industry] = make(map[string]bool)
		}
		prevByIndustry[item.Industry][row.Code] = true
	}
	todayCodes := make(map[string]bool)
	for _, row := range zt {
		todayCodes[row.Code] = true
		item := bucket(row.EffectiveIndustry())
		item.TodayZtCount++
		item.BoardCounts[boardBucket(row.BoardCount)]++
		if row.BoardCount != nil && *row.BoardCount > item.MaxBoard {
			item.MaxBoard = *row.BoardCount
		}
	}
	for _, row := range zb {
		item := bucket(row.EffectiveIndustry())
		item.TodayZbCount++
	}
	out := make([]IndustryPromotion, 0, len(groups))
	for _, item := range groups {
		promoted := 0
		for code := range prevByIndustry[item.Industry] {
			if todayCodes[code] {
				promoted++
			}
		}
		item.PromoteCount = promoted
		if item.PrevZtCount > 0 {
			item.PromoteRatePct = market.Round(float64(promoted)*100.0/float64(item.PrevZtCount), 1)
		}
		opened := item.TodayZtCount + item.TodayZbCount
		if opened > 0 {
			item.BreakRatePct = market.Round(float64(item.TodayZbCount)*100.0/float64(opened), 1)
		}
		out = append(out, *item)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].TodayZtCount != out[j].TodayZtCount {
			return out[i].TodayZtCount > out[j].TodayZtCount
		}
		if out[i].PrevZtCount != out[j].PrevZtCount {
			return out[i].PrevZtCount > out[j].PrevZtCount
		}
		return out[i].Industry < out[j].Industry
	})
	return out
}

func buildLimitUpPayload(ctx context.Context, baseDate, prevDate string, quoteDate, quoteTime *string,
	dataAvailable bool, notes []string, zt, zb, dt, prevZt, prevZb, prevDt []PoolRow,
	prevMaxBoard *int, quotes map[string]*market.Quote, oneWord map[string]*bool,
	previousMarket map[string]any) *LimitUpPayload {
	boardLevels := sortedBoardLevels(zt)
	prevCodes := make(map[string]bool)
	for _, row := range prevZt {
		prevCodes[row.Code] = true
	}
	todayCodes := make(map[string]bool)
	for _, row := range zt {
		todayCodes[row.Code] = true
	}
	dtCodes := make(map[string]bool)
	for _, row := range dt {
		dtCodes[row.Code] = true
	}
	todayRows := prevZTTodayRows(prevZt, quotes, todayCodes, dtCodes, "")
	suspendedCodes := make(map[string]bool)
	for _, row := range todayRows {
		if row.Suspended {
			suspendedCodes[row.Code] = true
		}
	}
	maxBoard, twoPlus, boardCounts := boardStructure(zt)
	prevZtCount := len(prevZt)
	prevDtCount := len(prevDt)
	prevZbCount := len(prevZb)
	if len(prevDt) == 0 && previousMarket != nil {
		if value := toInt(previousMarket["dt_count"]); value != nil {
			prevDtCount = *value
		}
	}
	if len(prevZb) == 0 && previousMarket != nil {
		if value := toInt(previousMarket["zb_count"]); value != nil {
			prevZbCount = *value
		}
	}
	var prevSealRate *float64
	if prevZtCount+prevZbCount > 0 {
		prevSealRate = market.Round(float64(prevZtCount)*100.0/float64(prevZtCount+prevZbCount), 1)
	}
	if previousMarket != nil && previousMarket["seal_rate_pct"] != nil && len(prevZb) == 0 {
		prevSealRate = market.ToFloat(previousMarket["seal_rate_pct"])
	}
	var sealRate *float64
	if len(zt)+len(zb) > 0 {
		sealRate = market.Round(float64(len(zt))*100.0/float64(len(zt)+len(zb)), 1)
	}
	promoteCount := 0
	for code := range prevCodes {
		if todayCodes[code] {
			promoteCount++
		}
	}
	overall := openCloseSummary(todayRows)
	payload := &LimitUpPayload{
		BaseDate:          baseDate,
		PrevDate:          prevDate,
		QuoteDate:         quoteDate,
		QuoteTime:         quoteTime,
		DataAvailable:     dataAvailable,
		DataNotes:         notes,
		PrevDataAvailable: len(prevZt) > 0,
		Overview: Overview{
			ZtCount:         len(zt),
			DtCount:         len(dt),
			ZbCount:         len(zb),
			PrevZtCount:     prevZtCount,
			PrevDtCount:     &prevDtCount,
			PrevZbCount:     &prevZbCount,
			SealRatePct:     sealRate,
			PrevSealRatePct: prevSealRate,
			MaxBoard:        maxBoard,
			TwoPlusCount:    twoPlus,
			BoardCounts:     boardCounts,
		},
		BoardLevels:  boardLevels,
		ZtRows:       zt,
		PrevZtRows:   prevZt,
		PrevMaxBoard: prevMaxBoard,
		OneWord:      oneWord,
		YesterdayPerformance: YesterdayPerformance{
			PrevZtCount:   prevZtCount,
			EligibleCount: prevZtCount - len(suspendedCodes),
			SuspendedCnt:  len(suspendedCodes),
			PromoteCount:  promoteCount,
			Rows:          todayRows,
		},
		YesterdayOpenClose: YesterdayOpenClose{
			Overall:    overall,
			ByIndustry: openCloseByIndustry(todayRows),
		},
		IndustryPromotion: industryPromotionStats(prevZt, zt, zb, suspendedCodes),
		IndustryDist:      industryDistribution(zt),
		ZbRows:            firstN(append([]PoolRow(nil), zb...), 10),
		ZbAllRows:         zb,
		DtRows:            dt,
		DtIndustryDist:    industryDistribution(dt),
		Note:              "数据来源：东方财富 push2ex + 腾讯行情；涨停池不含 ST 与科创板",
	}
	return payload
}

func sortedBoardLevels(zt []PoolRow) []PoolRow {
	boardRows := make([]PoolRow, 0)
	for _, row := range zt {
		if row.BoardCount == nil || *row.BoardCount >= 2 {
			boardRows = append(boardRows, row)
		}
	}
	sort.SliceStable(boardRows, func(i, j int) bool {
		bi, bj := 0, 0
		if boardRows[i].BoardCount != nil {
			bi = *boardRows[i].BoardCount
		}
		if boardRows[j].BoardCount != nil {
			bj = *boardRows[j].BoardCount
		}
		if bi != bj {
			return bi > bj
		}
		return boardRows[i].FirstSeal < boardRows[j].FirstSeal
	})
	if len(boardRows) > 15 {
		return boardRows[:15]
	}
	return boardRows
}

func buildCurrentDayPayload(baseDate, quoteDate, quoteTime *string, dataAvailable bool,
	notes []string, zt, zb, dt []PoolRow, oneWord map[string]*bool) *LimitUpPayload {
	maxBoard, twoPlus, boardCounts := boardStructure(zt)
	var sealRate *float64
	if len(zt)+len(zb) > 0 {
		sealRate = market.Round(float64(len(zt))*100.0/float64(len(zt)+len(zb)), 1)
	}
	base := ""
	if baseDate != nil {
		base = *baseDate
	}
	return &LimitUpPayload{
		BaseDate:      base,
		QuoteDate:     quoteDate,
		QuoteTime:     quoteTime,
		DataAvailable: dataAvailable,
		DataNotes:     notes,
		Overview: Overview{
			ZtCount:      len(zt),
			DtCount:      len(dt),
			ZbCount:      len(zb),
			SealRatePct:  sealRate,
			MaxBoard:     maxBoard,
			TwoPlusCount: twoPlus,
			BoardCounts:  boardCounts,
		},
		BoardLevels:    sortedBoardLevels(zt),
		ZtRows:         zt,
		OneWord:        oneWord,
		IndustryDist:   industryDistribution(zt),
		ZbRows:         firstN(append([]PoolRow(nil), zb...), 10),
		ZbAllRows:      zb,
		DtRows:         dt,
		DtIndustryDist: industryDistribution(dt),
		Note:           "数据来源：东方财富 push2ex + 腾讯行情；涨停池不含 ST 与科创板",
	}
}

func firstN(rows []PoolRow, n int) []PoolRow {
	if len(rows) > n {
		return rows[:n]
	}
	return rows
}

func compactDate(day time.Time) string {
	return day.Format("2006-01-02")
}

func isoFromCompact(text string) string {
	if len(text) != 8 {
		return text
	}
	return text[:4] + "-" + text[4:6] + "-" + text[6:]
}

func normalizeRawPool(rows []map[string]any) []PoolRow {
	out := make([]PoolRow, 0, len(rows))
	for _, raw := range rows {
		if row := normalizePoolRow(raw); row != nil {
			out = append(out, *row)
		}
	}
	return out
}

// FetchCurrentDay 只获取目标交易日当日数据，不读取或依赖前一交易日涨停池。
func FetchCurrentDay(ctx context.Context, dateArg string) (*LimitUpPayload, error) {
	base, basePayload, status := resolveCurrentDate(ctx, dateArg)
	baseStr := base.Format(poolDateTimeLayout)
	notes := make([]string, 0)
	if strings.TrimSpace(dateArg) != "" && strings.TrimSpace(dateArg) != baseStr {
		notes = append(notes, fmt.Sprintf("请求日期 %s 未取到涨停池数据，已改用最近有数据的交易日 %s。",
			strings.TrimSpace(dateArg), baseStr))
	}
	available, _ := status["base_available"].(bool)
	if !available {
		notes = append(notes, fmt.Sprintf("%s 未取到当日涨停池数据。", baseStr))
	}
	related := fetchCurrentRelated(ctx, baseStr)
	zt := normalizeRawPool(basePayload.Pool)
	zb := normalizeRawPool(related["zb"].Pool)
	dt := normalizeRawPool(related["dt"].Pool)
	latestDate, _ := status["qdate"].(string)
	historical := isHistoricalBackfill(baseStr, latestDate)
	var quoteDate, quoteTime *string
	oneWord := map[string]*bool{}
	if !historical {
		quotes := fetchLimitQuotes(ctx, zt, nil)
		quoteDate = resolveQuoteDate(quotes)
		quoteTime = resolveQuoteTime(quotes)
		if quoteDate != nil && isHistoricalBackfill(baseStr, *quoteDate) {
			historical = true
			quoteDate = nil
			quoteTime = nil
		} else {
			oneWord = oneWordCheck(zt, quotes)
		}
	}
	payload := buildCurrentDayPayload(
		&baseStr, quoteDate, quoteTime, available, notes, zt, zb, dt, oneWord,
	)
	payload.HistoricalBackfill = historical
	return payload, nil
}

func FetchLimitUp(ctx context.Context, opts LimitUpOptions) (*LimitUpPayload, error) {
	if opts.CurrentOnly {
		base, basePayload, status := resolveCurrentDate(ctx, opts.Date)
		baseStr := base.Format("20060102")
		poolDir := opts.PreviousPoolDir
		if poolDir == "" {
			wd, _ := os.Getwd()
			poolDir = filepath.Join(wd, "report", "涨停池")
		}
		expectedPrev, err := previousTradingDate(ctx, base)
		if err != nil {
			return nil, err
		}
		prevDate, previousPool, err := loadSavedPreviousPool(base, poolDir, &expectedPrev)
		if err != nil {
			return nil, err
		}
		status["prev_available"] = true
		notes := make([]string, 0)
		if opts.Date != "" && strings.TrimSpace(opts.Date) != baseStr {
			notes = append(notes, fmt.Sprintf("请求日期 %s 未取到涨停池数据，已改用最近有数据的交易日 %s。", strings.TrimSpace(opts.Date), baseStr))
		}
		if available, _ := status["base_available"].(bool); !available {
			notes = append(notes, fmt.Sprintf("%s 未取到当日涨停池数据。", baseStr))
		}
		related := fetchCurrentRelated(ctx, baseStr)
		zt := normalizeRawPool(basePayload.Pool)
		zb := normalizeRawPool(related["zb"].Pool)
		dt := normalizeRawPool(related["dt"].Pool)
		prevZt := previousPool.Rows()
		prevMax := maxBoardOf(prevZt)
		quotes := fetchLimitQuotes(ctx, zt, prevZt)
		quoteDate := resolveQuoteDate(quotes)
		quoteTime := resolveQuoteTime(quotes)
		oneWord := oneWordCheck(zt, quotes)
		payload := buildLimitUpPayload(
			ctx, baseStr, prevDate.Format("20060102"), quoteDate, quoteTime,
			boolValue(status["base_available"]), notes, zt, zb, dt, prevZt, nil, nil,
			prevMax, quotes, oneWord, previousPool.Market,
		)
		return payload, nil
	}

	base, prev, basePayload, prevPayload, status := resolveDates(ctx, opts.Date)
	baseStr := base.Format("20060102")
	prevStr := prev.Format("20060102")
	notes := make([]string, 0)
	if opts.Date != "" && strings.TrimSpace(opts.Date) != baseStr {
		notes = append(notes, fmt.Sprintf("请求日期 %s 未取到涨停池数据，已改用最近有数据的交易日 %s。", strings.TrimSpace(opts.Date), baseStr))
	}
	if available, _ := status["base_available"].(bool); !available {
		notes = append(notes, fmt.Sprintf("%s 涨停池为空或接口无该日数据；若该日为非交易日请改用交易日，否则请稍后重试（接口只覆盖约近 30 个交易日）。", baseStr))
	}
	related := fetchRelatedPools(ctx, baseStr, prevStr)
	zt := normalizeRawPool(basePayload.Pool)
	zb := normalizeRawPool(related["zb"].Pool)
	dt := normalizeRawPool(related["dt"].Pool)
	prevZt := normalizeRawPool(prevPayload.Pool)
	prevZb := normalizeRawPool(related["prev_zb"].Pool)
	prevDt := normalizeRawPool(related["prev_dt"].Pool)
	prevMax := maxBoardOf(prevZt)
	quotes := fetchLimitQuotes(ctx, zt, prevZt)
	quoteDate := resolveQuoteDate(quotes)
	quoteTime := resolveQuoteTime(quotes)
	oneWord := oneWordCheck(zt, quotes)
	payload := buildLimitUpPayload(
		ctx, baseStr, prevStr, quoteDate, quoteTime,
		boolValue(status["base_available"]), notes, zt, zb, dt, prevZt, prevZb, prevDt,
		prevMax, quotes, oneWord, nil,
	)
	return payload, nil
}

func fetchLimitQuotes(ctx context.Context, zt, prev []PoolRow) map[string]*market.Quote {
	codes := make([]string, 0, len(zt)+len(prev))
	seen := make(map[string]bool)
	for _, row := range zt {
		if !seen[row.Code] {
			seen[row.Code] = true
			codes = append(codes, row.Code)
		}
	}
	for _, row := range prev {
		if !seen[row.Code] {
			seen[row.Code] = true
			codes = append(codes, row.Code)
		}
	}
	return fetchQuotes(ctx, codes)
}

func maxBoardOf(rows []PoolRow) *int {
	var max *int
	for _, row := range rows {
		if row.BoardCount != nil && (max == nil || *row.BoardCount > *max) {
			value := *row.BoardCount
			max = &value
		}
	}
	return max
}

func boolValue(value any) bool {
	if b, ok := value.(bool); ok {
		return b
	}
	return false
}

func anyMap(value any) map[string]any {
	if m, ok := value.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func anyMapSlice(value any) []map[string]any {
	raw, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func anySlice(value any) []any {
	if raw, ok := value.([]any); ok {
		return raw
	}
	return nil
}

func escapeQuery(value string) string {
	return url.QueryEscape(value)
}
