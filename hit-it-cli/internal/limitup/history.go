package limitup

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/httpc"
	"github.com/ddd-online/hit-it/hit-it-cli/internal/market"
)

const historyPoolURL = "https://data.10jqka.com.cn/dataapi/limit_up/limit_up_pool?page=%d&limit=200&field=199112,10,9001,330323,330324,330325,9002,330329,133971,133970,1968584,3475914,9003,9004&filter=HS,GEM2STAR&order_field=330324&order_type=0&date=%s"

type HistoryPayload struct {
	Date          string       `json:"date"`
	DataAvailable bool         `json:"data_available"`
	Rows          []HistoryRow `json:"rows"`
	Count         int          `json:"count"`
	ReportedTotal *int         `json:"reported_total"`
	Source        string       `json:"source"`
	Limitations   []string     `json:"limitations"`
}

func decodeBoard(value any) (*int, *int) {
	raw := toInt(value)
	if raw == nil {
		return nil, nil
	}
	days := *raw & 0xFFFF
	count := *raw >> 16
	return &days, &count
}

func formatEpochTime(value any) *string {
	raw := toInt(value)
	if raw == nil {
		return nil
	}
	text := time.Unix(int64(*raw), 0).In(chinaTZ).Format("15:04:05")
	return &text
}

func normalizeHistoryRow(row map[string]any) *HistoryRow {
	code := market.InferSecCode(market.ToString(row["code"]))
	if code == "" {
		return nil
	}
	days, windowCount := decodeBoard(row["high_days_value"])
	var exactBoard *int
	if days != nil && windowCount != nil && *days != 0 && *windowCount != 0 && *days == *windowCount {
		value := *windowCount
		exactBoard = &value
	}
	reason := strings.TrimSpace(market.ToString(row["reason_type"]))
	tags := make([]string, 0)
	for _, tag := range strings.Split(reason, "+") {
		tag = strings.TrimSpace(tag)
		if tag != "" {
			tags = append(tags, tag)
		}
	}
	var reasonPtr *string
	if reason != "" {
		reasonPtr = &reason
	}
	return &HistoryRow{
		Code:             code,
		Name:             market.ToString(row["name"]),
		Price:            market.ToFloat(row["latest"]),
		ChangePct:        market.ToFloat(row["change_rate"]),
		TurnoverPct:      market.ToFloat(row["turnover_rate"]),
		MarketType:       row["market_type"],
		LimitUpType:      row["limit_up_type"],
		BoardDays:        days,
		BoardWindowCount: windowCount,
		BoardCount:       exactBoard,
		BoardWindow:      row["high_days"],
		OpenCount:        toInt(row["open_num"]),
		FirstSeal:        formatEpochTime(row["first_limit_up_time"]),
		LastSeal:         formatEpochTime(row["last_limit_up_time"]),
		SealAmountYuan:   market.ToFloat(row["order_amount"]),
		SealVolume:       market.ToFloat(row["order_volume"]),
		MarketCapYuan:    market.ToFloat(row["currency_value"]),
		ReasonText:       reasonPtr,
		ReasonTags:       tags,
		ChangeTag:        row["change_tag"],
	}
}

func FetchHistory(ctx context.Context, date string) (*HistoryPayload, error) {
	if len(date) != 8 || !allDigits(date) {
		return nil, fmt.Errorf("--date 格式应为 YYYYMMDD")
	}
	rows := make([]HistoryRow, 0)
	var total *int
	for page := 1; page <= 20; page++ {
		link := fmt.Sprintf(historyPoolURL, page, url.QueryEscape(date))
		var doc map[string]any
		if err := httpc.Default.GetJSON(ctx, link, "https://data.10jqka.com.cn/", 25*time.Second, &doc); err != nil {
			return nil, err
		}
		if status := toInt(doc["status_code"]); status != nil && *status != 0 {
			return nil, fmt.Errorf("同花顺接口返回 status_code=%d", *status)
		}
		data := anyMap(doc["data"])
		pageInfo := anyMap(data["page"])
		total = toInt(pageInfo["total"])
		batch := anyMapSlice(data["info"])
		for _, raw := range batch {
			if row := normalizeHistoryRow(raw); row != nil {
				rows = append(rows, *row)
			}
		}
		if len(batch) == 0 || (total != nil && len(rows) >= *total) {
			break
		}
	}
	return &HistoryPayload{
		Date:          date,
		DataAvailable: len(rows) > 0,
		Rows:          rows,
		Count:         len(rows),
		ReportedTotal: total,
		Source:        "同花顺公开历史涨停池",
		Limitations: []string{
			"仅涨停成功池，不含炸板池和跌停池",
			"历史结果不包含逐笔行情与分时",
			"high_days_value 表示窗口内涨停次数，仅天数等于板数时可确认当前连板",
		},
	}, nil
}

func HistoryRowsToPool(rows []HistoryRow) []PoolRow {
	out := make([]PoolRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToPoolRow())
	}
	return out
}
