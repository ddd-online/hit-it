package limitup

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type PoolStock struct {
	Code             string   `json:"code"`
	Name             string   `json:"name"`
	BoardCount       *int     `json:"board_count"`
	Industry         *string  `json:"industry"`
	Price            *float64 `json:"price"`
	Pct              *float64 `json:"pct"`
	AmountYi         *float64 `json:"amount_yi"`
	FloatCapYi       *float64 `json:"float_cap_yi"`
	TotalCapYi       *float64 `json:"total_cap_yi"`
	TurnoverPct      *float64 `json:"turnover_pct"`
	FirstSeal        string   `json:"first_seal"`
	LastSeal         string   `json:"last_seal"`
	BreakCount       *int     `json:"break_count"`
	SealFundYi       *float64 `json:"seal_fund_yi"`
	ZtStat           string   `json:"zt_stat"`
	BoardDays        *int     `json:"board_days"`
	BoardWindowCount *int     `json:"board_window_count"`
	OneWord          *bool    `json:"one_word"`
	Themes           []string `json:"themes"`
}

func (s PoolStock) ToRow() PoolRow {
	industry := ""
	if s.Industry != nil {
		industry = *s.Industry
	}
	return PoolRow{
		Code:             s.Code,
		Name:             s.Name,
		BoardCount:       s.BoardCount,
		Industry:         industry,
		Price:            s.Price,
		Pct:              s.Pct,
		AmountYi:         s.AmountYi,
		FloatCapYi:       s.FloatCapYi,
		TotalCapYi:       s.TotalCapYi,
		TurnoverPct:      s.TurnoverPct,
		FirstSeal:        s.FirstSeal,
		LastSeal:         s.LastSeal,
		BreakCount:       s.BreakCount,
		SealFundYi:       s.SealFundYi,
		ZtStat:           s.ZtStat,
		BoardDays:        s.BoardDays,
		BoardWindowCount: s.BoardWindowCount,
		OneWord:          s.OneWord,
		Themes:           s.Themes,
	}
}

func normalizePoolStock(row PoolRow) PoolStock {
	industry := row.Industry
	pct := row.PctValue()
	breakCount := row.Break()
	seal := row.SealYi()
	themes := append([]string(nil), row.Themes...)
	if themes == nil {
		themes = []string{}
	}
	return PoolStock{
		Code:             row.Code,
		Name:             row.Name,
		BoardCount:       row.BoardCount,
		Industry:         &industry,
		Price:            row.Price,
		Pct:              pct,
		AmountYi:         row.AmountYi,
		FloatCapYi:       row.FloatCapYi,
		TotalCapYi:       row.TotalCapYi,
		TurnoverPct:      row.TurnoverPct,
		FirstSeal:        row.FirstSeal,
		LastSeal:         row.LastSeal,
		BreakCount:       breakCount,
		SealFundYi:       seal,
		ZtStat:           row.ZtStat,
		BoardDays:        row.BoardDays,
		BoardWindowCount: row.BoardWindowCount,
		OneWord:          row.OneWord,
		Themes:           themes,
	}
}

type SavedPool struct {
	Schema      string         `json:"schema"`
	DataDate    string         `json:"data_date"`
	GeneratedAt string         `json:"generated_at"`
	QuoteDate   *string        `json:"quote_date"`
	Closed      bool           `json:"closed"`
	Source      string         `json:"source"`
	SourceName  string         `json:"source_name"`
	Market      map[string]any `json:"market"`
	Summary     map[string]any `json:"summary"`
	Stocks      []PoolStock    `json:"stocks"`
	Limitations []string       `json:"limitations"`
	Note        string         `json:"note"`
}

func (p *SavedPool) Rows() []PoolRow {
	rows := make([]PoolRow, 0, len(p.Stocks))
	for _, stock := range p.Stocks {
		rows = append(rows, stock.ToRow())
	}
	return rows
}

func BuildLimitPoolPath(dataDate string) string {
	wd, _ := os.Getwd()
	return filepath.Join(wd, "report", "涨停池", dataDate+".json")
}

func LoadLimitPool(path, dataDate string) (*SavedPool, error) {
	body, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("涨停池文件读取失败：%s（%v）", path, err)
	}
	var payload SavedPool
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("涨停池文件读取失败：%s（%v）", path, err)
	}
	if payload.DataDate != dataDate {
		return nil, fmt.Errorf("涨停池日期不匹配：%s 应为 %s", path, dataDate)
	}
	if payload.Stocks == nil {
		return nil, fmt.Errorf("涨停池文件缺少 stocks：%s", path)
	}
	return &payload, nil
}

func WriteLimitPool(path string, payload *SavedPool) (bool, error) {
	if _, err := os.Stat(path); err == nil {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	body, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return false, err
	}
	if err := os.WriteFile(path, append(body, '\n'), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

func loadSavedPreviousPool(baseDate time.Time, poolDir string, expectedDate *time.Time) (time.Time, *SavedPool, error) {
	dir := poolDir
	if dir == "" {
		wd, _ := os.Getwd()
		dir = filepath.Join(wd, "report", "涨停池")
	}
	type candidate struct {
		date time.Time
		path string
	}
	candidates := make([]candidate, 0)
	if expectedDate != nil {
		path := filepath.Join(dir, expectedDate.Format("2006-01-02")+".json")
		if _, err := os.Stat(path); err != nil {
			return time.Time{}, nil, fmt.Errorf(
				"前一日涨停池文件不存在：%s；请先运行 save_limit_pool.py --date %s",
				path, expectedDate.Format("20060102"))
		}
		candidates = append(candidates, candidate{date: *expectedDate, path: path})
	} else {
		entries, err := os.ReadDir(dir)
		if err == nil {
			for _, entry := range entries {
				if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
					continue
				}
				stem := strings.TrimSuffix(entry.Name(), ".json")
				fileDate, parseErr := time.ParseInLocation("2006-01-02", stem, chinaTZ)
				if parseErr != nil || !fileDate.Before(baseDate) {
					continue
				}
				candidates = append(candidates, candidate{
					date: fileDate,
					path: filepath.Join(dir, entry.Name()),
				})
			}
		}
		if len(candidates) == 0 {
			return time.Time{}, nil, fmt.Errorf(
				"前一日涨停池文件不存在：%s；请先运行 save_limit_pool.py --date YYYYMMDD", dir)
		}
	}
	best := candidates[0]
	for _, candidate := range candidates[1:] {
		if candidate.date.After(best.date) {
			best = candidate
		}
	}
	expected := best.date.Format("2006-01-02")
	payload, err := LoadLimitPool(best.path, expected)
	if err != nil {
		return time.Time{}, nil, err
	}
	if payload == nil {
		return time.Time{}, nil, fmt.Errorf("涨停池文件不存在：%s", best.path)
	}
	return best.date, payload, nil
}

func buildLimitPoolPayload(dataDate string, rows []PoolRow, generatedAt, source, sourceName string,
	quoteDate *string, marketData map[string]any, limitations []string) *SavedPool {
	stocks := make([]PoolStock, 0, len(rows))
	for _, row := range rows {
		stocks = append(stocks, normalizePoolStock(row))
	}
	sort.SliceStable(stocks, func(i, j int) bool {
		bi, bj := 0, 0
		if stocks[i].BoardCount != nil {
			bi = *stocks[i].BoardCount
		}
		if stocks[j].BoardCount != nil {
			bj = *stocks[j].BoardCount
		}
		if bi != bj {
			return bi > bj
		}
		if stocks[i].FirstSeal != stocks[j].FirstSeal {
			return stocks[i].FirstSeal < stocks[j].FirstSeal
		}
		return stocks[i].Code < stocks[j].Code
	})
	boardCounts := make(map[string]int)
	industryCounts := make(map[string]int)
	themeRows := make(map[string][]PoolStock)
	for _, stock := range stocks {
		if stock.BoardCount != nil {
			boardCounts[fmt.Sprint(*stock.BoardCount)]++
		} else {
			boardCounts["未获取"]++
		}
		industry := "未获取"
		if stock.Industry != nil && *stock.Industry != "" {
			industry = *stock.Industry
		}
		industryCounts[industry]++
		for _, theme := range stock.Themes {
			themeRows[theme] = append(themeRows[theme], stock)
		}
	}
	var maxBoard *int
	maxStocks := make([]map[string]any, 0)
	for _, stock := range stocks {
		if stock.BoardCount != nil && (maxBoard == nil || *stock.BoardCount > *maxBoard) {
			value := *stock.BoardCount
			maxBoard = &value
		}
	}
	if maxBoard != nil {
		for _, stock := range stocks {
			if stock.BoardCount != nil && *stock.BoardCount == *maxBoard {
				maxStocks = append(maxStocks, map[string]any{"code": stock.Code, "name": stock.Name})
			}
		}
	}
	themes := make([]map[string]any, 0, len(themeRows))
	for theme, items := range themeRows {
		max := 0
		codes := make([]string, 0, len(items))
		for _, stock := range items {
			codes = append(codes, stock.Code)
			if stock.BoardCount != nil && *stock.BoardCount > max {
				max = *stock.BoardCount
			}
		}
		themes = append(themes, map[string]any{
			"theme": theme, "count": len(items), "max_board": max, "codes": codes,
		})
	}
	sort.SliceStable(themes, func(i, j int) bool {
		ci, cj := themes[i]["count"].(int), themes[j]["count"].(int)
		if ci != cj {
			return ci > cj
		}
		mi, mj := themes[i]["max_board"].(int), themes[j]["max_board"].(int)
		if mi != mj {
			return mi > mj
		}
		return themes[i]["theme"].(string) < themes[j]["theme"].(string)
	})
	industries := make([]map[string]any, 0, len(industryCounts))
	for industry, count := range industryCounts {
		industries = append(industries, map[string]any{"industry": industry, "count": count})
	}
	sort.SliceStable(industries, func(i, j int) bool {
		ci, cj := industries[i]["count"].(int), industries[j]["count"].(int)
		if ci != cj {
			return ci > cj
		}
		return industries[i]["industry"].(string) < industries[j]["industry"].(string)
	})
	summary := map[string]any{
		"count":            len(stocks),
		"max_board":        maxBoard,
		"max_board_stocks": maxStocks,
		"board_counts":     boardCounts,
		"industries":       industries,
		"themes":           themes,
	}
	return &SavedPool{
		Schema:      "limit-report.limit-pool.v1",
		DataDate:    dataDate,
		GeneratedAt: generatedAt,
		QuoteDate:   quoteDate,
		Closed:      true,
		Source:      source,
		SourceName:  sourceName,
		Market:      marketData,
		Summary:     summary,
		Stocks:      stocks,
		Limitations: limitations,
		Note:        "本文件只保存涨停池事实和题材归属；不预设筛选口径。",
	}
}
