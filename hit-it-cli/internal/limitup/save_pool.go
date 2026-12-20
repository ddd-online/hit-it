package limitup

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/market"
)

type SavePoolResult struct {
	Path        string
	Payload     *SavedPool
	Created     bool
	DataDate    string
	QuoteDate   *string
	Source      string
	SourceName  string
	Limitations []string
}

func themesForCode(code string, concepts map[string][]market.Concept) []string {
	rows := concepts[code]
	themes := make([]string, 0)
	seen := make(map[string]bool)
	name := ""
	for _, row := range rows {
		if row.IsPrecise && row.BoardName != nil && *row.BoardName != "" && !seen[*row.BoardName] {
			seen[*row.BoardName] = true
			themes = append(themes, *row.BoardName)
		}
		if row.SecurityName != nil && name == "" {
			name = *row.SecurityName
		}
	}
	if strings.Contains(name, "东方") && !seen["名称组:东方系"] {
		themes = append(themes, "名称组:东方系")
	}
	if strings.ContainsAny(name, "羊洋阳扬") && !seen["名称组:羊字辈"] {
		themes = append(themes, "名称组:羊字辈")
	}
	return themes
}

func hydrateRowThemes(ctx context.Context, rows []PoolRow) error {
	codes := make([]string, 0, len(rows))
	seen := make(map[string]bool)
	for _, row := range rows {
		if row.Code != "" && !seen[row.Code] {
			seen[row.Code] = true
			codes = append(codes, row.Code)
		}
	}
	if len(codes) == 0 {
		return nil
	}
	concepts, err := market.FetchConcepts(ctx, codes)
	if err != nil {
		return err
	}
	for i := range rows {
		rows[i].Themes = themesForCode(rows[i].Code, concepts)
	}
	return nil
}

func MarketClosed(snapshot time.Time, dataDate, quoteDate string) bool {
	if quoteDate != strings.ReplaceAll(dataDate, "-", "") {
		return false
	}
	now := snapshot.In(chinaTZ)
	if dataDate < now.Format("2006-01-02") {
		return true
	}
	return dataDate == now.Format("2006-01-02") && (now.Hour() > 15 || (now.Hour() == 15 && now.Minute() >= 0))
}

func digestHistoryRows(ctx context.Context, rows []HistoryRow) ([]PoolRow, error) {
	poolRows := HistoryRowsToPool(rows)
	return poolRows, nil
}

func SaveLimitPool(ctx context.Context, dateText string) (*SavePoolResult, error) {
	var dataDate, source, sourceName string
	var quoteDate *string
	var rows []PoolRow
	var marketData map[string]any
	var limitations []string

	if dateText != "" {
		if len(dateText) != 8 || !allDigits(dateText) {
			return nil, fmt.Errorf("--date 格式应为 YYYYMMDD")
		}
		payload, err := FetchLimitUp(ctx, LimitUpOptions{Date: dateText})
		if err == nil && payload.BaseDate == dateText && payload.DataAvailable && len(payload.ZtRows) > 0 {
			dataDate = isoFromCompact(payload.BaseDate)
			quoteDate = payload.QuoteDate
			rows = append(rows, payload.ZtRows...)
			source = "eastmoney-push2ex"
			sourceName = "东方财富 push2ex 涨停池"
			marketData = overviewMap(payload)
			limitations = []string{
				"涨停池不含 ST 与科创板",
				"题材来自生成时 F10 精确概念，后续可能变动",
			}
		} else {
			history, historyErr := FetchHistory(ctx, dateText)
			if historyErr != nil {
				return nil, historyErr
			}
			if len(history.Rows) == 0 {
				return nil, fmt.Errorf("%s 未获取到涨停池数据", dateText)
			}
			poolRows, hydrateErr := digestHistoryRows(ctx, history.Rows)
			if hydrateErr != nil {
				return nil, hydrateErr
			}
			dataDate = isoFromCompact(dateText)
			quoteDate = &dateText
			rows = poolRows
			source = "10jqka-history"
			sourceName = history.Source
			marketData = map[string]any{
				"zt_count":      len(poolRows),
				"dt_count":      nil,
				"zb_count":      nil,
				"seal_rate_pct": nil,
			}
			limitations = append(append([]string{}, history.Limitations...),
				"历史池只保存涨停成功池，不包含炸板池和跌停池",
				"同花顺窗口板数仅在窗口天数等于涨停次数时记为当前连板",
			)
		}
	} else {
		payload, err := FetchLimitUp(ctx, LimitUpOptions{})
		if err != nil {
			return nil, err
		}
		if !payload.DataAvailable || len(payload.ZtRows) == 0 {
			return nil, fmt.Errorf("%s 未取到涨停池数据", payload.BaseDate)
		}
		quoteDate = payload.QuoteDate
		snapshot := time.Now().In(chinaTZ)
		dataDate = isoFromCompact(payload.BaseDate)
		if !MarketClosed(snapshot, dataDate, valueOrEmpty(payload.QuoteDate)) {
			return nil, fmt.Errorf("当日行情尚未收盘，不能保存涨停池")
		}
		quoteDate = payload.QuoteDate
		rows = append(rows, payload.ZtRows...)
		for i := range rows {
			if value, ok := payload.OneWord[rows[i].Code]; ok && value != nil && *value {
				flag := true
				rows[i].OneWord = &flag
			}
		}
		source = "eastmoney-push2ex"
		sourceName = "东方财富 push2ex 涨停池"
		marketData = overviewMap(payload)
		limitations = []string{
			"涨停池不含 ST 与科创板",
			"题材来自生成时 F10 精确概念，后续可能变动",
		}
	}

	if err := hydrateRowThemes(ctx, rows); err != nil {
		return nil, err
	}
	payload := buildLimitPoolPayload(
		dataDate, rows, time.Now().In(chinaTZ).Format(time.RFC3339),
		source, sourceName, quoteDate, marketData, limitations,
	)
	path := BuildLimitPoolPath(dataDate)
	created, err := WriteLimitPool(path, payload)
	if err != nil {
		return nil, err
	}
	if !created {
		loaded, loadErr := LoadLimitPool(path, dataDate)
		if loadErr != nil {
			return nil, loadErr
		}
		payload = loaded
	}
	return &SavePoolResult{
		Path:        path,
		Payload:     payload,
		Created:     created,
		DataDate:    dataDate,
		QuoteDate:   quoteDate,
		Source:      source,
		SourceName:  sourceName,
		Limitations: limitations,
	}, nil
}

func overviewMap(payload *LimitUpPayload) map[string]any {
	return map[string]any{
		"zt_count":           payload.Overview.ZtCount,
		"dt_count":           payload.Overview.DtCount,
		"zb_count":           payload.Overview.ZbCount,
		"prev_zt_count":      payload.Overview.PrevZtCount,
		"prev_dt_count":      payload.Overview.PrevDtCount,
		"prev_zb_count":      payload.Overview.PrevZbCount,
		"seal_rate_pct":      payload.Overview.SealRatePct,
		"prev_seal_rate_pct": payload.Overview.PrevSealRatePct,
		"max_board":          payload.Overview.MaxBoard,
		"two_plus_count":     payload.Overview.TwoPlusCount,
		"board_counts":       payload.Overview.BoardCounts,
	}
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
