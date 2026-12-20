package cli

import (
	"fmt"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/limitup"
	"github.com/ddd-online/hit-it/hit-it-cli/internal/prepare"
	"github.com/spf13/cobra"
)

func newSaveLimitPoolCommand() *cobra.Command {
	var dateText string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "save-limit-pool",
		Short: "收盘后保存涨停池",
		RunE: func(cmd *cobra.Command, args []string) error {
			result, err := limitup.SaveLimitPool(cmd.Context(), dateText)
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(map[string]any{
					"created":   result.Created,
					"path":      result.Path,
					"data_date": result.DataDate,
					"count":     len(result.Payload.Stocks),
					"source":    result.Source,
				})
			}
			status := "已保存"
			if !result.Created {
				status = "已存在"
			}
			fmt.Printf("涨停池%s：%s\n", status, result.Path)
			fmt.Printf("数据日期：%s\n", result.DataDate)
			fmt.Printf("来源：%s\n", result.SourceName)
			maxBoard := "未获取"
			if value, ok := result.Payload.Summary["max_board"]; ok && value != nil {
				maxBoard = fmt.Sprint(value)
			}
			fmt.Printf("涨停家数：%d；最高板：%s\n", len(result.Payload.Stocks), maxBoard)
			return nil
		},
	}
	cmd.Flags().StringVar(&dateText, "date", "", "指定数据日期 YYYYMMDD")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	return cmd
}

func newPrepareCandidatesCommand() *cobra.Command {
	var dateText string
	var asJSON bool
	var compact bool
	var writeDataReport bool
	cmd := &cobra.Command{
		Use:   "prepare-candidates",
		Short: "采集目标交易日当日数据并生成单日数据报告",
		RunE: func(cmd *cobra.Command, args []string) error {
			payload, err := prepare.BuildPayload(cmd.Context(), dateText)
			if err != nil {
				return err
			}
			if writeDataReport {
				sectorSnapshot := prepare.CollectSectorSnapshot(cmd.Context(), payload)
				path, writeErr := prepare.WriteDataReport(payload, sectorSnapshot, "")
				if writeErr != nil {
					return writeErr
				}
				unmatched := 0
				sectorRows := 0
				if sectorSnapshot != nil {
					unmatched = len(sectorSnapshot.UnmatchedThemes)
					sectorRows = len(sectorSnapshot.Rows)
				}
				return printJSON(map[string]any{
					"data_report_path":      path,
					"data_json_path":        payload.DataJSONPath,
					"report_path":           payload.ReportPath,
					"data_date":             payload.DataDate,
					"stock_count":           len(payload.Stocks),
					"theme_count":           len(payload.Themes),
					"sector_row_count":      sectorRows,
					"unmatched_theme_count": unmatched,
				})
			}
			if asJSON {
				return printJSON(payload)
			}
			if compact {
				return printCompactJSON(prepare.BuildCompactPayload(payload))
			}
			renderPrepareText(payload)
			return nil
		},
	}
	cmd.Flags().StringVar(&dateText, "date", "", "目标数据日期 YYYYMMDD，默认最近有数据的交易日")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出完整 JSON，供审计和调试")
	cmd.Flags().BoolVar(&compact, "compact", false, "输出模型友好的单行紧凑 JSON")
	cmd.Flags().BoolVar(&writeDataReport, "write-data-report", false,
		"生成固定模板的数据报告到 report/涨停复盘/数据/<data_date>.md")
	cmd.MarkFlagsMutuallyExclusive("json", "compact")
	return cmd
}

func newFetchLimitUpCommand() *cobra.Command {
	var opts limitup.LimitUpOptions
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "fetch-limit-up",
		Short: "获取涨停、跌停、炸板池与昨日表现",
		RunE: func(cmd *cobra.Command, args []string) error {
			payload, err := limitup.FetchLimitUp(cmd.Context(), opts)
			if err != nil {
				return err
			}
			if asJSON {
				if printErr := printJSON(payload); printErr != nil {
					return printErr
				}
			} else {
				renderLimitUpText(payload)
			}
			if !payload.DataAvailable {
				return fmt.Errorf("%s 未取到涨停池数据（非交易日或超出接口覆盖范围）", payload.BaseDate)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&opts.Date, "date", "", "数据日期 YYYYMMDD")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	cmd.Flags().BoolVar(&opts.CurrentOnly, "current-only", false, "只拉当日池，前一日池读取已保存文件")
	cmd.Flags().StringVar(&opts.PreviousPoolDir, "previous-pool-dir", "", "前一日涨停池目录，默认当前目录 report/涨停池")
	return cmd
}

func newFetchLimitUpHistoryCommand() *cobra.Command {
	var dateText string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "fetch-limit-up-history",
		Short: "获取同花顺历史涨停成功池",
		RunE: func(cmd *cobra.Command, args []string) error {
			payload, err := limitup.FetchHistory(cmd.Context(), dateText)
			if err != nil {
				return err
			}
			if asJSON {
				if printErr := printJSON(payload); printErr != nil {
					return printErr
				}
			} else {
				renderHistoryText(payload)
			}
			if len(payload.Rows) == 0 {
				return fmt.Errorf("%s 未获取到历史涨停池数据", dateText)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dateText, "date", "", "日期 YYYYMMDD")
	_ = cmd.MarkFlagRequired("date")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	return cmd
}
