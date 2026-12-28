package coc

import (
	"strings"
	"testing"
)

func TestParseHundredthsAcceptsWellFormedGroupings(t *testing.T) {
	cases := map[string]int64{
		"12500":        1250000,
		"12,500":       1250000,
		"12,500.5":     1250050,
		"1,00,000":     10000000, // Indian grouping
		"100,000":      10000000, // international grouping
		"12,34,567.89": 123456789,
		"1,234,567.89": 123456789,
		"0.55":         55,
		" 300 ":        30000,
	}
	for in, want := range cases {
		got, err := ParseHundredths(in)
		if err != nil || got != want {
			t.Errorf("ParseHundredths(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
}

func TestParseHundredthsRefusesMisplacedCommas(t *testing.T) {
	for _, in := range []string{"1,5", "1,00,00", "80,50", "1234,567", ",500", "12.345", "1.", "-5", "5e3", "", "12,500.5.0"} {
		if got, err := ParseHundredths(in); err == nil {
			t.Errorf("ParseHundredths(%q) = %d, want an error", in, got)
		} else if in != "" && !strings.Contains(err.Error(), in) {
			t.Errorf("ParseHundredths(%q) error %q does not quote what was typed", in, err)
		}
	}
}

func TestFormatHundredths(t *testing.T) {
	for in, want := range map[int64]string{0: "0.00", 5: "0.05", 1250050: "12,500.50", 123456789: "1,234,567.89", 30000: "300.00"} {
		if got := FormatHundredths(in); got != want {
			t.Errorf("FormatHundredths(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestNormaliseHSTreatsTypingsAsOneCode(t *testing.T) {
	for _, in := range []string{"8504.40.10", "8504 40 10", "8504-40-10", "85044010"} {
		if got, err := NormaliseHS(in); err != nil || got != "85044010" {
			t.Errorf("NormaliseHS(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"85O4", "850", "8504/40", "1234567890123"} {
		if _, err := NormaliseHS(in); err == nil {
			t.Errorf("NormaliseHS(%q) accepted a bad code", in)
		}
	}
	if got, err := NormaliseHSPrefix("85"); err != nil || got != "85" {
		t.Errorf("a two-digit chapter prefix should be accepted, got %q %v", got, err)
	}
}

func TestDates(t *testing.T) {
	d := Date("2026-12-29")
	if d.AddDays(3) != "2027-01-01" || d.DaysUntil("2027-01-01") != 3 || Date("2027-01-01").DaysUntil(d) != -3 {
		t.Fatal("date arithmetic is off")
	}
	if _, err := ParseDate("29/12/2026"); err == nil {
		t.Fatal("a day-first date was accepted")
	}
}
