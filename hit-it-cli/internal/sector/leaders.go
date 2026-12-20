package sector

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/httpc"
	"github.com/ddd-online/hit-it/hit-it-cli/internal/market"
)

const (
	leadersBoardFields = "f2,f3,f6,f8,f12,f13,f14,f62,f104,f105,f109,f128,f136,f140,f141,f160"
	leadersStockFields = "f2,f3,f6,f7,f8,f9,f10,f12,f13,f14,f15,f17,f18,f20,f21,f62,f100,f109,f124,f160"
	fallbackEnrichCap  = 60
	fallbackEnrichMax  = 400
	fallbackWorkers    = 8
)

type LeaderBoard struct {
	Code              string   `json:"code"`
	Name              string   `json:"name"`
	Index             *float64 `json:"index"`
	ChangePct         *float64 `json:"change_pct"`
	Change5Pct        *float64 `json:"change5_pct"`
	Change10Pct       *float64 `json:"change10_pct"`
	Change10Duplicate bool     `json:"change10_duplicate,omitempty"`
	LeaderName        string   `json:"leader_name"`
	LeaderChangePct   *float64 `json:"leader_change_pct"`
	UpCount           *float64 `json:"up_count"`
	DownCount         *float64 `json:"down_count"`
	AmountYi          *float64 `json:"amount_yi"`
	TurnoverPct       *float64 `json:"turnover_pct"`
	MainInflowYi      *float64 `json:"main_inflow_yi"`
}

type LeaderRow struct {
	Code           string   `json:"code"`
	Digits         string   `json:"digits"`
	Name           string   `json:"name"`
	Price          *float64 `json:"price"`
	ChangePct      *float64 `json:"change_pct"`
	OpenGapPct     *float64 `json:"open_gap_pct"`
	Change5Pct     *float64 `json:"change5_pct"`
	Change10Pct    *float64 `json:"change10_pct"`
	VolumeRatio    *float64 `json:"volume_ratio"`
	TurnoverPct    *float64 `json:"turnover_pct"`
	AmountWan      string   `json:"amount_wan"`
	AmountYuan     *float64 `json:"amount_yuan"`
	AmplitudePct   *float64 `json:"amplitude_pct"`
	PE             *float64 `json:"pe"`
	TotalCapYi     *float64 `json:"total_cap_yi"`
	FloatCapYi     *float64 `json:"float_cap_yi"`
	MainInflowWan  string   `json:"main_inflow_wan"`
	MainInflowYuan *float64 `json:"main_inflow_yuan"`
	MainYuan       *float64 `json:"main_yuan"`
	Industry       string   `json:"industry"`
	TS             *float64 `json:"ts"`
	QuoteDate      *string  `json:"quote_date"`
	LimitUp        bool     `json:"limit_up"`
	LimitDown      bool     `json:"limit_down"`
	LimitUpTouched bool     `json:"limit_up_touched"`
	Suspended      bool     `json:"suspended,omitempty"`
}

type Diffusion struct {
	Total                int      `json:"total"`
	Up                   int      `json:"up"`
	Down                 int      `json:"down"`
	Flat                 int      `json:"flat"`
	ExcludedLimitUp      int      `json:"excluded_limit_up"`
	ExcludedLimitTouched int      `json:"excluded_limit_touched"`
	ExcludedLimitDown    int      `json:"excluded_limit_down"`
	ExcludedSuspended    int      `json:"excluded_suspended"`
	ExcludedUnquoted     int      `json:"excluded_unquoted"`
	Eligible             int      `json:"eligible"`
	RatePct              *float64 `json:"rate_pct"`
	SampleComplete       bool     `json:"sample_complete"`
}

type LeadersOptions struct {
	Board   string
	Top     int
	Sort    string
	Source  string
	Compact bool
}

type LeadersPayload struct {
	Board               LeaderBoard `json:"board"`
	Sort                string      `json:"sort"`
	SortName            string      `json:"sort_name"`
	Top                 int         `json:"top"`
	Source              string      `json:"source"`
	SourceName          string      `json:"source_name"`
	QuoteTime           *string     `json:"quote_time"`
	SourceBoardCode     *string     `json:"source_board_code"`
	DownstreamSupported bool        `json:"downstream_supported"`
	Diffusion           Diffusion   `json:"diffusion"`
	Rows                []LeaderRow `json:"rows"`
	Note                string      `json:"note"`
	Limitation          *string     `json:"limitation"`
}

var (
	leaderHosts = []string{
		"https://push2.eastmoney.com",
		"https://push2delay.eastmoney.com",
		"https://push2test.eastmoney.com",
	}
	leaderSortFields = map[string]string{
		"change": "f3",
		"flow":   "f62",
		"amount": "f6",
		"gain5":  "f109",
		"gain10": "f160",
	}
	leaderSortNames = map[string]string{
		"change": "当日涨跌幅",
		"flow":   "主力净流入",
		"amount": "成交额",
		"gain5":  "近5日涨跌幅",
		"gain10": "近10日涨跌幅",
	}
	rowKeys = []string{
		"code", "digits", "name", "price", "change_pct", "open_gap_pct",
		"change5_pct", "change10_pct", "volume_ratio", "turnover_pct",
		"amount_wan", "amount_yuan", "amplitude_pct", "pe", "total_cap_yi",
		"float_cap_yi", "main_inflow_wan", "main_yuan", "industry", "ts",
		"quote_date", "limit_up", "limit_down", "limit_up_touched",
	}
)

func limitThreshold(digits, name string) float64 {
	upper := strings.ToUpper(name)
	if strings.Contains(upper, "ST") {
		return 5.0
	}
	if strings.HasPrefix(digits, "30") || strings.HasPrefix(digits, "68") {
		return 20.0
	}
	if strings.HasPrefix(digits, "92") || (len(digits) > 0 && (digits[0] == '4' || digits[0] == '8')) {
		return 30.0
	}
	return 10.0
}

func isLimitUp(price, high, changePct *float64, digits, name string) bool {
	if price == nil || high == nil || *high <= 0 || changePct == nil {
		return false
	}
	threshold := limitThreshold(digits, name)
	return *price >= *high-1e-9 && *changePct >= threshold-0.4
}

func isLimitDown(changePct *float64, digits, name string) bool {
	return changePct != nil && *changePct <= -limitThreshold(digits, name)+0.4
}

func isLimitUpTouched(high, prevClose *float64, digits, name string) bool {
	if high == nil || prevClose == nil || *prevClose <= 0 {
		return false
	}
	target := *prevClose * (1 + limitThreshold(digits, name)/100.0)
	return *high >= target-0.01
}

func calcOpenGapPct(open, prevClose *float64) *float64 {
	if open == nil || prevClose == nil || *prevClose <= 0 {
		return nil
	}
	return market.Round((*open / *prevClose - 1)*100, 2)
}

func fetchLeaderJSON(ctx context.Context, urlTpl string, args ...any) (map[string]any, error) {
	var lastErr error
	for _, host := range leaderHosts {
		argsWithHost := append([]any{host}, args...)
		link := fmt.Sprintf(urlTpl, argsWithHost...)
		var data map[string]any
		if err := httpc.Default.GetJSON(ctx, link, eastmoneyBoardsRef, 20*time.Second, &data); err != nil {
			lastErr = err
			continue
		}
		if int(market.ToFloat64(data["rc"])) != 0 {
			lastErr = fmt.Errorf("接口无数据 rc=%v", data["rc"])
			continue
		}
		return data, nil
	}
	return nil, fmt.Errorf("东方财富接口拉取失败：%v", lastErr)
}

func fetchLeaderBoardQuote(ctx context.Context, bk string) (LeaderBoard, error) {
	urlTpl := "%s/api/qt/ulist.np/get?fltt=2&invt=2&secids=90.%s&fields=" + leadersBoardFields
	data, err := fetchLeaderJSON(ctx, urlTpl, bk)
	if err != nil {
		return LeaderBoard{}, err
	}
	diff := mapSlice(mapStringAny(data["data"])["diff"])
	if len(diff) == 0 {
		return LeaderBoard{}, fmt.Errorf("未找到板块 %s：请确认 BK 代码来自 fetch_sector_boards 输出。", bk)
	}
	raw := diff[0]
	change5 := market.ToFloat(raw["f109"])
	change10 := market.ToFloat(raw["f160"])
	duplicate := change5 != nil && change10 != nil && *change5 == *change10
	if duplicate {
		change10 = nil
	}
	name := market.ToString(raw["f14"])
	if name == "" {
		name = bk
	}
	code := market.ToString(raw["f12"])
	if code == "" {
		code = bk
	}
	leaderName := market.ToString(raw["f128"])
	if leaderName == "" {
		leaderName = "-"
	}
	return LeaderBoard{
		Code:              code,
		Name:              name,
		Index:             market.ToFloat(raw["f2"]),
		ChangePct:         market.ToFloat(raw["f3"]),
		Change5Pct:        change5,
		Change10Pct:       change10,
		Change10Duplicate: duplicate,
		LeaderName:        leaderName,
		LeaderChangePct:   market.ToFloat(raw["f136"]),
		UpCount:           market.ToFloat(raw["f104"]),
		DownCount:         market.ToFloat(raw["f105"]),
		AmountYi:          yiOrNil(raw["f6"]),
		TurnoverPct:       market.ToFloat(raw["f8"]),
		MainInflowYi:      yiOrNil(raw["f62"]),
	}, nil
}

func fetchLeaderStocks(ctx context.Context, bk, sortKey string) ([]map[string]any, bool) {
	pageSize := 100
	collected := make([]map[string]any, 0)
	complete := false
	var lastErr error
	for page := 1; page < 30; page++ {
		urlTpl := "%s/api/qt/clist/get?pn=%d&pz=%d&po=1&np=1&fltt=2&invt=2&fid=%s&fs=b:%s&fields=" + leadersStockFields
		data, err := fetchLeaderJSON(ctx, urlTpl, page, pageSize, leaderSortFields[sortKey], bk)
		if err != nil {
			lastErr = err
			break
		}
		rows := mapSlice(mapStringAny(data["data"])["diff"])
		if len(rows) == 0 {
			complete = true
			break
		}
		collected = append(collected, rows...)
		if len(rows) < pageSize {
			complete = true
			break
		}
	}
	if len(collected) == 0 && lastErr != nil {
		return nil, false
	}
	return collected, complete
}

func fmtWan(value *float64) string {
	if value == nil {
		return "-"
	}
	return fmt.Sprintf("%.0f", math.Round(*value/10000.0))
}

func normalizeLeaderRows(diff []map[string]any) []LeaderRow {
	rows := make([]LeaderRow, 0, len(diff))
	for _, raw := range diff {
		digits := market.ToString(raw["f12"])
		name := market.ToString(raw["f14"])
		if len(digits) != 6 || !allDigits(digits) {
			continue
		}
		price := market.ToFloat(raw["f2"])
		high := market.ToFloat(raw["f15"])
		openPrice := market.ToFloat(raw["f17"])
		prevClose := market.ToFloat(raw["f18"])
		changePct := market.ToFloat(raw["f3"])
		floatCapYi := market.ToFloat(raw["f21"])
		if floatCapYi != nil {
			value := *floatCapYi / 1e8
			floatCapYi = market.Round(value, 2)
		}
		amountYuan := market.ToFloat(raw["f6"])
		mainYuan := market.ToFloat(raw["f62"])
		secCode := market.ToSecCode(market.ToString(raw["f13"]), digits)
		row := LeaderRow{
			Code:           secCode,
			Digits:         digits,
			Name:           name,
			Price:          price,
			ChangePct:      changePct,
			OpenGapPct:     calcOpenGapPct(openPrice, prevClose),
			Change5Pct:     market.ToFloat(raw["f109"]),
			Change10Pct:    market.ToFloat(raw["f160"]),
			VolumeRatio:    market.ToFloat(raw["f10"]),
			TurnoverPct:    market.ToFloat(raw["f8"]),
			AmountWan:      fmtWan(amountYuan),
			AmountYuan:     amountYuan,
			AmplitudePct:   market.ToFloat(raw["f7"]),
			PE:             market.ToFloat(raw["f9"]),
			TotalCapYi:     yiOrNil(raw["f20"]),
			FloatCapYi:     floatCapYi,
			MainInflowWan:  fmtWan(mainYuan),
			MainInflowYuan: mainYuan,
			MainYuan:       mainYuan,
			Industry:       firstNonEmptyLeader(market.ToString(raw["f100"]), "-"),
			TS:             market.ToFloat(raw["f124"]),
			LimitUp:        isLimitUp(price, high, changePct, digits, name),
			LimitDown:      isLimitDown(changePct, digits, name),
			LimitUpTouched: isLimitUpTouched(high, prevClose, digits, name),
		}
		rows = append(rows, row)
	}
	return rows
}

func fetchF10MemberRows(ctx context.Context, bk string) (string, []LeaderRow, error) {
	members, err := market.FetchF10BoardMembers(ctx, bk)
	if err != nil {
		return "", nil, err
	}
	if len(members) == 0 {
		return "", nil, fmt.Errorf("东财 F10 口径下没有 %s 的成分股", bk)
	}
	boardName := firstNonEmptyLeader(market.ToString(members[0]["BOARD_NAME"]), bk)
	ordered := make([]string, 0, len(members))
	seen := make(map[string]bool)
	for _, member := range members {
		code := market.InferSecCode(market.ToString(member["SECURITY_CODE"]))
		if code != "" && !seen[code] {
			seen[code] = true
			ordered = append(ordered, code)
		}
	}
	quotes := market.FetchTencentQuotes(ctx, ordered, 50)
	rows := make([]LeaderRow, 0, len(ordered))
	for _, code := range ordered {
		quote := quotes[code]
		if quote == nil {
			continue
		}
		digits := code[2:]
		name := quote.Name
		if name == "" {
			name = "-"
		}
		prevClose := quote.PrevClose
		rows = append(rows, LeaderRow{
			Code:           code,
			Digits:         digits,
			Name:           name,
			Price:          quote.Price,
			ChangePct:      quote.ChangePct,
			OpenGapPct:     calcOpenGapPct(quote.Open, prevClose),
			VolumeRatio:    quote.VolumeRatio,
			TurnoverPct:    quote.TurnoverPct,
			AmountWan:      fmtWan(quote.AmountYuan),
			AmountYuan:     quote.AmountYuan,
			AmplitudePct:   quote.AmplitudePct,
			PE:             quote.PE,
			TotalCapYi:     quote.TotalCapYi,
			FloatCapYi:     quote.FloatCapYi,
			MainInflowWan:  "-",
			Industry:       "-",
			LimitUp:        isLimitUp(quote.Price, quote.High, quote.ChangePct, digits, quote.Name),
			LimitDown:      isLimitDown(quote.ChangePct, digits, quote.Name),
			LimitUpTouched: isLimitUpTouched(quote.High, prevClose, digits, quote.Name),
		})
	}
	if len(rows) == 0 {
		return "", nil, fmt.Errorf("腾讯行情未取到 %s 的成分股行情（可能全部停牌）。", bk)
	}
	return boardName, rows, nil
}

func enrichFallbackRows(ctx context.Context, rows []LeaderRow) {
	pending := make([]int, 0)
	for i := range rows {
		if rows[i].Change5Pct == nil && rows[i].Change10Pct == nil {
			pending = append(pending, i)
		}
	}
	if len(pending) > 0 {
		jobs := make(chan int)
		var wg sync.WaitGroup
		for w := 0; w < fallbackWorkers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for index := range jobs {
					c5, c10, date := market.FetchTencentMultidayPct(ctx, rows[index].Code, 15)
					rows[index].Change5Pct = c5
					rows[index].Change10Pct = c10
					if date != "" {
						rows[index].QuoteDate = &date
					}
				}
			}()
		}
		for _, index := range pending {
			jobs <- index
		}
		close(jobs)
		wg.Wait()
	}
	needFlow := make([]int, 0)
	for i := range rows {
		if rows[i].MainYuan == nil {
			needFlow = append(needFlow, i)
		}
	}
	if len(needFlow) > 0 {
		jobs := make(chan int)
		var wg sync.WaitGroup
		for w := 0; w < fallbackWorkers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for index := range jobs {
					_, mainYuan, _ := market.FetchSinaStockFlow(ctx, rows[index].Code)
					rows[index].MainYuan = mainYuan
					rows[index].MainInflowYuan = mainYuan
					rows[index].MainInflowWan = fmtWan(mainYuan)
				}
			}()
		}
		for _, index := range needFlow {
			jobs <- index
		}
		close(jobs)
		wg.Wait()
	}
	missing := make([]string, 0)
	for _, row := range rows {
		if row.Industry == "-" {
			missing = append(missing, row.Digits)
		}
	}
	if len(missing) > 0 {
		industries, err := market.FetchF10IndustryMap(ctx, missing)
		if err == nil {
			for i := range rows {
				if rows[i].Industry == "-" {
					if name := industries[rows[i].Digits]; name != "" {
						rows[i].Industry = name
					}
				}
			}
		}
	}
}

func avg(values []*float64) *float64 {
	sum := 0.0
	count := 0
	for _, value := range values {
		if value != nil {
			sum += *value
			count++
		}
	}
	if count == 0 {
		return nil
	}
	return market.Round(sum/float64(count), 2)
}

func fallbackBoardRow(bk, boardName string, rows []LeaderRow, enriched []LeaderRow) LeaderBoard {
	leader := LeaderRow{Name: "-"}
	best := math.Inf(-1)
	for _, row := range rows {
		if row.ChangePct != nil && *row.ChangePct > best {
			best = *row.ChangePct
			leader = row
		}
	}
	targetRows := enriched
	if len(targetRows) == 0 {
		targetRows = rows
	}
	c5 := make([]*float64, 0)
	c10 := make([]*float64, 0)
	for _, row := range targetRows {
		c5 = append(c5, row.Change5Pct)
		c10 = append(c10, row.Change10Pct)
	}
	allChanges := make([]*float64, 0, len(rows))
	allTurnover := make([]*float64, 0, len(rows))
	up, down := 0.0, 0.0
	amountTotal := 0.0
	mainTotal := 0.0
	mainComplete := len(rows) > 0
	for _, row := range rows {
		allChanges = append(allChanges, row.ChangePct)
		allTurnover = append(allTurnover, row.TurnoverPct)
		if row.ChangePct != nil && *row.ChangePct > 0 {
			up++
		}
		if row.ChangePct != nil && *row.ChangePct < 0 {
			down++
		}
		if row.AmountYuan != nil {
			amountTotal += *row.AmountYuan
		}
		if row.MainYuan == nil {
			mainComplete = false
		} else {
			mainTotal += *row.MainYuan
		}
	}
	var mainInflow *float64
	if mainComplete {
		mainInflow = market.Round(mainTotal/1e8, 2)
	}
	return LeaderBoard{
		Code:            bk,
		Name:            boardName,
		ChangePct:       avg(allChanges),
		Change5Pct:      avg(c5),
		Change10Pct:     avg(c10),
		LeaderName:      firstNonEmptyLeader(leader.Name, "-"),
		LeaderChangePct: leader.ChangePct,
		UpCount:         market.Ptr(up),
		DownCount:       market.Ptr(down),
		AmountYi:        market.Round(amountTotal/1e8, 2),
		TurnoverPct:     avg(allTurnover),
		MainInflowYi:    mainInflow,
	}
}

func sortLeaderRows(rows []LeaderRow, sortKey string) {
	value := func(row LeaderRow) *float64 {
		switch sortKey {
		case "flow":
			return row.MainYuan
		case "amount":
			return row.AmountYuan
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

func ComputeDiffusion(rows []LeaderRow, sampleComplete bool) Diffusion {
	d := Diffusion{Total: len(rows), SampleComplete: sampleComplete}
	for _, row := range rows {
		if row.Suspended {
			d.ExcludedSuspended++
			continue
		}
		if row.ChangePct == nil {
			d.ExcludedUnquoted++
			continue
		}
		if row.LimitUp {
			d.ExcludedLimitUp++
			continue
		}
		if row.LimitUpTouched {
			d.ExcludedLimitTouched++
			continue
		}
		if row.LimitDown {
			d.ExcludedLimitDown++
			continue
		}
		if *row.ChangePct > 0 {
			d.Up++
		} else if *row.ChangePct < 0 {
			d.Down++
		} else {
			d.Flat++
		}
	}
	d.Eligible = d.Up + d.Down + d.Flat
	if d.Eligible > 0 {
		d.RatePct = market.Round(float64(d.Up)*100.0/float64(d.Eligible), 2)
	}
	return d
}

func buildFallbackLeaders(ctx context.Context, bk string, opts LeadersOptions) (LeadersPayload, error) {
	boardName, rows, err := fetchF10MemberRows(ctx, bk)
	if err != nil {
		return LeadersPayload{}, err
	}
	fullRows := append([]LeaderRow(nil), rows...)
	sortNeedsAll := opts.Sort == "flow" || opts.Sort == "gain5" || opts.Sort == "gain10"
	if sortNeedsAll {
		limit := min(len(rows), fallbackEnrichMax)
		subset := append([]LeaderRow(nil), rows[:limit]...)
		enrichFallbackRows(ctx, subset)
		rows = append(subset, rows[limit:]...)
	}
	sortLeaderRows(rows, opts.Sort)
	shown := rows
	if opts.Top > 0 && len(shown) > opts.Top {
		shown = shown[:opts.Top]
	}
	if !sortNeedsAll {
		limit := min(len(shown), fallbackEnrichCap)
		subset := append([]LeaderRow(nil), shown[:limit]...)
		enrichFallbackRows(ctx, subset)
		shown = append(subset, shown[limit:]...)
	}
	board := fallbackBoardRow(bk, boardName, rows, shown)
	limitation := "口径：成分股名单＝东财 F10「所属板块」（BK 代码匹配，可能少于行情中心成分股全量）；板块行的今日涨跌幅/换手为成分股等权、成交额为成分股合计、涨跌家数为成分股统计，不是东财板块指数口径。"
	if board.MainInflowYi == nil {
		limitation += "板块行主力净流入未获取（备用源按成分股合计需全量资金流）。"
	}
	if board.Change5Pct != nil && len(shown) < len(rows) {
		limitation += fmt.Sprintf("板块行近5日/近10日为已补数成分股（%d / %d 只）的等权值。", len(shown), len(rows))
	}
	if sortNeedsAll && len(rows) > fallbackEnrichMax {
		limitation += fmt.Sprintf("排序按前 %d 只补数结果，其余未参与排序。", fallbackEnrichMax)
	}
	var quoteDate *string
	for _, row := range shown {
		if row.QuoteDate != nil && (quoteDate == nil || *row.QuoteDate > *quoteDate) {
			date := *row.QuoteDate
			quoteDate = &date
		}
	}
	diffusion := ComputeDiffusion(fullRows, false)
	code := bk
	return LeadersPayload{
		Board:               board,
		Sort:                opts.Sort,
		SortName:            leaderSortNames[opts.Sort],
		Top:                 opts.Top,
		Source:              "f10",
		SourceName:          "东财 F10 所属板块 + 腾讯行情/日K + 新浪资金流（备用源）",
		QuoteTime:           quoteDate,
		SourceBoardCode:     &code,
		DownstreamSupported: false,
		Diffusion:           diffusion,
		Rows:                shown,
		Note:                "数据来源：f10；近5日/近10日涨跌幅为腾讯日K回算口径（前复权收盘价，含当日累计），与东财口径不可混比。",
		Limitation:          &limitation,
	}, nil
}

func FetchLeaders(ctx context.Context, opts LeadersOptions) (*LeadersPayload, error) {
	opts.Board = strings.ToUpper(strings.TrimSpace(opts.Board))
	if opts.Sort == "" {
		opts.Sort = "change"
	}
	if opts.Top <= 0 {
		opts.Top = 30
	}
	if opts.Source == "" {
		opts.Source = "auto"
	}
	if opts.Source == "f10" {
		payload, err := buildFallbackLeaders(ctx, opts.Board, opts)
		if err != nil {
			return nil, err
		}
		return &payload, nil
	}
	board, err := fetchLeaderBoardQuote(ctx, opts.Board)
	var fullRows []LeaderRow
	var complete bool
	if err == nil {
		raw, ok := fetchLeaderStocks(ctx, opts.Board, opts.Sort)
		complete = ok
		fullRows = normalizeLeaderRows(raw)
		if len(fullRows) == 0 {
			err = fmt.Errorf("东财行情中心没有返回有效成分股")
		} else {
			diffusion := ComputeDiffusion(fullRows, complete)
			shown := fullRows
			if len(shown) > opts.Top {
				shown = shown[:opts.Top]
			}
			var quoteTime *string
			for _, row := range shown {
				if row.TS != nil {
					text := time.Unix(int64(*row.TS), 0).In(chinaTZ).Format("2006-01-02 15:04:05")
					quoteTime = &text
					break
				}
			}
			code := board.Code
			var limitation *string
			if !complete {
				text := "成分股分页不完整，扩散统计仅覆盖已拉取样本"
				limitation = &text
			}
			return &LeadersPayload{
				Board:               board,
				Sort:                opts.Sort,
				SortName:            leaderSortNames[opts.Sort],
				Top:                 opts.Top,
				Source:              "eastmoney",
				SourceName:          "东方财富板块/行情公开接口（push2 clist）",
				QuoteTime:           quoteTime,
				SourceBoardCode:     &code,
				DownstreamSupported: true,
				Diffusion:           diffusion,
				Rows:                shown,
				Note:                "数据来源：eastmoney；近5日/近10日涨跌幅为东财口径（含当日累计）。",
				Limitation:          limitation,
			}, nil
		}
	}
	if opts.Source == "eastmoney" {
		return nil, err
	}
	fallback, fallbackErr := buildFallbackLeaders(ctx, opts.Board, opts)
	if fallbackErr != nil {
		return nil, fmt.Errorf("板块成分股榜取数失败（eastmoney：%v；f10：%v）", err, fallbackErr)
	}
	return &fallback, nil
}

func firstNonEmptyLeader(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func (p LeadersPayload) CompactRows() []LeaderRow {
	return market.LastN(p.Rows, 10)
}

func (p LeadersPayload) TopLeaders() []map[string]any {
	rows := p.Rows
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i].ChangePct, rows[j].ChangePct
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
	leaders := rows
	if len(leaders) > 10 {
		leaders = leaders[:10]
	}
	out := make([]map[string]any, 0, len(leaders))
	for _, row := range leaders {
		out = append(out, map[string]any{
			"code":            row.Code,
			"name":            row.Name,
			"price":           row.Price,
			"change_pct":      row.ChangePct,
			"open_gap_pct":    row.OpenGapPct,
			"change5_pct":     row.Change5Pct,
			"change10_pct":    row.Change10Pct,
			"turnover_pct":    row.TurnoverPct,
			"main_inflow_yi":  row.MainYuan,
			"industry":        row.Industry,
			"limit_up_approx": row.LimitUp,
		})
	}
	return out
}
