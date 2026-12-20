package limitup

import (
	"strings"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/market"
)

type PoolRow struct {
	Code             string   `json:"code"`
	Name             string   `json:"name"`
	Price            *float64 `json:"price"`
	Pct              *float64 `json:"pct,omitempty"`
	ChangePct        *float64 `json:"change_pct,omitempty"`
	AmountYi         *float64 `json:"amount_yi,omitempty"`
	FloatCapYi       *float64 `json:"float_cap_yi,omitempty"`
	TotalCapYi       *float64 `json:"total_cap_yi,omitempty"`
	TurnoverPct      *float64 `json:"turnover_pct,omitempty"`
	BoardCount       *int     `json:"board_count"`
	FirstSeal        string   `json:"first_seal,omitempty"`
	LastSeal         string   `json:"last_seal,omitempty"`
	BreakCount       *int     `json:"break_count,omitempty"`
	OpenCount        *int     `json:"open_count,omitempty"`
	SealFundYi       *float64 `json:"seal_fund_yi,omitempty"`
	SealAmountYuan   *float64 `json:"seal_amount_yuan,omitempty"`
	Industry         string   `json:"industry,omitempty"`
	ZtStat           string   `json:"zt_stat,omitempty"`
	BoardDays        *int     `json:"board_days,omitempty"`
	BoardWindowCount *int     `json:"board_window_count,omitempty"`
	BoardWindow      *string  `json:"board_window,omitempty"`
	OneWord          *bool    `json:"one_word,omitempty"`
	Themes           []string `json:"themes,omitempty"`
	ReasonTags       []string `json:"reason_tags,omitempty"`
	ReasonText       *string  `json:"reason_text,omitempty"`
	MarketType       any      `json:"market_type,omitempty"`
	LimitUpType      any      `json:"limit_up_type,omitempty"`
	SealVolume       *float64 `json:"seal_volume,omitempty"`
	MarketCapYuan    *float64 `json:"market_cap_yuan,omitempty"`
	ChangeTag        any      `json:"change_tag,omitempty"`
}

func (r PoolRow) PctValue() *float64 {
	if r.Pct != nil {
		return r.Pct
	}
	return r.ChangePct
}

func (r PoolRow) Break() *int {
	if r.BreakCount != nil {
		return r.BreakCount
	}
	return r.OpenCount
}

func (r PoolRow) SealYi() *float64 {
	if r.SealFundYi != nil {
		return r.SealFundYi
	}
	if r.SealAmountYuan != nil {
		return market.Round(*r.SealAmountYuan/1e8, 2)
	}
	return nil
}

func (r PoolRow) Board() *int {
	return r.BoardCount
}

func (r PoolRow) ThemeList() []string {
	if r.Themes != nil {
		return r.Themes
	}
	return []string{}
}

func (r PoolRow) EffectiveIndustry() string {
	if strings.TrimSpace(r.Industry) == "" {
		return "-"
	}
	return r.Industry
}

type HistoryRow struct {
	Code             string   `json:"code"`
	Name             string   `json:"name"`
	Price            *float64 `json:"price"`
	ChangePct        *float64 `json:"change_pct"`
	TurnoverPct      *float64 `json:"turnover_pct"`
	MarketType       any      `json:"market_type"`
	LimitUpType      any      `json:"limit_up_type"`
	BoardDays        *int     `json:"board_days"`
	BoardWindowCount *int     `json:"board_window_count"`
	BoardCount       *int     `json:"board_count"`
	BoardWindow      any      `json:"board_window"`
	OpenCount        *int     `json:"open_count"`
	FirstSeal        *string  `json:"first_seal"`
	LastSeal         *string  `json:"last_seal"`
	SealAmountYuan   *float64 `json:"seal_amount_yuan"`
	SealVolume       *float64 `json:"seal_volume"`
	MarketCapYuan    *float64 `json:"market_cap_yuan"`
	ReasonText       *string  `json:"reason_text"`
	ReasonTags       []string `json:"reason_tags"`
	ChangeTag        any      `json:"change_tag"`
}

func (r HistoryRow) ToPoolRow() PoolRow {
	return PoolRow{
		Code:             r.Code,
		Name:             r.Name,
		Price:            r.Price,
		ChangePct:        r.ChangePct,
		TurnoverPct:      r.TurnoverPct,
		BoardCount:       r.BoardCount,
		FirstSeal:        derefString(r.FirstSeal, "-"),
		LastSeal:         derefString(r.LastSeal, "-"),
		OpenCount:        r.OpenCount,
		SealAmountYuan:   r.SealAmountYuan,
		BoardDays:        r.BoardDays,
		BoardWindowCount: r.BoardWindowCount,
		ReasonTags:       r.ReasonTags,
		ReasonText:       r.ReasonText,
		MarketType:       r.MarketType,
		LimitUpType:      r.LimitUpType,
		SealVolume:       r.SealVolume,
		MarketCapYuan:    r.MarketCapYuan,
		ChangeTag:        r.ChangeTag,
	}
}

func derefString(value *string, fallback string) string {
	if value == nil {
		return fallback
	}
	return *value
}
