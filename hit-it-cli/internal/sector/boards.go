package sector

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/httpc"
	"github.com/ddd-online/hit-it/hit-it-cli/internal/market"
)

const (
	eastmoneyBoardsRef = "https://data.eastmoney.com/"
	tencentBoardsRef   = "https://gu.qq.com/"
	eastmoneyPageSize  = 100
	eastmoneyMaxPages  = 12
	tencentPageSize    = 200
	tencentMaxPages    = 8
	tencentKlineDays   = 12
	gain10PresortCap   = 100
)

var (
	eastmoneyBoardHosts = []string{
		"https://push2.eastmoney.com",
		"https://push2delay.eastmoney.com",
		"https://push2test.eastmoney.com",
	}
	boardFS = map[string]string{
		"industry": "m:90+t:2+f:!50",
		"concept":  "m:90+t:3+f:!50",
		"all":      "m:90+t:2+f:!50,m:90+t:3+f:!50",
	}
	boardTypeNames = map[string]string{
		"industry": "行业板块",
		"concept":  "概念板块",
		"all":      "行业+概念板块",
	}
	boardSortFields = map[string]string{
		"change": "f3",
		"flow":   "f62",
		"amount": "f6",
		"gain5":  "f109",
		"gain10": "f160",
	}
	boardSortNames = map[string]string{
		"change": "当日涨跌幅",
		"flow":   "主力净流入",
		"amount": "成交额",
		"gain5":  "近5日涨跌幅",
		"gain10": "近10日涨跌幅",
	}
	tencentBoardTypes = map[string][]string{
		"industry": {"hy"},
		"concept":  {"gn"},
		"all":      {"hy", "gn"},
	}
	boardSourceNames = map[string]string{
		"eastmoney": "东方财富板块行情（push2 clist）",
		"tencent":   "腾讯板块行情（板块榜 + 板块指数日K）",
	}
	boardSourceOrder = map[string][]string{
		"auto":      {"eastmoney", "tencent"},
		"eastmoney": {"eastmoney"},
		"tencent":   {"tencent"},
	}
)

type BoardRow struct {
	Code                string   `json:"code"`
	Name                string   `json:"name"`
	Index               *float64 `json:"index"`
	ChangePct           *float64 `json:"change_pct"`
	Change5Pct          *float64 `json:"change5_pct"`
	Change10Pct         *float64 `json:"change10_pct"`
	Change10Duplicate   bool     `json:"change10_duplicate,omitempty"`
	LeaderName          string   `json:"leader_name"`
	LeaderCode          *string  `json:"leader_code"`
	LeaderChangePct     *float64 `json:"leader_change_pct"`
	UpCount             *float64 `json:"up_count"`
	DownCount           *float64 `json:"down_count"`
	AmountYi            *float64 `json:"amount_yi"`
	TurnoverPct         *float64 `json:"turnover_pct"`
	MainInflowYi        *float64 `json:"main_inflow_yi"`
	MainInflow5Yi       *float64 `json:"main_inflow5_yi"`
	MainInflow20Yi      *float64 `json:"main_inflow20_yi"`
	TS                  *float64 `json:"ts"`
	QuoteDate           *string  `json:"quote_date"`
	SourceBoardCode     *string  `json:"-"`
	DownstreamSupported bool     `json:"-"`
	DownstreamReason    *string  `json:"-"`
}

type BoardFieldQuality struct {
	Available int    `json:"available"`
	Missing   int    `json:"missing"`
	Status    string `json:"status"`
}

type BoardsOptions struct {
	Type   string
	Sort   string
	Top    int
	Search []string
	Source string
}

type BoardsPayload struct {
	BoardType           string                       `json:"board_type"`
	BoardTypeName       string                       `json:"board_type_name"`
	Sort                string                       `json:"sort"`
	SortName            string                       `json:"sort_name"`
	Top                 int                          `json:"top"`
	Search              []string                     `json:"search"`
	Source              string                       `json:"source"`
	SourceName          string                       `json:"source_name"`
	QuoteTime           *string                      `json:"quote_time"`
	Rows                []BoardRow                   `json:"rows"`
	SourceBoardCode     *string                      `json:"source_board_code"`
	DownstreamSupported bool                         `json:"downstream_supported"`
	DownstreamReason    *string                      `json:"downstream_reason"`
	FieldQuality        map[string]BoardFieldQuality `json:"field_quality"`
	Limitations         []string                     `json:"limitations"`
	Note                string                       `json:"note"`
}

type boardMeta struct {
	Same510       bool
	Gain10Partial bool
}

func fetchEastmoneyPage(ctx context.Context, boardType, sortKey string, page, pageSize int) ([]map[string]any, error) {
	var lastError error
	fields := "f2,f3,f6,f8,f12,f13,f14,f62,f104,f105,f109,f124,f128,f136,f140,f141,f160"
	urlTpl := "%s/api/qt/clist/get?pn=%d&pz=%d&po=1&np=1&fltt=2&invt=2&fid=%s&fs=%s&fields=%s"
	for _, host := range eastmoneyBoardHosts {
		link := fmt.Sprintf(urlTpl, host, page, pageSize, boardSortFields[sortKey], boardFS[boardType], fields)
		var doc map[string]any
		if err := httpc.Default.GetJSON(ctx, link, eastmoneyBoardsRef, 20*time.Second, &doc); err != nil {
			lastError = err
			continue
		}
		rc := int(market.ToFloat64(doc["rc"]))
		if rc != 0 {
			lastError = fmt.Errorf("第 %d 页接口无数据 rc=%d", page, rc)
			continue
		}
		data := mapStringAny(doc["data"])
		return mapSlice(data["diff"]), nil
	}
	if lastError == nil {
		lastError = fmt.Errorf("接口无数据")
	}
	return nil, fmt.Errorf("东方财富板块接口第 %d 页拉取失败：%v", page, lastError)
}

func yiOrNil(value any) *float64 {
	num := market.ToFloat(value)
	if num == nil {
		return nil
	}
	return market.Round(*num/1e8, 2)
}

func wanToYi(value any) *float64 {
	num := market.ToFloat(value)
	if num == nil {
		return nil
	}
	return market.Round(*num/10000.0, 2)
}

func normalizeEastmoneyRows(diff []map[string]any) []BoardRow {
	rows := make([]BoardRow, 0, len(diff))
	for _, raw := range diff {
		bk := market.ToString(raw["f12"])
		if !strings.HasPrefix(bk, "BK") {
			continue
		}
		leaderDigits := market.ToString(raw["f140"])
		var leaderCode *string
		if len(leaderDigits) == 6 && allDigits(leaderDigits) {
			value := market.ToSecCode(market.ToString(raw["f141"]), leaderDigits)
			leaderCode = &value
		}
		name := market.ToString(raw["f14"])
		if name == "" {
			name = "-"
		}
		leaderName := market.ToString(raw["f128"])
		if leaderName == "" {
			leaderName = "-"
		}
		rows = append(rows, BoardRow{
			Code:            bk,
			Name:            name,
			Index:           market.ToFloat(raw["f2"]),
			ChangePct:       market.ToFloat(raw["f3"]),
			Change5Pct:      market.ToFloat(raw["f109"]),
			Change10Pct:     market.ToFloat(raw["f160"]),
			LeaderName:      leaderName,
			LeaderCode:      leaderCode,
			LeaderChangePct: market.ToFloat(raw["f136"]),
			UpCount:         market.ToFloat(raw["f104"]),
			DownCount:       market.ToFloat(raw["f105"]),
			AmountYi:        yiOrNil(raw["f6"]),
			TurnoverPct:     market.ToFloat(raw["f8"]),
			MainInflowYi:    yiOrNil(raw["f62"]),
			TS:              market.ToFloat(raw["f124"]),
		})
	}
	clearDuplicateBoardGain10(rows)
	return rows
}

func clearDuplicateBoardGain10(rows []BoardRow) bool {
	pairs := make([][2]float64, 0)
	for _, row := range rows {
		if row.Change5Pct != nil && row.Change10Pct != nil {
			pairs = append(pairs, [2]float64{*row.Change5Pct, *row.Change10Pct})
		}
	}
	duplicate := len(pairs) >= 2
	if duplicate {
		for _, pair := range pairs {
			if pair[0] != pair[1] {
				duplicate = false
				break
			}
		}
	}
	if duplicate {
		for i := range rows {
			rows[i].Change10Pct = nil
			rows[i].Change10Duplicate = true
		}
	}
	return duplicate
}

func fetchEastmoneyRows(ctx context.Context, opts BoardsOptions) ([]BoardRow, error) {
	diff := make([]map[string]any, 0)
	for page := 1; page <= eastmoneyMaxPages; page++ {
		rows, err := fetchEastmoneyPage(ctx, opts.Type, opts.Sort, page, eastmoneyPageSize)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			break
		}
		diff = append(diff, rows...)
		if len(rows) < eastmoneyPageSize {
			break
		}
		if len(opts.Search) == 0 && len(diff) >= opts.Top+eastmoneyPageSize {
			break
		}
	}
	return normalizeEastmoneyRows(diff), nil
}

func fetchTencentPage(ctx context.Context, boardType string, offset, count int) ([]map[string]any, error) {
	link := fmt.Sprintf(
		"https://proxy.finance.qq.com/cgi/cgi-bin/rank/pt/getRank?board_type=%s&sort_type=price&direct=down&offset=%d&count=%d",
		boardType, offset, count)
	var doc map[string]any
	if err := httpc.Default.GetJSON(ctx, link, tencentBoardsRef, 20*time.Second, &doc); err != nil {
		return nil, err
	}
	rows := mapSlice(mapStringAny(doc["data"])["rank_list"])
	if int(market.ToFloat64(doc["code"])) != 0 || len(rows) == 0 {
		return nil, fmt.Errorf("腾讯板块榜无数据（board_type=%s offset=%d msg=%s）",
			boardType, offset, market.ToString(doc["msg"]))
	}
	return rows, nil
}

func fetchTencentBoards(ctx context.Context, boardType string) ([]map[string]any, error) {
	all := make([]map[string]any, 0)
	for _, kind := range tencentBoardTypes[boardType] {
		for page := 0; page < tencentMaxPages; page++ {
			rows, err := fetchTencentPage(ctx, kind, page*tencentPageSize, tencentPageSize)
			if err != nil {
				return nil, err
			}
			all = append(all, rows...)
			if len(rows) < tencentPageSize {
				break
			}
		}
	}
	return all, nil
}

func splitUpdown(value any) (*float64, *float64) {
	parts := strings.SplitN(market.ToString(value), "/", 2)
	if len(parts) != 2 {
		return nil, nil
	}
	return market.ToFloat(parts[0]), market.ToFloat(parts[1])
}

func normalizeTencentRows(rawRows []map[string]any) []BoardRow {
	rows := make([]BoardRow, 0, len(rawRows))
	for _, raw := range rawRows {
		code := market.ToString(raw["code"])
		if code == "" {
			continue
		}
		up, down := splitUpdown(raw["zgb"])
		leader := mapStringAny(raw["lzg"])
		leaderCode := market.StringPtrOrNil(market.ToString(leader["code"]))
		leaderName := market.ToString(leader["name"])
		if leaderName == "" {
			leaderName = "-"
		}
		name := market.ToString(raw["name"])
		if name == "" {
			name = "-"
		}
		rows = append(rows, BoardRow{
			Code:            code,
			Name:            name,
			Index:           market.ToFloat(raw["zxj"]),
			ChangePct:       market.ToFloat(raw["zdf"]),
			Change5Pct:      market.ToFloat(raw["zdf_d5"]),
			Change10Pct:     nil,
			LeaderName:      leaderName,
			LeaderCode:      leaderCode,
			LeaderChangePct: market.ToFloat(leader["zdf"]),
			UpCount:         up,
			DownCount:       down,
			AmountYi:        wanToYi(raw["turnover"]),
			TurnoverPct:     market.ToFloat(raw["hsl"]),
			MainInflowYi:    wanToYi(raw["zljlr"]),
			MainInflow5Yi:   wanToYi(raw["zljlr_d5"]),
			MainInflow20Yi:  wanToYi(raw["zljlr_d20"]),
		})
	}
	return rows
}

func fillTencentMultiday(ctx context.Context, rows []BoardRow, workers int) {
	if workers <= 0 {
		workers = 8
	}
	pending := make([]int, 0)
	for i := range rows {
		if rows[i].Change10Pct == nil {
			pending = append(pending, i)
		}
	}
	if len(pending) == 0 {
		return
	}
	type job struct {
		index int
		code  string
	}
	jobs := make(chan job)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range jobs {
				bars, err := market.FetchTencentKline(ctx, item.code, tencentKlineDays)
				if err != nil || len(bars) == 0 {
					continue
				}
				closes := make([]float64, 0, len(bars))
				for _, bar := range bars {
					if bar.Close != nil {
						closes = append(closes, *bar.Close)
					}
				}
				var pct *float64
				if len(closes) >= 11 && closes[len(closes)-11] != 0 {
					pct = market.Round((closes[len(closes)-1]/closes[len(closes)-11]-1)*100, 2)
				}
				rows[item.index].Change10Pct = pct
				date := bars[len(bars)-1].Date
				rows[item.index].QuoteDate = &date
			}
		}()
	}
	for _, index := range pending {
		jobs <- job{index: index, code: rows[index].Code}
	}
	close(jobs)
	wg.Wait()
}

func searchTerms(search []string) []string {
	out := make([]string, 0, len(search))
	for _, term := range search {
		term = strings.ToLower(strings.TrimSpace(term))
		if term != "" {
			out = append(out, term)
		}
	}
	return out
}

func filterBoardRows(rows []BoardRow, search []string) []BoardRow {
	terms := searchTerms(search)
	if len(terms) == 0 {
		return rows
	}
	out := make([]BoardRow, 0, len(rows))
	for _, row := range rows {
		name := strings.ToLower(row.Name)
		for _, term := range terms {
			if strings.Contains(name, term) {
				out = append(out, row)
				break
			}
		}
	}
	return out
}

func sortBoardRows(rows []BoardRow, sortKey string) {
	value := func(row BoardRow) *float64 {
		switch sortKey {
		case "flow":
			return row.MainInflowYi
		case "amount":
			return row.AmountYi
		case "gain5":
			return row.Change5Pct
		case "gain10":
			return row.Change10Pct
		default:
			return row.ChangePct
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := value(rows[i]), value(rows[j])
		if a == nil && b != nil {
			return false
		}
		if a != nil && b == nil {
			return true
		}
		if a == nil && b == nil {
			return false
		}
		return *a > *b
	})
}

func PrepareBoardRows(ctx context.Context, opts BoardsOptions) (string, []BoardRow, boardMeta, error) {
	if opts.Source == "" {
		opts.Source = "auto"
	}
	errorsList := make([]string, 0)
	for _, source := range boardSourceOrder[opts.Source] {
		var fetched []BoardRow
		var err error
		if source == "eastmoney" {
			fetched, err = fetchEastmoneyRows(ctx, opts)
		} else {
			raw, fetchErr := fetchTencentBoards(ctx, opts.Type)
			if fetchErr != nil {
				err = fetchErr
			} else {
				fetched = normalizeTencentRows(raw)
			}
		}
		if err != nil {
			errorsList = append(errorsList, boardSourceNames[source]+"："+err.Error())
			continue
		}
		rows := filterBoardRows(fetched, opts.Search)
		if len(rows) == 0 {
			errorsList = append(errorsList, boardSourceNames[source]+"：没有名称包含关键词的板块（本数据源共 "+
				fmt.Sprint(len(fetched))+" 个板块）")
			continue
		}
		meta := boardMeta{}
		if source == "tencent" && opts.Sort == "gain10" {
			prelim := make([]BoardRow, 0)
			for _, row := range rows {
				if row.Change5Pct != nil {
					prelim = append(prelim, row)
				}
			}
			sortBoardRows(prelim, "gain5")
			if len(prelim) > gain10PresortCap {
				prelim = prelim[:gain10PresortCap]
			}
			meta.Gain10Partial = len(prelim) < len(rows)
			fillTencentMultiday(ctx, prelim, 8)
			rows = prelim
		}
		sortBoardRows(rows, opts.Sort)
		if opts.Top > 0 && len(rows) > opts.Top {
			rows = rows[:opts.Top]
		}
		if source == "tencent" {
			fillTencentMultiday(ctx, rows, 8)
		}
		if source == "eastmoney" {
			for _, row := range rows {
				if row.Change10Duplicate {
					meta.Same510 = true
					break
				}
			}
		}
		for i := range rows {
			capability := BoardSourceCapability(source, &rows[i].Code)
			rows[i].SourceBoardCode = capability.SourceBoardCode
			rows[i].DownstreamSupported = capability.DownstreamSupported
			rows[i].DownstreamReason = capability.DownstreamReason
		}
		return source, rows, meta, nil
	}
	return "", nil, boardMeta{}, fmt.Errorf("板块榜取数失败（%s）", strings.Join(errorsList, "；"))
}

type SourceCapability struct {
	SourceBoardCode     *string
	DownstreamSupported bool
	DownstreamReason    *string
}

func BoardSourceCapability(source string, code *string) SourceCapability {
	supported := source == "eastmoney" && code != nil && strings.HasPrefix(*code, "BK")
	var reason *string
	if !supported {
		text := "当前板块代码不支持同源成分股下钻；扩散统计需要东财 BK 代码"
		reason = &text
	}
	return SourceCapability{
		SourceBoardCode:     code,
		DownstreamSupported: supported,
		DownstreamReason:    reason,
	}
}

func SummarizeSourceCapabilities(source string, rows []BoardRow) SourceCapability {
	if len(rows) == 0 {
		return SourceCapability{
			SourceBoardCode:     nil,
			DownstreamSupported: false,
			DownstreamReason:    nil,
		}
	}
	supported := true
	for _, row := range rows {
		if !row.DownstreamSupported {
			supported = false
			break
		}
	}
	var code *string
	if len(rows) == 1 {
		code = rows[0].SourceBoardCode
	}
	var reason *string
	if !supported {
		text := "返回板块中存在不支持同源下钻的代码；需逐行检查"
		reason = &text
	}
	return SourceCapability{SourceBoardCode: code, DownstreamSupported: supported, DownstreamReason: reason}
}

func SummarizeFieldQuality(rows []BoardRow, fields []string) map[string]BoardFieldQuality {
	total := len(rows)
	quality := make(map[string]BoardFieldQuality, len(fields))
	for _, field := range fields {
		available := 0
		for _, row := range rows {
			switch field {
			case "change_pct":
				if row.ChangePct != nil {
					available++
				}
			case "change5_pct":
				if row.Change5Pct != nil {
					available++
				}
			case "main_inflow_yi":
				if row.MainInflowYi != nil {
					available++
				}
			}
		}
		status := "unavailable"
		if total > 0 && available == total {
			status = "exact"
		} else if available > 0 {
			status = "partial"
		}
		quality[field] = BoardFieldQuality{
			Available: available,
			Missing:   total - available,
			Status:    status,
		}
	}
	return quality
}

func quoteLabel(source string, rows []BoardRow) *string {
	if source == "eastmoney" {
		for _, row := range rows {
			if row.TS != nil {
				text := time.Unix(int64(*row.TS), 0).In(chinaTZ).Format("2006-01-02 15:04:05")
				return &text
			}
		}
		return nil
	}
	dates := make([]string, 0)
	for _, row := range rows {
		if row.QuoteDate != nil && *row.QuoteDate != "" {
			dates = append(dates, *row.QuoteDate)
		}
	}
	if len(dates) == 0 {
		return nil
	}
	sort.Strings(dates)
	last := dates[len(dates)-1]
	return &last
}

var chinaTZ = time.FixedZone("CST", 8*3600)

func sourceNote(source string) string {
	if source == "eastmoney" {
		return "数据源：东方财富板块行情公开接口（push2 clist）；今日/近5日/近10日涨跌幅为东方财富板块行情口径。"
	}
	return "数据源：腾讯板块行情（东财板块接口不可用时的备用源，板块榜 + 板块指数日K）；主力净流入与成交额为腾讯口径（万元换算亿）、近5日涨幅取自腾讯、近10日涨幅按板块指数收盘价回算；板块代码为腾讯板块代码（非东财 BK 代码），下钻成分股需要东财接口可用；与东财口径数值不可混用于同一张对比表。"
}

func FetchBoards(ctx context.Context, opts BoardsOptions) (*BoardsPayload, error) {
	if opts.Type == "" {
		opts.Type = "industry"
	}
	if opts.Sort == "" {
		opts.Sort = "change"
	}
	if opts.Top <= 0 {
		opts.Top = 20
	}
	source, rows, meta, err := PrepareBoardRows(ctx, opts)
	if err != nil {
		return nil, err
	}
	quoteTime := quoteLabel(source, rows)
	capability := SummarizeSourceCapabilities(source, rows)
	limitations := make([]string, 0)
	if meta.Same510 {
		limitations = append(limitations, "东财接口 f160 与 f109 同值，近10日涨幅不可用（10 日维度请用 --source tencent）")
	}
	if meta.Gain10Partial {
		limitations = append(limitations, fmt.Sprintf("腾讯源 10 日涨幅只在前 %d 个候选板块内回算，未覆盖全量", gain10PresortCap))
	}
	if quoteTime == nil {
		limitations = append(limitations, "行情接口未返回数据时间时 quote_time 为 null")
	}
	return &BoardsPayload{
		BoardType:           opts.Type,
		BoardTypeName:       boardTypeNames[opts.Type],
		Sort:                opts.Sort,
		SortName:            boardSortNames[opts.Sort],
		Top:                 opts.Top,
		Search:              searchTerms(opts.Search),
		Source:              source,
		SourceName:          boardSourceNames[source],
		QuoteTime:           quoteTime,
		Rows:                rows,
		SourceBoardCode:     capability.SourceBoardCode,
		DownstreamSupported: capability.DownstreamSupported,
		DownstreamReason:    capability.DownstreamReason,
		FieldQuality:        SummarizeFieldQuality(rows, []string{"change_pct", "change5_pct", "main_inflow_yi"}),
		Limitations:         limitations,
		Note:                sourceNote(source),
	}, nil
}

func mapStringAny(value any) map[string]any {
	if result, ok := value.(map[string]any); ok {
		return result
	}
	return map[string]any{}
}

func mapSlice(value any) []map[string]any {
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

func allDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
