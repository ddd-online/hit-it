package cli

import (
	"fmt"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/comparison"
	"github.com/spf13/cobra"
)

func newCompareReportsCommand() *cobra.Command {
	var dates []string
	var themes []string
	var asJSON bool
	var noFetch bool
	cmd := &cobra.Command{
		Use:   "compare-reports",
		Short: "按日期读取数据 JSON 计算跨日对比与相邻日接力反馈",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(dates) < 2 {
				return fmt.Errorf("至少需要传入两个日期，例如 --date 2026-12-17 --date 2026-12-18")
			}
			result, err := comparison.Run(cmd.Context(), dates, comparison.Options{
				Themes:        themes,
				FetchFeedback: !noFetch,
			})
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(result)
			}
			fmt.Print(comparison.RenderMarkdown(result))
			return nil
		},
	}
	cmd.Flags().StringArrayVar(&dates, "date", nil, "数据日期 YYYY-MM-DD 或 YYYYMMDD，可重复传入；2 至 6 个日期（当前日+向前最多 5 个交易日）")
	cmd.Flags().StringArrayVar(&themes, "theme", nil, "只比较指定题材，可重复传入；默认全部题材")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	cmd.Flags().BoolVar(&noFetch, "no-fetch", false, "不拉取相邻日行情，仅计算报告内的多日序列")
	return cmd
}
