package cli

import (
	"fmt"
	"strings"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/market"
	"github.com/spf13/cobra"
)

func normalizeCutoff(dateText string) (string, error) {
	if dateText == "" {
		return "", nil
	}
	if len(dateText) != 8 || strings.Trim(dateText, "0123456789") != "" {
		return "", fmt.Errorf("--date 格式应为 YYYYMMDD")
	}
	return dateText[:4] + "-" + dateText[4:6] + "-" + dateText[6:], nil
}

func newFetchStockMetricsCommand() *cobra.Command {
	var rawCodes []string
	var dateText string
	var days int
	var workers int
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "fetch-stock-metrics",
		Short: "批量获取个股日K、均线、量比与筹码指标",
		RunE: func(cmd *cobra.Command, args []string) error {
			if days < 20 {
				return fmt.Errorf("--days 至少为 20")
			}
			cutoff, err := normalizeCutoff(dateText)
			if err != nil {
				return err
			}
			codes, err := market.ParseStockCodes(rawCodes)
			if err != nil {
				return err
			}
			if len(codes) == 0 {
				return fmt.Errorf("--codes 不能为空")
			}
			payload := market.FetchStockMetrics(cmd.Context(), codes, cutoff, days, workers)
			if asJSON {
				return printJSON(payload)
			}
			renderStockMetricsText(payload)
			return nil
		},
	}
	cmd.Flags().StringArrayVar(&rawCodes, "codes", nil, "代码，支持逗号或重复传入")
	_ = cmd.MarkFlagRequired("codes")
	cmd.Flags().StringVar(&dateText, "date", "", "截止日期 YYYYMMDD；缺省取最新交易日")
	cmd.Flags().IntVar(&days, "days", 120, "计算筹码的日K根数，默认120")
	cmd.Flags().IntVar(&workers, "workers", 8, "并发数，默认8")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	return cmd
}

func newFetchStockStructureCommand() *cobra.Command {
	var dateText string
	var days int
	var conceptsOnly bool
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "fetch-stock-structure <code...>",
		Short: "获取股东户数、筹码推演与题材归属",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			codes, err := market.ParseStockCodes(args)
			if err != nil {
				return err
			}
			cutoff, err := normalizeCutoff(dateText)
			if err != nil {
				return err
			}
			if conceptsOnly {
				concepts, err := market.FetchConcepts(cmd.Context(), codes)
				if err != nil {
					return err
				}
				payload := map[string]any{
					"codes":  concepts,
					"source": "东方财富 F10 所属板块",
					"note":   "题材归属为当前 F10 口径；历史数据可能含事后归属偏差。",
				}
				if asJSON {
					return printJSON(payload)
				}
				renderConceptsText(codes, concepts)
				return nil
			}
			if len(codes) != 1 {
				return fmt.Errorf("完整报告一次只接受一个代码；多个代码请加 --concepts-only")
			}
			if days < 20 {
				return fmt.Errorf("--days 至少为 20，否则筹码样本无效")
			}
			payload, err := market.BuildStructurePayload(cmd.Context(), codes[0], days, cutoff)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(payload)
			}
			renderStructureText(payload)
			return nil
		},
	}
	cmd.Flags().StringVar(&dateText, "date", "", "历史数据截止日期 YYYYMMDD")
	cmd.Flags().IntVar(&days, "days", 120, "筹码推演日K根数，默认120")
	cmd.Flags().BoolVar(&conceptsOnly, "concepts-only", false, "只输出题材归属")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	return cmd
}

func newFetchNewsCommand() *cobra.Command {
	var newsNum int
	var annNum int
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "fetch-news <code>",
		Short: "获取公司新闻与公告",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			code := strings.ToLower(strings.TrimSpace(args[0]))
			if !market.ValidateSecCode(code) {
				return fmt.Errorf("错误：代码格式应为 sh/sz/bj + 6位数字，如 sh600410。")
			}
			payload, err := market.FetchNews(cmd.Context(), code, newsNum, annNum)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(payload)
			}
			renderNewsText(payload)
			return nil
		},
	}
	cmd.Flags().IntVar(&newsNum, "news", 5, "新闻条数，默认5")
	cmd.Flags().IntVar(&annNum, "ann", 5, "公告条数，默认5")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	return cmd
}

func newFetchCapitalFlowCommand() *cobra.Command {
	var source string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "fetch-capital-flow <code>",
		Short: "获取个股主力净流入",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			code := strings.ToLower(strings.TrimSpace(args[0]))
			if !market.ValidateSecCode(code) {
				return fmt.Errorf("错误：代码格式应为 sh/sz/bj + 6位数字，如 sh600410。")
			}
			payload, err := market.FetchCapitalFlow(cmd.Context(), code, source)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(payload)
			}
			renderCapitalFlowText(payload)
			return nil
		},
	}
	cmd.Flags().StringVar(&source, "source", "auto", "数据源：auto|eastmoney|sina")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	return cmd
}

func newFetchQuoteCommand() *cobra.Command {
	var days int
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "fetch-quote <code>",
		Short: "获取腾讯实时行情与日K均线",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			code := strings.ToLower(strings.TrimSpace(args[0]))
			if !market.ValidateSecCode(code) {
				return fmt.Errorf("错误：代码格式应为 sh/sz/bj + 6位数字，如 sh600410。")
			}
			payload, err := market.BuildQuotePayload(cmd.Context(), code, days)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(payload)
			}
			renderQuoteText(code, payload)
			return nil
		},
	}
	cmd.Flags().IntVar(&days, "days", 60, "日K根数，默认60")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	return cmd
}
