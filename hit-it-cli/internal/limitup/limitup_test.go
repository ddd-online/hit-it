package limitup

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ddd-online/hit-it/hit-it-cli/internal/market"
)

func testFloat(v float64) *float64 { return &v }
func testInt(v int) *int           { return &v }

func TestFormatTimeAndBoardSemantics(t *testing.T) {
	if got := fmtTime(92500); got != "09:25:00" {
		t.Fatalf("fmtTime(92500) = %q", got)
	}
	if got := fmtTime(nil); got != "-" {
		t.Fatalf("fmtTime(nil) = %q", got)
	}
	raw := (6 << 16) | 11
	days, count := decodeBoard(raw)
	if days == nil || count == nil || *days != 11 || *count != 6 {
		t.Fatalf("decodeBoard = %v,%v", days, count)
	}
	exactRaw := (4 << 16) | 4
	days, count = decodeBoard(exactRaw)
	if days == nil || count == nil || *days != 4 || *count != 4 {
		t.Fatalf("decodeBoard equal window = %v,%v", days, count)
	}
}

func TestPrevZTTodayRowsSuspensionAndUnmatched(t *testing.T) {
	previous := []PoolRow{
		{Code: "sh605255", Name: "停牌", Industry: "汽车零部", BoardCount: testInt(4)},
		{Code: "sh600001", Name: "缺失", Industry: "测试", BoardCount: testInt(1)},
		{Code: "sz002261", Name: "未撮合", Industry: "软件服务", BoardCount: testInt(1)},
	}
	quotes := map[string]*market.Quote{
		"605255": {
			Open: testFloat(0), High: testFloat(0), Low: testFloat(0),
			VolumeHands: testFloat(0), QuoteDate: "20261116",
		},
		"002261": {
			Open: testFloat(0), High: testFloat(0), Low: testFloat(0),
			VolumeHands: testFloat(0), PrevClose: testFloat(32.82),
			QuoteDate: "20261119", DateTime: "20261119092340",
		},
	}
	rows := prevZTTodayRows(previous, quotes, map[string]bool{}, map[string]bool{}, "20261116")
	if !rows[0].Suspended || rows[0].TodayOpen != nil || rows[0].GapPct != nil ||
		rows[0].OpenClass != "-" || rows[0].CloseState != "停牌" {
		t.Fatalf("suspended row mismatch: %+v", rows[0])
	}
	if rows[1].Suspended || rows[1].GapPct != nil || rows[1].CloseState != "-" {
		t.Fatalf("missing quote row mismatch: %+v", rows[1])
	}
	if rows[2].OpenStatus != "未撮合" || rows[2].GapPct != nil || rows[2].OpenClass != "-" {
		t.Fatalf("unmatched row mismatch: %+v", rows[2])
	}
}

func TestOpenCloseSummaryUnmatchedNulls(t *testing.T) {
	rows := []YesterdayRow{
		{OpenStatus: "未撮合", OpenClass: "-", CloseState: "-"},
		{OpenStatus: "未撮合", OpenClass: "-", CloseState: "-"},
	}
	summary := openCloseSummary(rows)
	if summary.Status != "未撮合" || summary.Unmatched != 2 {
		t.Fatalf("unexpected status: %+v", summary)
	}
	if summary.UpOpen != nil || summary.FlatOpen != nil || summary.DownOpen != nil ||
		summary.AvgGapPct != nil || summary.MedianGapPct != nil {
		t.Fatalf("unmatched counts must stay nil: %+v", summary)
	}
}

func TestBoardStructure(t *testing.T) {
	rows := []PoolRow{
		{BoardCount: testInt(1)},
		{BoardCount: testInt(2)},
		{BoardCount: testInt(2)},
		{BoardCount: testInt(4)},
		{BoardCount: nil},
	}
	maxBoard, twoPlus, counts := boardStructure(rows)
	if maxBoard == nil || *maxBoard != 4 || twoPlus != 3 {
		t.Fatalf("max=%v twoPlus=%d", maxBoard, twoPlus)
	}
	if counts["2"] != 2 || counts["未获取"] != 1 {
		t.Fatalf("counts=%v", counts)
	}
	if boardBucket(nil) != "未获取" {
		t.Fatalf("nil bucket=%s", boardBucket(nil))
	}
}

func TestBuildCurrentDayPayloadHasNoPreviousDayData(t *testing.T) {
	base := "20261218"
	quoteDate := "20261218"
	quoteTime := "2026-12-18 15:00:00"
	zt := []PoolRow{
		{Code: "sh600001", BoardCount: testInt(1), FirstSeal: "09:35:00"},
		{Code: "sh600002", BoardCount: testInt(2), FirstSeal: "09:30:00"},
	}
	payload := buildCurrentDayPayload(&base, &quoteDate, &quoteTime, true, nil, zt, nil, nil, nil)
	if payload.PrevDate != "" || len(payload.PrevZtRows) != 0 || payload.YesterdayPerformance.PrevZtCount != 0 ||
		payload.YesterdayOpenClose.Overall.Sample != 0 || len(payload.IndustryPromotion) != 0 {
		t.Fatalf("single-day payload must not carry previous-day data: %+v", payload)
	}
	if payload.Overview.ZtCount != 2 || payload.Overview.MaxBoard == nil ||
		*payload.Overview.MaxBoard != 2 || payload.Overview.TwoPlusCount != 1 {
		t.Fatalf("current-day market structure mismatch: %+v", payload.Overview)
	}
}

func TestMarketClosedUsesShanghaiTime(t *testing.T) {
	tz := time.FixedZone("CST", 8*3600)
	atClose := time.Date(2026, 11, 13, 15, 0, 0, 0, tz)
	if !MarketClosed(atClose, "2026-11-13", "20261113") {
		t.Fatal("15:00 with matching quote date should be closed")
	}
	beforeClose := time.Date(2026, 11, 13, 14, 59, 0, 0, tz)
	if MarketClosed(beforeClose, "2026-11-13", "20261113") {
		t.Fatal("14:59 must not be closed")
	}
	if MarketClosed(time.Date(2026, 11, 13, 16, 0, 0, 0, tz), "2026-11-13", "20261112") {
		t.Fatal("quote date mismatch must not be closed")
	}
}

func TestHistoricalBackfillDateDetection(t *testing.T) {
	if !isHistoricalBackfill("20261214", "20261218") {
		t.Fatal("earlier target date must be detected as historical backfill")
	}
	if !isHistoricalBackfill("20261214", "2026-12-18") {
		t.Fatal("mixed date formats must be normalized before comparison")
	}
	if isHistoricalBackfill("20261218", "20261218") {
		t.Fatal("latest target date is not historical backfill")
	}
	if isHistoricalBackfill("20261218", "20261214") {
		t.Fatal("target date later than latest quote must not be historical backfill")
	}
	if isHistoricalBackfill("20261218", "") {
		t.Fatal("missing latest quote date must not force historical backfill")
	}
}

func TestSavedPreviousPoolExactDateAndNoOverwrite(t *testing.T) {
	temp := t.TempDir()
	dir := filepath.Join(temp, "report", "涨停池")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	older := filepath.Join(dir, "2026-11-11.json")
	payload := `{"data_date":"2026-11-11","stocks":[]}`
	if err := os.WriteFile(older, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 11, 13, 0, 0, 0, 0, chinaTZ)
	expected := time.Date(2026, 11, 12, 0, 0, 0, 0, chinaTZ)
	if _, _, err := loadSavedPreviousPool(base, dir, &expected); err == nil {
		t.Fatal("missing exact previous date must fail instead of falling back")
	}
	exactPath := filepath.Join(dir, "2026-11-12.json")
	exact := `{"data_date":"2026-11-12","stocks":[]}`
	if err := os.WriteFile(exactPath, []byte(exact), 0o644); err != nil {
		t.Fatal(err)
	}
	date, loaded, err := loadSavedPreviousPool(base, dir, &expected)
	if err != nil || date.Format("2006-01-02") != "2026-11-12" || loaded == nil {
		t.Fatalf("exact previous pool load failed: %v", err)
	}
	writePath := filepath.Join(temp, "pool.json")
	if created, err := WriteLimitPool(writePath, &SavedPool{DataDate: "2026-11-12", Stocks: []PoolStock{}}); err != nil || !created {
		t.Fatalf("first write failed: %v", err)
	}
	if created, err := WriteLimitPool(writePath, &SavedPool{DataDate: "2026-11-12", Stocks: []PoolStock{{Code: "sh600000"}}}); err != nil || created {
		t.Fatalf("existing pool must not be overwritten: %v", err)
	}
}
