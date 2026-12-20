package prepare

import (
	"context"
	"strings"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/sector"
)

func CollectSectorSnapshot(ctx context.Context, payload *PreparePayload) *SectorSnapshot {
	themes := make([]string, 0)
	for _, row := range payload.Themes {
		if row.Theme != "" && !strings.HasPrefix(row.Theme, "名称组:") {
			themes = append(themes, row.Theme)
		}
	}
	snapshot := &SectorSnapshot{
		Themes:       themes,
		FieldQuality: map[string]sector.BoardFieldQuality{},
	}
	if payload.HistoricalBackfill {
		snapshot.Limitations = []string{"历史回补：目标交易日题材板块行情未获取"}
		return snapshot
	}
	if len(themes) == 0 {
		snapshot.Limitations = []string{"无精确题材，未请求题材板块行情"}
		return snapshot
	}
	top := len(themes) * 5
	if top < 1000 {
		top = 1000
	}
	boards, err := sector.FetchBoards(ctx, sector.BoardsOptions{
		Type:   "concept",
		Sort:   "change",
		Top:    top,
		Search: themes,
		Source: "auto",
	})
	if err != nil {
		snapshot.Limitations = []string{"题材板块行情未获取：" + err.Error()}
		return snapshot
	}
	snapshot.Source = &boards.Source
	snapshot.SourceName = &boards.SourceName
	snapshot.QuoteTime = boards.QuoteTime
	snapshot.FieldQuality = boards.FieldQuality
	snapshot.Limitations = append([]string{}, boards.Limitations...)
	matched := make(map[string]bool)
	for _, row := range boards.Rows {
		name := strings.ToLower(row.Name)
		matches := make([]string, 0)
		for _, theme := range themes {
			if strings.Contains(name, strings.ToLower(theme)) {
				matches = append(matches, theme)
				matched[theme] = true
			}
		}
		snapshot.Rows = append(snapshot.Rows, SectorRow{
			MatchedThemes: matches,
			Row:           row,
			Source:        boards.Source,
		})
	}
	for _, theme := range themes {
		if !matched[theme] {
			snapshot.UnmatchedThemes = append(snapshot.UnmatchedThemes, theme)
		}
	}
	return snapshot
}
