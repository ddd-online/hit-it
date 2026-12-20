package cli

import (
	"sort"
	"strings"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/sector"
	"github.com/spf13/cobra"
)

func newFetchSectorBoardsCommand() *cobra.Command {
	var opts sector.BoardsOptions
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "fetch-sector-boards",
		Short: "获取行业/概念板块行情榜",
		RunE: func(cmd *cobra.Command, args []string) error {
			payload, err := sector.FetchBoards(cmd.Context(), opts)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(payload)
			}
			renderSectorBoardsText(payload)
			return nil
		},
	}
	cmd.Flags().StringVar(&opts.Type, "type", "industry", "industry 行业 / concept 概念 / all 全部")
	cmd.Flags().StringVar(&opts.Sort, "sort", "change", "change|flow|amount|gain5|gain10")
	cmd.Flags().IntVar(&opts.Top, "top", 20, "榜单数量，默认20")
	cmd.Flags().StringArrayVar(&opts.Search, "search", nil, "按板块名称关键词定位，可重复传入")
	cmd.Flags().StringVar(&opts.Source, "source", "auto", "auto|eastmoney|tencent")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	return cmd
}

func newFetchSectorLeadersCommand() *cobra.Command {
	var opts sector.LeadersOptions
	var asJSON bool
	var compact bool
	cmd := &cobra.Command{
		Use:   "fetch-sector-leaders",
		Short: "获取板块完整成分股与扩散统计",
		RunE: func(cmd *cobra.Command, args []string) error {
			payload, err := sector.FetchLeaders(cmd.Context(), opts)
			if err != nil {
				return err
			}
			if compact {
				return printCompactJSON(buildCompactLeaders(payload))
			}
			if asJSON {
				return printJSON(payload)
			}
			renderSectorLeadersText(payload)
			return nil
		},
	}
	cmd.Flags().StringVar(&opts.Board, "board", "", "板块 BK 代码（如 BK0882）")
	_ = cmd.MarkFlagRequired("board")
	cmd.Flags().IntVar(&opts.Top, "top", 30, "榜单数量，默认30")
	cmd.Flags().StringVar(&opts.Sort, "sort", "change", "change|flow|amount|gain5|gain10")
	cmd.Flags().StringVar(&opts.Source, "source", "auto", "auto|eastmoney|f10")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出完整 JSON")
	cmd.Flags().BoolVar(&compact, "compact", false, "输出模型友好的扩散摘要")
	cmd.MarkFlagsMutuallyExclusive("json", "compact")
	return cmd
}

func buildCompactLeaders(payload *sector.LeadersPayload) map[string]any {
	rows := payload.Rows
	changes := make([]float64, 0)
	change5 := make([]float64, 0)
	change10 := make([]float64, 0)
	flows := make([]float64, 0)
	limitUp := 0
	gainGT0, flat, down := 0, 0, 0
	for _, row := range rows {
		if row.LimitUp {
			limitUp++
		}
		if row.ChangePct != nil {
			changes = append(changes, *row.ChangePct)
			if *row.ChangePct > 0 {
				gainGT0++
			} else if *row.ChangePct < 0 {
				down++
			} else {
				flat++
			}
		}
		if row.Change5Pct != nil {
			change5 = append(change5, *row.Change5Pct)
		}
		if row.Change10Pct != nil {
			change10 = append(change10, *row.Change10Pct)
		}
		if row.MainYuan != nil {
			flows = append(flows, *row.MainYuan)
		}
	}
	var avgChange, medianChange, avg5, avg10, returnedFlow *float64
	if len(changes) > 0 {
		avgChange = floatPtr(average(changes))
		medianChange = floatPtr(medianFloat(changes))
	}
	if len(change5) > 0 {
		avg5 = floatPtr(average(change5))
	}
	if len(change10) > 0 {
		avg10 = floatPtr(average(change10))
	}
	if len(flows) > 0 && len(flows) == len(rows) {
		returnedFlow = floatPtr(sumFloat(flows) / 1e8)
	}
	sorted := append([]sector.LeaderRow(nil), rows...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i].ChangePct, sorted[j].ChangePct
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
	if len(sorted) > 10 {
		sorted = sorted[:10]
	}
	leaders := make([]map[string]any, 0, len(sorted))
	for _, row := range sorted {
		var mainInflow *float64
		if row.MainYuan != nil {
			value := *row.MainYuan / 1e8
			mainInflow = &value
		}
		leaders = append(leaders, map[string]any{
			"code":            row.Code,
			"name":            row.Name,
			"price":           row.Price,
			"change_pct":      row.ChangePct,
			"open_gap_pct":    row.OpenGapPct,
			"change5_pct":     row.Change5Pct,
			"change10_pct":    row.Change10Pct,
			"turnover_pct":    row.TurnoverPct,
			"main_inflow_yi":  mainInflow,
			"industry":        row.Industry,
			"limit_up_approx": row.LimitUp,
		})
	}
	limitation := any(nil)
	if payload.Limitation != nil {
		limitation = *payload.Limitation
	}
	return map[string]any{
		"schema":               "limit-report.sector-diffusion.compact.v1",
		"board":                payload.Board,
		"sort":                 payload.Sort,
		"sort_name":            payload.SortName,
		"requested_top":        payload.Top,
		"source":               payload.Source,
		"source_name":          payload.SourceName,
		"source_board_code":    boardCode(payload.SourceBoardCode, payload.Board.Code),
		"downstream_supported": payload.DownstreamSupported,
		"quote_time":           payload.QuoteTime,
		"limitation":           limitation,
		"diffusion":            payload.Diffusion,
		"summary": map[string]any{
			"sample":                       len(rows),
			"quoted_change":                len(changes),
			"limit_up_count_approx":        limitUp,
			"gain_gt0_count":               gainGT0,
			"flat_count":                   flat,
			"down_count":                   down,
			"avg_change_pct":               avgChange,
			"median_change_pct":            medianChange,
			"avg_change5_pct":              avg5,
			"avg_change10_pct":             avg10,
			"main_inflow_yi_returned_rows": returnedFlow,
			"main_inflow_missing":          len(rows) - len(flows),
		},
		"leaders": leaders,
		"note":    "只含扩散摘要与涨幅前10；完整成分股使用 --json",
	}
}

func boardCode(code *string, fallback string) string {
	if code != nil && strings.TrimSpace(*code) != "" {
		return *code
	}
	return fallback
}

func floatPtr(value float64) *float64 { return &value }

func average(values []float64) float64 {
	return sumFloat(values) / float64(len(values))
}

func sumFloat(values []float64) float64 {
	sum := 0.0
	for _, value := range values {
		sum += value
	}
	return sum
}

func medianFloat(values []float64) float64 {
	copied := append([]float64(nil), values...)
	sort.Float64s(copied)
	n := len(copied)
	if n%2 == 1 {
		return copied[n/2]
	}
	return (copied[n/2-1] + copied[n/2]) / 2
}
