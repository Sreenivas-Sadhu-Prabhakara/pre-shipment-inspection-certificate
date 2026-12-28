package coc

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Date is a calendar day written YYYY-MM-DD, or empty for "not given".
// ISO dates compare correctly as strings, so the zero value and ordering need
// no further help.
type Date string

const dateLayout = "2006-01-02"

// ParseDate accepts YYYY-MM-DD or an empty string.
func ParseDate(raw string) (Date, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	t, err := time.Parse(dateLayout, raw)
	if err != nil {
		return "", fmt.Errorf("%q is not a date: write it as YYYY-MM-DD", raw)
	}
	return Date(t.Format(dateLayout)), nil
}

// Today is the local calendar day at the moment of asking (never cached).
func Today() Date { return Date(time.Now().Format(dateLayout)) }

func (d Date) time() time.Time {
	t, _ := time.Parse(dateLayout, string(d))
	return t
}

// AddDays moves the date by n calendar days.
func (d Date) AddDays(n int) Date {
	return Date(d.time().AddDate(0, 0, n).Format(dateLayout))
}

// DaysUntil counts calendar days from d to later; negative when later is earlier.
func (d Date) DaysUntil(later Date) int {
	return int(later.time().Sub(d.time()).Hours() / 24)
}

var (
	plainNumber = regexp.MustCompile(`^\d+$`)
	intlGroups  = regexp.MustCompile(`^\d{1,3}(,\d{3})+$`)
	indiaGroups = regexp.MustCompile(`^\d{1,2}(,\d{2})*,\d{3}$`)
)

// maxHundredths keeps every later multiplication well inside int64.
const maxHundredths = int64(1e13)

// ParseHundredths reads a typed non-negative amount with at most two decimals
// into an integer count of hundredths: "12,500.50" -> 1250050, "0.55" -> 55.
// It serves money (US cents) and percentages (basis points) alike.
//
// A comma is accepted only as a well-formed thousands separator, in Indian
// (1,00,000) or international (100,000) grouping. Anything else — "1,5",
// "1,00,00", a decimal comma "80,50" — is refused and the typed text is quoted
// back, because silently dropping the comma turns 1,5 into 15.
func ParseHundredths(raw string) (int64, error) {
	typed := raw
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("no amount was typed")
	}
	whole, frac, hasDot := strings.Cut(raw, ".")
	if hasDot && (len(frac) == 0 || len(frac) > 2 || !plainNumber.MatchString(frac)) {
		return 0, fmt.Errorf("%q: write at most two digits after the decimal point", typed)
	}
	switch {
	case plainNumber.MatchString(whole):
	case intlGroups.MatchString(whole), indiaGroups.MatchString(whole):
		whole = strings.ReplaceAll(whole, ",", "")
	default:
		return 0, fmt.Errorf("%q is not a number this tool can read: use a comma only between digit groups (1,00,000 or 100,000) and a dot for decimals", typed)
	}
	if len(whole) > 15 {
		return 0, fmt.Errorf("%q is too large", typed)
	}
	units, _ := strconv.ParseInt(whole, 10, 64)
	for len(frac) < 2 {
		frac += "0"
	}
	cents, _ := strconv.ParseInt(frac, 10, 64)
	total := units*100 + cents
	if total > maxHundredths {
		return 0, fmt.Errorf("%q is too large", typed)
	}
	return total, nil
}

// FormatHundredths writes 1250050 as "12,500.50" (international grouping).
func FormatHundredths(v int64) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	whole := strconv.FormatInt(v/100, 10)
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return fmt.Sprintf("%s%s.%02d", sign, b.String(), v%100)
}

// FormatUSD writes US cents as "USD 12,500.50".
func FormatUSD(cents int64) string { return "USD " + FormatHundredths(cents) }

// NormaliseHS reduces a typed HS code to its digits: "8504.40 10", "8504-40-10"
// and "85044010" are one code. Letters or other marks are refused, so a typo
// cannot quietly match a shorter, broader rule.
func NormaliseHS(raw string) (string, error) { return normaliseDigits(raw, 4) }

// NormaliseHSPrefix is NormaliseHS for a rule, which may name a whole chapter (2 digits).
func NormaliseHSPrefix(raw string) (string, error) { return normaliseDigits(raw, 2) }

func normaliseDigits(raw string, min int) (string, error) {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.' || r == ' ' || r == '-':
		default:
			return "", fmt.Errorf("%q is not an HS code: use digits, with dots or spaces if you like", raw)
		}
	}
	if b.Len() < min || b.Len() > 12 {
		return "", fmt.Errorf("%q is not an HS code: give %d to 12 digits", raw, min)
	}
	return b.String(), nil
}
