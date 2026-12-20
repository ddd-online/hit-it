package sector

import (
	"testing"
)

func sf(v float64) *float64 { return &v }

func TestBoardSourceCapabilityAndFieldQuality(t *testing.T) {
	bk := "BK1134"
	capability := BoardSourceCapability("eastmoney", &bk)
	if !capability.DownstreamSupported {
		t.Fatal("eastmoney BK board should support downstream")
	}
	tencentCode := "pt02GN2006"
	capability = BoardSourceCapability("tencent", &tencentCode)
	if capability.DownstreamSupported || capability.DownstreamReason == nil {
		t.Fatal("tencent board must be marked unsupported")
	}
	rows := []BoardRow{
		{ChangePct: sf(1), Change5Pct: sf(2), MainInflowYi: sf(3)},
		{ChangePct: sf(-1), Change5Pct: nil, MainInflowYi: nil},
	}
	quality := SummarizeFieldQuality(rows, []string{"change_pct", "change5_pct", "main_inflow_yi"})
	if quality["change_pct"].Status != "exact" {
		t.Fatalf("change_pct quality=%+v", quality["change_pct"])
	}
	if quality["change5_pct"].Status != "partial" || quality["main_inflow_yi"].Missing != 1 {
		t.Fatalf("partial quality mismatch: %+v", quality)
	}
}

func TestComputeDiffusion(t *testing.T) {
	rows := []LeaderRow{
		{ChangePct: sf(10), LimitUp: true},
		{ChangePct: sf(5), LimitUpTouched: true},
		{ChangePct: sf(-10), LimitDown: true},
		{ChangePct: sf(3)},
		{ChangePct: sf(0)},
		{ChangePct: sf(-2)},
		{ChangePct: sf(0), Suspended: true},
		{ChangePct: nil},
		{ChangePct: sf(-1)},
	}
	d := ComputeDiffusion(rows, true)
	if d.Total != 9 || d.Eligible != 4 || d.Up != 1 || d.Down != 2 || d.Flat != 1 {
		t.Fatalf("unexpected diffusion counts: %+v", d)
	}
	if d.ExcludedLimitUp != 1 || d.ExcludedLimitTouched != 1 ||
		d.ExcludedLimitDown != 1 || d.ExcludedSuspended != 1 || d.ExcludedUnquoted != 1 {
		t.Fatalf("unexpected exclusions: %+v", d)
	}
	if d.RatePct == nil || *d.RatePct != 25 {
		t.Fatalf("rate=%v", d.RatePct)
	}
}

func TestNormalizeLeaderRowsKeepsST(t *testing.T) {
	rows := normalizeLeaderRows([]map[string]any{
		{
			"f12": "600001", "f13": "1", "f14": "*ST测试",
			"f3": -5.0, "f8": 1.0, "f21": 10.0,
		},
		{
			"f12": "600002", "f13": "1", "f14": "平盘股份",
			"f3": 0.0, "f8": 30.0, "f21": 10.0,
		},
	})
	if len(rows) != 2 || rows[0].Code != "sh600001" || rows[1].Code != "sh600002" {
		t.Fatalf("rows filtered unexpectedly: %+v", rows)
	}
	if !isLimitUpTouched(sf(5.3), sf(5.0), "600001", "*ST测试") {
		t.Fatal("ST 5% touched threshold failed")
	}
	if isLimitUpTouched(sf(5.3), sf(5.0), "600001", "普通股份") {
		t.Fatal("non-ST 10% threshold should not be touched at 5.3")
	}
}

func TestEastmoneyDuplicateGain10(t *testing.T) {
	rows := normalizeEastmoneyRows([]map[string]any{
		{"f12": "BK0001", "f14": "甲", "f109": 1.14, "f160": 1.14},
		{"f12": "BK0002", "f14": "乙", "f109": 2.5, "f160": 2.5},
	})
	if rows[0].Change10Pct != nil || !rows[0].Change10Duplicate {
		t.Fatalf("duplicate gain10 not cleared: %+v", rows[0])
	}
}
