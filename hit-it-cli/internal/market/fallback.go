package market

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/httpc"
)

const (
	tencentQuoteURLBatch = "https://qt.gtimg.cn/q=%s"
	sinaHost             = "https://vip.stock.finance.sina.com.cn"
	sinaRankURL          = sinaHost + "/quotes_service/api/json_v2.php/Market_Center.getHQNodeData?page=%d&num=%d&sort=changepercent&asc=0&node=%s"
	sinaFlowURL          = sinaHost + "/quotes_service/api/json_v2.php/MoneyFlow.ssl_qsfx_zjlrqs?page=1&num=%d&sort=opendate&asc=0&daima=%s"
	f10URL               = "https://datacenter-web.eastmoney.com/api/data/v1/get?reportName=RPT_F10_CORETHEME_BOARDTYPE&columns=%s&pageSize=%d&pageNumber=%d&filter=%s"
	f10BoardColumns      = "SECURITY_CODE,SECURITY_NAME_ABBR,BOARD_CODE,BOARD_NAME,NEW_BOARD_CODE,IS_PRECISE,BOARD_RANK"
	f10IndustryColumns   = "SECURITY_CODE,SECURITY_NAME_ABBR,BOARD_NAME,NEW_BOARD_CODE,BOARD_RANK"
	eastmoneyDataRef     = "https://data.eastmoney.com/"
	sinaRef              = "https://finance.sina.com.cn/"
)

func FetchTencentQuotes(ctx context.Context, codes []string, chunk int) map[string]*Quote {
	if chunk <= 0 {
		chunk = 50
	}
	result := make(map[string]*Quote)
	for start := 0; start < len(codes); start += chunk {
		end := min(start+chunk, len(codes))
		batch := codes[start:end]
		body, err := httpc.Default.Get(
			ctx, fmt.Sprintf(tencentQuoteURLBatch, strings.Join(batch, ",")),
			tencentProxyRef, 20*time.Second,
		)
		if err != nil {
			continue
		}
		for _, quote := range parseQuoteLines(httpc.DecodeGBK(body)) {
			result[quote.Code] = quote
		}
	}
	return result
}

func KlineChangePct(bars []KlineBar, span int) *float64 {
	closes := make([]float64, 0, len(bars))
	for _, bar := range bars {
		if bar.Close != nil && *bar.Close != 0 {
			closes = append(closes, *bar.Close)
		}
	}
	if span <= 0 || len(closes) < span+1 || closes[len(closes)-span-1] == 0 {
		return nil
	}
	return Round((closes[len(closes)-1]/closes[len(closes)-span-1]-1)*100, 2)
}

func FetchTencentMultidayPct(ctx context.Context, code string, days int) (*float64, *float64, string) {
	bars, err := FetchTencentKline(ctx, code, days)
	if err != nil || len(bars) == 0 {
		return nil, nil, ""
	}
	return KlineChangePct(bars, 5), KlineChangePct(bars, 10), bars[len(bars)-1].Date
}

func FetchSinaRank(ctx context.Context, node string, page, num int) ([]map[string]any, error) {
	var rows []map[string]any
	err := httpc.Default.GetJSON(
		ctx, fmt.Sprintf(sinaRankURL, page, num, url.QueryEscape(node)),
		sinaRef, 20*time.Second, &rows,
	)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

type SinaFlowRow struct {
	Date     *string  `json:"date"`
	MainYuan *float64 `json:"main_yuan"`
	NetYuan  *float64 `json:"net_yuan"`
}

func FetchSinaStockFlowHistory(ctx context.Context, code string, days int) ([]SinaFlowRow, error) {
	if days < 1 {
		days = 1
	}
	var raw []map[string]any
	err := httpc.Default.GetJSON(
		ctx, fmt.Sprintf(sinaFlowURL, days, url.QueryEscape(code)),
		sinaRef, 20*time.Second, &raw,
	)
	if err != nil {
		return nil, err
	}
	out := make([]SinaFlowRow, 0, len(raw))
	for _, row := range raw {
		date := StringPtrOrNil(ToString(row["opendate"]))
		out = append(out, SinaFlowRow{
			Date:     date,
			MainYuan: ToFloat(row["r0_net"]),
			NetYuan:  ToFloat(row["netamount"]),
		})
	}
	return out, nil
}

func FetchSinaStockFlow(ctx context.Context, code string) (*string, *float64, *float64) {
	history, err := FetchSinaStockFlowHistory(ctx, code, 1)
	if err != nil || len(history) == 0 {
		return nil, nil, nil
	}
	return history[0].Date, history[0].MainYuan, history[0].NetYuan
}

func withLiteralParens(escaped string) string {
	escaped = strings.ReplaceAll(escaped, "%28", "(")
	escaped = strings.ReplaceAll(escaped, "%29", ")")
	return escaped
}

func FetchF10BoardMembers(ctx context.Context, bkCode string) ([]map[string]any, error) {
	expr := fmt.Sprintf(`(NEW_BOARD_CODE="%s")`, bkCode)
	filter := withLiteralParens(url.QueryEscape(expr))
	members := make([]map[string]any, 0)
	for page := 1; page <= 10; page++ {
		var data map[string]any
		link := fmt.Sprintf(f10URL, url.QueryEscape(f10BoardColumns), 500, page, filter)
		if err := httpc.Default.GetJSON(ctx, link, eastmoneyDataRef, 20*time.Second, &data); err != nil {
			return nil, err
		}
		rows := anyMapSlice(anyMap(data["result"])["data"])
		members = append(members, rows...)
		if len(rows) < 500 {
			break
		}
	}
	return members, nil
}

func FetchF10IndustryMap(ctx context.Context, codes []string) (map[string]string, error) {
	valid := make([]string, 0, len(codes))
	seen := make(map[string]bool)
	for _, code := range codes {
		code = strings.TrimSpace(code)
		if len(code) == 6 && !seen[code] {
			seen[code] = true
			valid = append(valid, code)
		}
	}
	if len(valid) == 0 {
		return map[string]string{}, nil
	}
	quoted := make([]string, 0, len(valid))
	for _, code := range valid {
		quoted = append(quoted, fmt.Sprintf(`"%s"`, code))
	}
	expr := fmt.Sprintf("(SECURITY_CODE in (%s))", strings.Join(quoted, ","))
	filter := withLiteralParens(url.QueryEscape(expr))
	industry := make(map[string]string)
	for page := 1; page <= 6; page++ {
		var data map[string]any
		link := fmt.Sprintf(f10URL, url.QueryEscape(f10IndustryColumns), 500, page, filter)
		if err := httpc.Default.GetJSON(ctx, link, eastmoneyDataRef, 20*time.Second, &data); err != nil {
			return nil, err
		}
		rows := anyMapSlice(anyMap(data["result"])["data"])
		for _, row := range rows {
			if ToString(row["BOARD_RANK"]) != "1" {
				continue
			}
			code := ToString(row["SECURITY_CODE"])
			name := ToString(row["BOARD_NAME"])
			if code != "" && name != "" {
				if _, exists := industry[code]; !exists {
					industry[code] = name
				}
			}
		}
		if len(rows) < 500 || len(industry) >= len(valid) {
			break
		}
	}
	return industry, nil
}

func anyMap(value any) map[string]any {
	if result, ok := value.(map[string]any); ok {
		return result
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
		if row, ok := item.(map[string]any); ok {
			out = append(out, row)
		}
	}
	return out
}

func DecodeAnyJSON(data []byte) map[string]any {
	var out map[string]any
	_ = json.Unmarshal(data, &out)
	return out
}
