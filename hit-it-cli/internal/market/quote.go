package market

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/httpc"
)

const (
	tencentQuoteURL = "http://qt.gtimg.cn/q=%s"
	quoteKlineURL   = "http://web.ifzq.gtimg.cn/appstock/app/fqkline/get?param=%s,day,,,%d,qfq"
	proxyKlineURL   = "https://proxy.finance.qq.com/ifzqgtimg/appstock/app/newfqkline/get?param=%s,day,,,%d,qfq"
	tencentQuoteRef = "http://finance.qq.com"
	tencentProxyRef = "https://gu.qq.com/"
)

type Quote struct {
	Code          string   `json:"code"`
	Name          string   `json:"name"`
	Price         *float64 `json:"price"`
	PrevClose     *float64 `json:"prev_close"`
	Open          *float64 `json:"open"`
	High          *float64 `json:"high"`
	Low           *float64 `json:"low"`
	Change        *float64 `json:"change"`
	ChangePct     *float64 `json:"change_pct"`
	VolumeHands   *float64 `json:"volume_hands"`
	TurnoverPct   *float64 `json:"turnover_pct"`
	PE            *float64 `json:"pe"`
	AmplitudePct  *float64 `json:"amplitude_pct"`
	FloatCapYi    *float64 `json:"float_cap_yi"`
	TotalCapYi    *float64 `json:"total_cap_yi"`
	PB            *float64 `json:"pb"`
	LimitUp       *float64 `json:"limit_up"`
	LimitDown     *float64 `json:"limit_down"`
	DateTime      string   `json:"datetime"`
	AmountYuan    *float64 `json:"-"`
	VolumeRatio   *float64 `json:"-"`
	QuoteDate     string   `json:"-"`
	VolumeHandsV2 *float64 `json:"-"`
}

type KlineBar struct {
	Date        string   `json:"date"`
	Open        *float64 `json:"open"`
	Close       *float64 `json:"close"`
	High        *float64 `json:"high"`
	Low         *float64 `json:"low"`
	Volume      *float64 `json:"volume,omitempty"`
	VolumeHands *float64 `json:"volume_hands,omitempty"`
	AmountYuan  *float64 `json:"amount_yuan,omitempty"`
	TurnoverPct *float64 `json:"turnover_pct,omitempty"`
}

type QuotePayload struct {
	Quote *Quote              `json:"quote"`
	Kline []KlineBar          `json:"kline"`
	MA    map[string]*float64 `json:"ma"`
	Notes []string            `json:"notes"`
	Note  string              `json:"note"`
}

func parseQuoteFields(code string, fields []string) *Quote {
	if len(fields) < 49 {
		return nil
	}
	q := &Quote{
		Code:         code,
		Name:         fields[1],
		Price:        ToFloat(fields[3]),
		PrevClose:    ToFloat(fields[4]),
		Open:         ToFloat(fields[5]),
		VolumeHands:  ToFloat(fields[6]),
		DateTime:     fields[30],
		Change:       ToFloat(fields[31]),
		ChangePct:    ToFloat(fields[32]),
		High:         ToFloat(fields[33]),
		Low:          ToFloat(fields[34]),
		TurnoverPct:  ToFloat(fields[38]),
		PE:           ToFloat(fields[39]),
		AmplitudePct: ToFloat(fields[43]),
		FloatCapYi:   ToFloat(fields[44]),
		TotalCapYi:   ToFloat(fields[45]),
		PB:           ToFloat(fields[46]),
		LimitUp:      ToFloat(fields[47]),
		LimitDown:    ToFloat(fields[48]),
	}
	if len(fields) > 37 {
		if amount := ToFloat(fields[37]); amount != nil {
			v := *amount * 10000.0
			q.AmountYuan = &v
		}
	}
	if len(fields) > 49 {
		q.VolumeRatio = ToFloat(fields[49])
	}
	if len(q.DateTime) >= 8 {
		q.QuoteDate = q.DateTime[:8]
	}
	return q
}

func parseQuoteLines(raw string) []*Quote {
	quotes := make([]*Quote, 0)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "v_") {
			continue
		}
		eq := strings.Index(line, "=")
		if eq < 0 {
			continue
		}
		code := strings.TrimPrefix(line[:eq], "v_")
		start := strings.Index(line, `"`)
		end := strings.LastIndex(line, `"`)
		if start < 0 || end <= start {
			continue
		}
		body := line[start+1 : end]
		if q := parseQuoteFields(code, strings.Split(body, "~")); q != nil {
			quotes = append(quotes, q)
		}
	}
	return quotes
}

func FetchQuote(ctx context.Context, code string) (*Quote, error) {
	code = strings.ToLower(strings.TrimSpace(code))
	body, err := httpc.Default.Get(ctx, fmt.Sprintf(tencentQuoteURL, code), tencentQuoteRef, 20*time.Second)
	if err != nil {
		return nil, err
	}
	quotes := parseQuoteLines(httpc.DecodeGBK(body))
	for _, quote := range quotes {
		if quote.Code == code {
			return quote, nil
		}
	}
	if len(quotes) > 0 {
		return quotes[0], nil
	}
	return nil, nil
}

func parseKlineDoc(body []byte, code string) ([]KlineBar, error) {
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	data, _ := doc["data"].(map[string]any)
	node, _ := data[code].(map[string]any)
	rows, _ := node["qfqday"].([]any)
	if rows == nil {
		rows, _ = node["day"].([]any)
	}
	bars := make([]KlineBar, 0, len(rows))
	for _, raw := range rows {
		row, ok := raw.([]any)
		if !ok || len(row) < 6 {
			continue
		}
		bar := KlineBar{
			Date:   ToString(row[0]),
			Open:   ToFloat(row[1]),
			Close:  ToFloat(row[2]),
			High:   ToFloat(row[3]),
			Low:    ToFloat(row[4]),
			Volume: ToFloat(row[5]),
		}
		if len(row) > 7 {
			bar.TurnoverPct = ToFloat(row[7])
		}
		if len(row) > 8 {
			if amountWan := ToFloat(row[8]); amountWan != nil {
				value := *amountWan * 10000.0
				bar.AmountYuan = &value
			}
		}
		bars = append(bars, bar)
	}
	return bars, nil
}

func FetchQuoteKline(ctx context.Context, code string, days int) ([]KlineBar, error) {
	url := fmt.Sprintf(quoteKlineURL, code, max(days, 1))
	body, err := httpc.Default.Get(ctx, url, tencentQuoteRef, 20*time.Second)
	if err != nil {
		return nil, err
	}
	return parseKlineDoc(body, code)
}

func FetchTencentKline(ctx context.Context, code string, days int) ([]KlineBar, error) {
	url := fmt.Sprintf(proxyKlineURL, code, max(days, 1))
	body, err := httpc.Default.Get(ctx, url, tencentProxyRef, 20*time.Second)
	if err != nil {
		return nil, err
	}
	return parseKlineDoc(body, code)
}

func ComputeMA(closes []float64, n int) *float64 {
	if n <= 0 || len(closes) < n {
		return nil
	}
	sum := 0.0
	for _, value := range closes[len(closes)-n:] {
		sum += value
	}
	return Round(sum/float64(n), 3)
}

func LastN[T any](items []T, n int) []T {
	if n <= 0 || len(items) <= n {
		return items
	}
	return items[len(items)-n:]
}

func SortMapKeys(values map[string]*float64) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func FormatDateTime(raw string) string {
	if len(raw) < 14 {
		if raw == "" {
			return "-"
		}
		return raw
	}
	return raw[0:4] + "-" + raw[4:6] + "-" + raw[6:8] + " " +
		raw[8:10] + ":" + raw[10:12] + ":" + raw[12:14]
}

func BuildQuotePayload(ctx context.Context, code string, days int) (*QuotePayload, error) {
	quote, err := FetchQuote(ctx, code)
	if err != nil {
		return nil, err
	}
	if quote == nil {
		return nil, fmt.Errorf("无法获取行情，请检查代码格式（sh/sz/bj + 6位数字）")
	}
	kline, err := FetchQuoteKline(ctx, code, days)
	if err != nil {
		return nil, err
	}
	closes := make([]float64, 0, len(kline))
	for _, bar := range kline {
		if bar.Close != nil {
			closes = append(closes, *bar.Close)
		}
	}
	ma := map[string]*float64{
		"5":  ComputeMA(closes, 5),
		"10": ComputeMA(closes, 10),
		"20": ComputeMA(closes, 20),
		"60": ComputeMA(closes, 60),
	}
	notes := make([]string, 0)
	if len(kline) == 0 {
		notes = append(notes, "日K未获取：均线不可用")
	} else if strings.HasPrefix(code, "bj") {
		notes = append(notes, "北交所日K：腾讯接口只返回最近 1 根，MA5/MA10/MA20/MA60 不可用（需要均线请改用其他数据源核对）")
	} else if len(kline) < min(days, 60) {
		notes = append(notes, fmt.Sprintf("日K返回 %d 根（请求 %d 根），不足的均线标 -", len(kline), days))
	}
	return &QuotePayload{
		Quote: quote,
		Kline: kline,
		MA:    ma,
		Notes: notes,
		Note:  "数据来源：腾讯行情公开接口",
	}, nil
}

func QuoteSnapshotTime(ctx context.Context, code string) *time.Time {
	quote, err := FetchQuote(ctx, code)
	if err != nil || quote == nil || len(quote.DateTime) < 14 {
		return nil
	}
	t, err := time.ParseInLocation("20060102150405", quote.DateTime[:14], chinaTZ)
	if err != nil {
		return nil
	}
	return &t
}

var chinaTZ = time.FixedZone("CST", 8*3600)

func ParseIntArg(text string) (int, error) {
	value, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return 0, fmt.Errorf("整数格式错误：%s", text)
	}
	return value, nil
}
