package coc

import "fmt"

// Fee is an estimate of the Kenyan PVoC inspection fee for one consignment:
// rate x declared FOB value, held between the minimum and maximum. Lab tests,
// licensing and registration are outside that fee and are shown apart from it.
// It is a DRAFT whenever any figure it used is not confirmed by the operator.
type Fee struct {
	Available   bool     `json:"available"`
	Reason      string   `json:"reason,omitempty"`
	Route       string   `json:"route"`
	RateBP      int64    `json:"rateBp"`
	FOBCents    int64    `json:"fobCents"`
	RawCents    int64    `json:"rawCents"` // rate x FOB, rounded half up to the cent
	MinCents    int64    `json:"minCents"`
	MaxCents    int64    `json:"maxCents"`
	FeeCents    int64    `json:"feeCents"`
	Bound       string   `json:"bound"` // "minimum", "maximum" or ""
	LabCents    int64    `json:"labCents"`
	TotalCents  int64    `json:"totalCents"` // fee + the lab cost the operator typed
	Draft       bool     `json:"draft"`
	Unconfirmed []string `json:"unconfirmed"`
	Sources     []string `json:"sources"`
}

// PVoCFee works out the estimate. Every amount is in US cents.
func (r *Register) PVoCFee(route string, fobCents, labCents int64) Fee {
	f := Fee{Route: route, FOBCents: fobCents, LabCents: labCents, Unconfirmed: []string{}, Sources: []string{}}
	keys := []string{"kenya-pvoc.fee." + route, "kenya-pvoc.fee.min", "kenya-pvoc.fee.max"}
	vals := make([]int64, len(keys))
	for i, k := range keys {
		s, ok := r.Setting(k)
		if !ok {
			f.Reason = fmt.Sprintf("there is no fee figure for route %q", route)
			return f
		}
		if s.Value == nil {
			f.Reason = s.Label + " is empty under Reference data, so no fee can be estimated"
			return f
		}
		vals[i] = *s.Value
		if s.ConfirmedOn == "" {
			f.Unconfirmed = append(f.Unconfirmed, s.Label)
		}
		if s.Source != "" && !contains(f.Sources, s.Source) {
			f.Sources = append(f.Sources, s.Source)
		}
	}
	f.RateBP, f.MinCents, f.MaxCents = vals[0], vals[1], vals[2]
	if f.MinCents > f.MaxCents {
		f.Reason = "the fee minimum is above the maximum under Reference data"
		return f
	}
	if fobCents <= 0 {
		f.Reason = "give the declared FOB value in US dollars"
		return f
	}
	// fob <= 1e13 and rate <= 10000, so the product stays far inside int64.
	f.RawCents = (fobCents*f.RateBP + 5000) / 10000
	f.FeeCents = f.RawCents
	switch {
	case f.RawCents < f.MinCents:
		f.FeeCents, f.Bound = f.MinCents, "minimum"
	case f.RawCents > f.MaxCents:
		f.FeeCents, f.Bound = f.MaxCents, "maximum"
	}
	f.TotalCents = f.FeeCents + labCents
	f.Draft = len(f.Unconfirmed) > 0
	f.Available = true
	return f
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
