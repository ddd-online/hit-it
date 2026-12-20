package market

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/httpc"
)

const (
	eastmoneyFlowURL = "%s/api/qt/stock/fflow/kline/get?lmt=5&klt=101&secid=%s&fields1=f1,f2,f3,f7&fields2=f51,f52,f53,f54,f55,f56,f57,f58,f59,f60,f61,f62,f63,f64,f65"
	eastmoneyMain5   = "%s/api/qt/stock/get?secid=%s&fltt=2&fields=f58,f178"
)

var (
	flowHosts = []string{
		"https://push2.eastmoney.com",
		"https://push2delay.eastmoney.com",
		"https://push2test.eastmoney.com",
	}
	flowSourceNames = map[string]string{
		"eastmoney": "东方财富资金流公开接口（超大单/大单/中单/小单拆分）",
		"sina":      "新浪个股资金流（主力净额＝大单+超大单；拆分未获取）",
	}
)

type FlowLatest struct {
	Date         *string  `json:"date"`
	Main         *float64 `json:"main"`
	Small        *float64 `json:"small"`
	Medium       *float64 `json:"medium"`
	Large        *float64 `json:"large"`
	SuperLarge   *float64 `json:"super_large"`
	Net          *float64 `json:"net,omitempty"`
	AsOf         string   `json:"as_of,omitempty"`
	IsPartialDay bool     `json:"is_partial_day"`
}

type FlowPoint struct {
	Date string   `json:"date"`
	Main *float64 `json:"main"`
}

type CapitalFlowPayload struct {
	Code                string      `json:"code"`
	Name                *string     `json:"name"`
	LatestDay           *FlowLatest `json:"latest_day"`
	Main5d              []FlowPoint `json:"main_5d"`
	Main5dAvailableDays int         `json:"main_5d_available_days"`
	Main5dComplete      bool        `json:"main_5d_complete"`
	Source              string      `json:"source"`
	SourceName          string      `json:"source_name"`
	FallbackReason      *string     `json:"fallback_reason"`
	Limitations         []string    `json:"limitations"`
	Note                string      `json:"note"`
}

func toSecIDFlow(code string) string {
	prefix := code
	if len(code) < 2 {
		return ""
	}
	prefix = code[:2]
	digits := code[2:]
	if len(digits) != 6 {
		return ""
	}
	switch prefix {
	case "sh":
		return "1." + digits
	case "sz", "bj":
		return "0." + digits
	}
	return ""
}

func fetchEastmoneyFlow(ctx context.Context, code string) ([]FlowPoint, *FlowLatest, *string, error) {
	secid := toSecIDFlow(code)
	if secid == "" {
		return nil, nil, nil, fmt.Errorf("无效代码")
	}
	var data map[string]any
	var lastErr error
	for _, host := range flowHosts {
		link := fmt.Sprintf(eastmoneyFlowURL, host, secid)
		if err := httpc.Default.GetJSON(ctx, link, eastmoneyDataRef, 20*time.Second, &data); err != nil {
			lastErr = err
			continue
		}
		break
	}
	if data == nil {
		return nil, nil, nil, lastErr
	}
	node := anyMap(data["data"])
	rawKlines, _ := node["klines"].([]any)
	main5 := make([]FlowPoint, 0)
	var latest *FlowLatest
	for _, raw := range rawKlines {
		parts := strings.Split(ToString(raw), ",")
		if len(parts) < 6 {
			continue
		}
		date := parts[0]
		mainValue := ToFloat(parts[1])
		main5 = append(main5, FlowPoint{Date: date, Main: mainValue})
		latest = &FlowLatest{
			Date:       &date,
			Main:       mainValue,
			Small:      ToFloat(parts[2]),
			Medium:     ToFloat(parts[3]),
			Large:      ToFloat(parts[4]),
			SuperLarge: ToFloat(parts[5]),
		}
	}
	name := StringPtrOrNil(ToString(node["name"]))
	if len(main5) == 0 {
		var fallback map[string]any
		for _, host := range flowHosts {
			link := fmt.Sprintf(eastmoneyMain5, host, secid)
			if err := httpc.Default.GetJSON(ctx, link, eastmoneyDataRef, 20*time.Second, &fallback); err != nil {
				continue
			}
			break
		}
		node = anyMap(fallback["data"])
		if name == nil {
			name = StringPtrOrNil(ToString(node["f58"]))
		}
		if rawList := ToString(node["f178"]); rawList != "" {
			var rows []map[string]any
			if json.Unmarshal([]byte(rawList), &rows) == nil {
				for _, row := range rows {
					amount := ToFloat(row["mainNetAmt"])
					if amount != nil {
						date := ToString(row["date"])
						main5 = append(main5, FlowPoint{Date: date, Main: amount})
					}
				}
			}
		}
	}
	// 去掉主值为空的记录，保持与旧行为一致。
	filtered := make([]FlowPoint, 0, len(main5))
	for _, row := range main5 {
		if row.Main != nil {
			filtered = append(filtered, row)
		}
	}
	return filtered, latest, name, nil
}

func fetchSinaFlow(ctx context.Context, code string) ([]FlowPoint, *FlowLatest, *string, error) {
	rows, err := FetchSinaStockFlowHistory(ctx, code, 6)
	if err != nil || len(rows) == 0 {
		if err == nil {
			err = fmt.Errorf("新浪资金流未返回该股数据")
		}
		return nil, nil, nil, err
	}
	latestRow := rows[0]
	var latestDate *string
	if latestRow.Date != nil {
		value := *latestRow.Date
		latestDate = &value
	}
	latest := &FlowLatest{
		Date: latestDate,
		Main: latestRow.MainYuan,
		Net:  latestRow.NetYuan,
	}
	quotes := FetchTencentQuotes(ctx, []string{code}, 50)
	var name *string
	if quote := quotes[code]; quote != nil {
		value := quote.Name
		name = &value
	}
	main5 := make([]FlowPoint, 0, min(5, len(rows)))
	for i := min(5, len(rows)) - 1; i >= 0; i-- {
		date := ""
		if rows[i].Date != nil {
			date = *rows[i].Date
		}
		main5 = append(main5, FlowPoint{Date: date, Main: rows[i].MainYuan})
	}
	return main5, latest, name, nil
}

func flowDayIsPartial(latestDate *string, snapshot time.Time) bool {
	if latestDate == nil {
		return false
	}
	dateText := strings.TrimSpace(*latestDate)
	if len(dateText) > 10 {
		dateText = dateText[:10]
	}
	return dateText == snapshot.Format("2006-01-02") && snapshot.Hour() < 15
}

func annotateFlowLatest(latest *FlowLatest, snapshot time.Time) *FlowLatest {
	if latest == nil {
		return nil
	}
	copy := *latest
	copy.AsOf = snapshot.Format("2006-01-02T15:04:05+08:00")
	copy.IsPartialDay = flowDayIsPartial(copy.Date, snapshot)
	return &copy
}

func FetchCapitalFlow(ctx context.Context, code, source string) (*CapitalFlowPayload, error) {
	if source == "" {
		source = "auto"
	}
	snapshotTime := QuoteSnapshotTime(ctx, code)
	var snapshot time.Time
	if snapshotTime != nil {
		snapshot = snapshotTime.In(chinaTZ)
	} else {
		snapshot = time.Now().In(chinaTZ)
	}
	order := []string{"eastmoney", "sina"}
	if source == "eastmoney" {
		order = []string{"eastmoney"}
	} else if source == "sina" {
		order = []string{"sina"}
	}
	errorsList := make([]string, 0)
	for _, candidate := range order {
		var main5 []FlowPoint
		var latest *FlowLatest
		var name *string
		var err error
		if candidate == "eastmoney" {
			main5, latest, name, err = fetchEastmoneyFlow(ctx, code)
		} else {
			main5, latest, name, err = fetchSinaFlow(ctx, code)
		}
		if err != nil {
			errorsList = append(errorsList, flowSourceNames[candidate]+"："+err.Error())
			continue
		}
		if latest == nil && len(main5) == 0 {
			errorsList = append(errorsList, flowSourceNames[candidate]+"：接口无数据")
			continue
		}
		availableDays := len(main5)
		complete := availableDays >= 5
		if source == "auto" && candidate == "eastmoney" && !complete {
			errorsList = append(errorsList, fmt.Sprintf("%s：东财近5日序列仅 %d 日，切换到备用源", flowSourceNames[candidate], availableDays))
			continue
		}
		limitations := make([]string, 0)
		if !complete {
			limitations = append(limitations, fmt.Sprintf("近5日主力序列仅获取 %d 日，不能作为完整趋势", availableDays))
		}
		latest = annotateFlowLatest(latest, snapshot)
		if latest != nil && latest.IsPartialDay {
			limitations = append(limitations, fmt.Sprintf(
				"最新交易日为部分日，只能表述为截至 %s 的净额；不得与已完成交易日并列统计连续流入/流出",
				latest.AsOf[11:16]))
		}
		var reason *string
		if len(errorsList) > 0 {
			text := strings.Join(errorsList, "；")
			reason = &text
		}
		return &CapitalFlowPayload{
			Code:                code,
			Name:                name,
			LatestDay:           latest,
			Main5d:              main5,
			Main5dAvailableDays: availableDays,
			Main5dComplete:      complete,
			Source:              candidate,
			SourceName:          flowSourceNames[candidate],
			FallbackReason:      reason,
			Limitations:         limitations,
			Note:                fmt.Sprintf("数据来源：%s（单位：元）", flowSourceNames[candidate]),
		}, nil
	}
	return nil, fmt.Errorf("%s", strings.Join(errorsList, "；"))
}
