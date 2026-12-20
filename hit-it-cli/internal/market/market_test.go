package market

import (
	"testing"
	"time"
)

func fptr(v float64) *float64 { return &v }

func TestInferSecCode(t *testing.T) {
	cases := map[string]string{
		"600001": "sh600001",
		"000001": "sz000001",
		"920001": "bj920001",
		"430001": "bj430001",
		"bad":    "",
	}
	for input, expected := range cases {
		if got := InferSecCode(input); got != expected {
			t.Errorf("InferSecCode(%q)=%q want %q", input, got, expected)
		}
	}
}

func TestClearDuplicateGain10(t *testing.T) {
	rows := []map[string]any{
		{"change5_pct": 1.14, "change10_pct": 1.14},
		{"change5_pct": 2.50, "change10_pct": 2.50},
	}
	if !ClearDuplicateGain10(rows) {
		t.Fatal("duplicate gain10 should be detected")
	}
	for _, row := range rows {
		if row["change10_pct"] != nil || row["change10_duplicate"] != true {
			t.Fatalf("unexpected row after clear: %v", row)
		}
	}
	rows = []map[string]any{
		{"change5_pct": 1.14, "change10_pct": 2.28},
		{"change5_pct": 2.50, "change10_pct": 5.00},
	}
	if ClearDuplicateGain10(rows) {
		t.Fatal("different gain5/gain10 must not be marked duplicate")
	}
}

func TestMetricQualityAndHelpers(t *testing.T) {
	if metricQuality("东方财富日K（精确换手率）", nil) != "exact" {
		t.Fatal("eastmoney exact metric should be exact")
	}
	if metricQuality("腾讯日K（换手率与成交额原始口径）", nil) != "exact" {
		t.Fatal("tencent kline with raw turnover and amount should not be degraded")
	}
	if metricQuality("腾讯日K（换手率≈）", []string{"近似换手"}) != "degraded" {
		t.Fatal("tencent fallback should be degraded")
	}
	if got := movingAverage([]float64{1, 2, 3, 4, 5}, 5); got == nil || *got != 3 {
		t.Fatalf("movingAverage=%v", got)
	}
	if got := PctChange(fptr(11), fptr(10)); got == nil || *got != 10 {
		t.Fatalf("PctChange=%v", got)
	}
}

func TestMetricQualityForDateRejectsCrossDateData(t *testing.T) {
	source := "腾讯日K（换手率与成交额原始口径）"
	if got := metricQualityForDate(source, nil, "2026-12-18", "2026-12-14"); got != "unavailable" {
		t.Fatalf("cross-date metric quality=%q, want unavailable", got)
	}
	if got := metricQualityForDate(source, nil, "2026-12-14", "20261214"); got != "exact" {
		t.Fatalf("target-date metric quality=%q, want exact", got)
	}
}

func TestParseTencentKlineKeepsTurnoverAndAmount(t *testing.T) {
	raw := []byte(`{"data":{"sh603163":{"qfqday":[["2026-12-18","59.58","64.79","64.79","59.58","27435.00",{},"2.74","17486.60",""]]}}}`)
	bars, err := parseKlineDoc(raw, "sh603163")
	if err != nil {
		t.Fatal(err)
	}
	if len(bars) != 1 {
		t.Fatalf("bars=%d", len(bars))
	}
	if bars[0].TurnoverPct == nil || *bars[0].TurnoverPct != 2.74 {
		t.Fatalf("turnover=%v", bars[0].TurnoverPct)
	}
	if bars[0].AmountYuan == nil || *bars[0].AmountYuan != 174866000 {
		t.Fatalf("amount=%v", bars[0].AmountYuan)
	}
}

func TestPrepareTencentKlineBarsDoesNotDegradeExplicitFields(t *testing.T) {
	raw := []KlineBar{{
		Date: "2026-12-18", Open: fptr(59.58), Close: fptr(64.79), High: fptr(64.79), Low: fptr(59.58),
		VolumeHands: fptr(27435), TurnoverPct: fptr(2.74), AmountYuan: fptr(174866000),
	}}
	bars, limitations := prepareTencentKlineBars(raw, &Quote{Price: fptr(100), FloatCapYi: fptr(10)})
	if len(bars) != 1 || bars[0].TurnoverPct == nil || *bars[0].TurnoverPct != 2.74 {
		t.Fatalf("explicit turnover overwritten: %+v", bars)
	}
	if bars[0].AmountYuan == nil || *bars[0].AmountYuan != 174866000 {
		t.Fatalf("amount lost: %+v", bars[0])
	}
	if len(limitations) != 0 {
		t.Fatalf("explicit tencent fields should not add approximation limitation: %v", limitations)
	}
}

func TestPrepareTencentKlineBarsApproximatesOnlyWhenMissing(t *testing.T) {
	raw := []KlineBar{{
		Date: "2026-12-18", Open: fptr(9.5), Close: fptr(10), High: fptr(10), Low: fptr(9.5),
		VolumeHands: fptr(100000),
	}}
	bars, limitations := prepareTencentKlineBars(raw, &Quote{Price: fptr(10), FloatCapYi: fptr(10)})
	if len(bars) != 1 || bars[0].TurnoverPct == nil || *bars[0].TurnoverPct != 10 {
		t.Fatalf("approximate turnover mismatch: %+v", bars)
	}
	if len(limitations) == 0 {
		t.Fatal("missing raw turnover must add approximation limitation")
	}
}

func TestValidEastmoneyKlineRejectsStaleAndWeekend(t *testing.T) {
	stale := []KlineBar{{Date: "2026-12-16"}, {Date: "2026-12-17"}}
	if validEastmoneyKline(stale, "2026-12-18") {
		t.Fatal("stale eastmoney kline must be rejected")
	}
	valid := []KlineBar{{Date: "2026-12-17"}, {Date: "2026-12-18"}}
	if !validEastmoneyKline(valid, "2026-12-18") {
		t.Fatal("target-date eastmoney kline should be accepted")
	}
	weekend := []KlineBar{{Date: "2026-12-18"}, {Date: "2026-12-19"}}
	if validEastmoneyKline(weekend, "") {
		t.Fatal("weekend kline must be rejected")
	}
	if validEastmoneyKline(nil, "2026-12-18") {
		t.Fatal("empty kline must be rejected")
	}
}

func TestSelectEastmoneyKlineContinuesAfterHostFailure(t *testing.T) {
	const badHost = "test-kline-bad.invalid"
	const goodHost = "test-kline-good.invalid"
	defer func() {
		eastmoneyHostStateMu.Lock()
		delete(eastmoneyHostUnavailable, badHost)
		delete(eastmoneyHostUnavailable, goodHost)
		eastmoneyHostStateMu.Unlock()
	}()

	var called []string
	bars, ok := selectEastmoneyKline([]string{badHost, goodHost}, func(host string) ([]KlineBar, bool) {
		called = append(called, host)
		if host == badHost {
			return nil, false
		}
		return []KlineBar{{Date: "2026-12-18"}}, true
	})
	if !ok || len(bars) != 1 || bars[0].Date != "2026-12-18" {
		t.Fatalf("failover result mismatch: ok=%v bars=%+v", ok, bars)
	}
	if len(called) != 2 || called[0] != badHost || called[1] != goodHost {
		t.Fatalf("hosts not retried in order: %v", called)
	}

	called = nil
	_, ok = selectEastmoneyKline([]string{badHost, goodHost}, func(host string) ([]KlineBar, bool) {
		called = append(called, host)
		return []KlineBar{{Date: "2026-12-18"}}, true
	})
	if !ok || len(called) != 1 || called[0] != goodHost {
		t.Fatalf("failed host was not skipped on next call: %v", called)
	}
}

func TestProductionEastmoneyKlineHostsExcludeUnreliableTestNode(t *testing.T) {
	for _, host := range eastmoneyKlineHosts {
		if host == "push2test.eastmoney.com" {
			t.Fatal("push2test returned inconsistent recent K-lines and must not be used for production data")
		}
	}
}

func TestChipDistribution(t *testing.T) {
	bars := []KlineBar{
		{Date: "2026-01-01", Open: fptr(9.8), High: fptr(10.2), Low: fptr(9.5), Close: fptr(10.0), TurnoverPct: fptr(10.0)},
		{Date: "2026-01-02", Open: fptr(10.0), High: fptr(10.8), Low: fptr(9.9), Close: fptr(10.5), TurnoverPct: fptr(12.0)},
	}
	chips := ComputeChipDistribution(bars, fptr(10.5))
	if chips == nil {
		t.Fatal("chips should be computed")
	}
	if chips.SampleDays != 2 || chips.CurrentPrice != 10.5 {
		t.Fatalf("unexpected chips: %+v", chips)
	}
	if chips.Cost70Low > chips.Cost70High || chips.Cost90Low > chips.Cost90High {
		t.Fatalf("invalid cost ranges: %+v", chips)
	}
	if chips.AvgCost <= 0 || chips.PeakPrice <= 0 {
		t.Fatalf("invalid cost fields: %+v", chips)
	}
}

func TestFlowPartialDay(t *testing.T) {
	tz := time.FixedZone("CST", 8*3600)
	morning := time.Date(2026, 11, 19, 9, 42, 0, 0, tz)
	date := "2026-11-19"
	if !flowDayIsPartial(&date, morning) {
		t.Fatal("morning same-day flow should be partial")
	}
	afterClose := time.Date(2026, 11, 19, 15, 1, 0, 0, tz)
	if flowDayIsPartial(&date, afterClose) {
		t.Fatal("after-close flow should not be partial")
	}
}
