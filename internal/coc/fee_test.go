package coc

import "testing"

// Failure mode 3: a wrong fee — rate, bounds, rounding, lab cost folded in, or
// a single-source figure shown as settled.
func TestPVoCFee(t *testing.T) {
	r := New()
	cases := []struct {
		route     string
		fob, want int64
		bound     string
		raw       int64
	}{
		{"A", 48_000_00, 300_00, "minimum", 288_00}, // 0.6% of 48,000 = 288, raised to the 300 minimum
		{"A", 100_000_00, 600_00, "", 600_00},       // 0.6% of 100,000
		{"B", 100_000_00, 550_00, "", 550_00},       // 0.55%
		{"C", 100_000_00, 500_00, "", 500_00},       // 0.5%
		{"A", 1_000_000_00, 3500_00, "maximum", 6000_00},
		{"B", 12_345_67, 300_00, "minimum", 67_90}, // 12,345.67 x 0.55% = 67.901185 -> 67.90
		{"C", 70_001_01, 350_01, "", 350_01},       // 70,001.01 x 0.5% = 350.00505 -> 350.01 (half up)
	}
	for _, c := range cases {
		f := r.PVoCFee(c.route, c.fob, 0)
		if !f.Available || f.FeeCents != c.want || f.Bound != c.bound || f.RawCents != c.raw {
			t.Errorf("route %s FOB %s: got fee %d raw %d bound %q (%s); want %d raw %d %q", c.route, FormatUSD(c.fob), f.FeeCents, f.RawCents, f.Bound, f.Reason, c.want, c.raw, c.bound)
		}
	}
}

func TestPVoCFeeKeepsLabApartAndIsDraftUntilConfirmed(t *testing.T) {
	r := New()
	f := r.PVoCFee("A", 100_000_00, 450_00)
	if f.FeeCents != 600_00 || f.LabCents != 450_00 || f.TotalCents != 1050_00 {
		t.Fatalf("lab cost must sit beside the fee, not inside it: %+v", f)
	}
	if !f.Draft || len(f.Unconfirmed) != 3 {
		t.Fatalf("shipped single-source figures must make the estimate a draft: %+v", f)
	}
	for _, k := range []string{"kenya-pvoc.fee.A", "kenya-pvoc.fee.min", "kenya-pvoc.fee.max"} {
		v := map[string]string{"kenya-pvoc.fee.A": "0.6", "kenya-pvoc.fee.min": "300", "kenya-pvoc.fee.max": "3,500"}[k]
		if _, err := r.SetSetting(k, v, true, today); err != nil {
			t.Fatal(err)
		}
	}
	if f := r.PVoCFee("A", 100_000_00, 0); f.Draft || f.FeeCents != 600_00 {
		t.Fatalf("all figures confirmed: %+v", f)
	}
}

func TestPVoCFeeRefusesMissingOrBrokenFigures(t *testing.T) {
	r := New()
	r.Settings[indexOf(r, "kenya-pvoc.fee.max")].Value = nil
	if f := r.PVoCFee("A", 1000_00, 0); f.Available {
		t.Fatal("estimated with an empty maximum")
	}
	r = New()
	r.Settings[indexOf(r, "kenya-pvoc.fee.min")].Value = v64(5000_00)
	if f := r.PVoCFee("A", 1000_00, 0); f.Available {
		t.Fatal("estimated with minimum above maximum")
	}
	if f := New().PVoCFee("PC-UNREG", 1000_00, 0); f.Available {
		t.Fatal("estimated a PVoC fee for a non-PVoC route")
	}
}
