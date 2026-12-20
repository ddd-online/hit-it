package cli

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func Execute() {
	root := NewRootCommand()
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func NewRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:           "hit-it-cli",
		Short:         "A 股涨停复盘数据与报告命令行",
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       "1.11.1",
	}
	root.AddCommand(
		newSaveLimitPoolCommand(),
		newPrepareCandidatesCommand(),
		newCompareReportsCommand(),
		newFetchLimitUpCommand(),
		newFetchLimitUpHistoryCommand(),
		newFetchStockMetricsCommand(),
		newFetchStockStructureCommand(),
		newFetchSectorBoardsCommand(),
		newFetchSectorLeadersCommand(),
		newFetchNewsCommand(),
		newFetchCapitalFlowCommand(),
		newFetchQuoteCommand(),
	)
	return root
}

func printJSON(value any) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func printCompactJSON(value any) error {
	body, err := json.Marshal(value)
	if err != nil {
		return err
	}
	fmt.Println(string(body))
	return nil
}
