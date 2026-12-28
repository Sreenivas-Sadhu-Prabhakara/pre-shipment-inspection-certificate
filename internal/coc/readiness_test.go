package coc

import (
	"strings"
	"testing"
	"time"
)

var (
	today = Date("2026-12-29")
	now   = time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
)

func mustShip(t *testing.T, r *Register, in NewShipment) *Shipment {
	t.Helper()
	s, err := r.AddShipment(in, now)
	if err != nil {
		t.Fatalf("AddShipment: %v", err)
	}
	return r.Shipment(s.ID)
}

func mustItem(t *testing.T, r *Register, in ItemUpdate) {
	t.Helper()
	if _, err := r.SetItem(in, today, now); err != nil {
		t.Fatalf("SetItem %s: %v", in.Key, err)
	}
}

func mustRule(t *testing.T, r *Register, in HSRule) {
	t.Helper()
	if in.Source == "" {
		in.Source = "firm's product list, page 4"
	}
	if in.CheckedOn == "" {
		in.CheckedOn = today
	}
	if _, err := r.PutHSRule(in); err != nil {
		t.Fatalf("PutHSRule: %v", err)
	}
}

func addReport(t *testing.T, r *Register, id, standard string, dated Date) {
	t.Helper()
	if _, err := r.AddReport(id, Report{FileName: "r.pdf", SHA256: "ab", Standard: standard, ReportDate: dated}, today, now); err != nil {
		t.Fatalf("AddReport: %v", err)
	}
}

func reasonsText(v Verdict) string {
	var b strings.Builder
	for _, r := range v.Reasons {
		b.WriteString(r.Level + ": " + r.Text + "\n")
	}
	return b.String()
}

// kenyaA is a Route A file with every item complete and an expiry well past
// arrival: the one state that may read "ready".
func kenyaA(t *testing.T) (*Register, *Shipment) {
	r := New()
	mustRule(t, r, HSRule{Scheme: "kenya-pvoc", Prefix: "8504", Outcome: HSCovered})
	s := mustShip(t, r, NewShipment{Scheme: "kenya-pvoc", Route: "A", Origin: "IN", Product: "Transformers", HS: "8504.40", FOB: "48,000", ETD: "2027-01-10", ETA: "2027-01-30", BodyID: "kenya-sgs"})
	addReport(t, r, s.ID, "KS IEC 60076", "2026-12-01")
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "application", Status: StatusDone, Done: "2026-12-10"})
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "inspection", Status: StatusDone, Booked: "2026-12-20", Done: "2026-12-20"})
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "coc", Status: StatusDone, Done: "2026-12-22", Reference: "COC-1", Expiry: "2027-06-22"})
	return r, s
}

func TestCompleteFileIsReady(t *testing.T) {
	r, s := kenyaA(t)
	v := r.Readiness(*s, today)
	if v.State != StateReady {
		t.Fatalf("want ready, got %s\n%s", v.State, reasonsText(v))
	}
	if v.DaysToETD != 12 {
		t.Fatalf("days to sailing = %d, want 12", v.DaysToETD)
	}
}

// Failure mode 1: a code or destination missing from the data reads as "nothing needed".
func TestHSCodeNotInDataIsUnknownNeverClear(t *testing.T) {
	r := New()
	s := mustShip(t, r, NewShipment{Scheme: "kenya-pvoc", Route: "A", Origin: "IN", Product: "Rice", HS: "1006", FOB: "10000", ETD: "2027-01-10"})
	v := r.Readiness(*s, today)
	if v.State == StateReady || v.State == StateExempt || v.HS.Rule != nil {
		t.Fatalf("a code with no rule must never read clear, got %s", v.State)
	}
	if !strings.Contains(reasonsText(v), "not in this tool's data") {
		t.Fatalf("the reason must say the code is not in the data:\n%s", reasonsText(v))
	}
	// Even with every item complete, an unknown code holds the answer at "unknown".
	r2, s2 := kenyaA(t)
	r2.HSRules = nil
	if v := r2.Readiness(*s2, today); v.State != StateUnknown {
		t.Fatalf("complete file but code not in data: want unknown, got %s", v.State)
	}
}

func TestExemptionShowsTheOperatorsRuleAndSource(t *testing.T) {
	r := New()
	mustRule(t, r, HSRule{Scheme: "nigeria-soncap", Prefix: "30", Outcome: HSExempt, Source: "SON exemption list 2026"})
	s := mustShip(t, r, NewShipment{Scheme: "nigeria-soncap", Route: "PC-UNREG", Origin: "IN", Product: "Tablets", HS: "3004.90", FOB: "5000", ETD: "2027-01-10"})
	v := r.Readiness(*s, today)
	if v.State != StateExempt || !strings.Contains(reasonsText(v), "SON exemption list 2026") {
		t.Fatalf("exempt verdict must cite the operator's rule: %s\n%s", v.State, reasonsText(v))
	}
}

func TestLongestPrefixWinsAndWiderRulesAreShown(t *testing.T) {
	r := New()
	mustRule(t, r, HSRule{Scheme: "kenya-pvoc", Prefix: "85", Outcome: HSCovered})
	mustRule(t, r, HSRule{Scheme: "kenya-pvoc", Prefix: "8504.40", Outcome: HSExempt})
	m := r.MatchHS("kenya-pvoc", "85044010")
	if m.Rule == nil || m.Rule.Prefix != "850440" || len(m.Wider) != 1 || m.Wider[0].Prefix != "85" {
		t.Fatalf("got %+v", m)
	}
	if m := r.MatchHS("nigeria-soncap", "85044010"); m.Rule != nil {
		t.Fatal("a Kenya rule must not answer for Nigeria")
	}
	// Re-entering the same prefix typed another way replaces, not duplicates.
	mustRule(t, r, HSRule{Scheme: "kenya-pvoc", Prefix: "8504 40", Outcome: HSCovered})
	if len(r.HSRules) != 2 {
		t.Fatalf("same prefix typed two ways made %d rules", len(r.HSRules))
	}
}

func TestHSRuleNeedsASource(t *testing.T) {
	r := New()
	if _, err := r.PutHSRule(HSRule{Scheme: "kenya-pvoc", Prefix: "85", Outcome: HSCovered, CheckedOn: today}); err == nil {
		t.Fatal("a rule with no source was accepted")
	}
}

// Failure mode 2: "ready" when something is missing, late or out of date.
func TestEachGapBlocksReady(t *testing.T) {
	cases := []struct {
		name string
		edit func(r *Register, s *Shipment)
		want string
	}{
		{"application not done", func(r *Register, s *Shipment) {
			*s.Item("application") = ItemState{Key: "application", Status: StatusTodo}
		}, "not done"},
		{"inspection booked after sailing", func(r *Register, s *Shipment) {
			*s.Item("inspection") = ItemState{Key: "inspection", Status: StatusBooked, Booked: "2027-01-12"}
		}, "after the sailing date"},
		{"inspection booked, not done", func(r *Register, s *Shipment) {
			*s.Item("inspection") = ItemState{Key: "inspection", Status: StatusBooked, Booked: "2027-01-05"}
		}, "not done yet"},
		{"certificate expires before arrival", func(r *Register, s *Shipment) { s.Item("coc").Expiry = "2027-01-20" }, "before arrival"},
		{"certificate expires before sailing", func(r *Register, s *Shipment) { s.Item("coc").Expiry = "2027-01-05" }, "before sailing"},
		{"certificate dated after sailing", func(r *Register, s *Shipment) { s.ETD = "2026-12-21"; s.ETA = "" }, "after the sailing date"},
		{"certificate dated before the inspection", func(r *Register, s *Shipment) { s.Item("coc").Done = "2026-12-19" }, "before Physical inspection"},
		{"no test report", func(r *Register, s *Shipment) { s.Reports = nil }, "No test report"},
		{"report for another standard", func(r *Register, s *Shipment) {
			r.HSRules[0].Standards = "KS IEC 60076; KS 2345"
		}, "KS 2345"},
		{"withdrawn firm", func(r *Register, s *Shipment) {
			r.Bodies = append(r.Bodies, Body{ID: "gone", Scheme: "kenya-pvoc", Name: "Old Firm", Status: BodyWithdrawn, CheckedOn: today})
			s.BodyID = "gone"
			*s.Item("coc") = ItemState{Key: "coc", Status: StatusTodo}
		}, "withdrawn"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, s := kenyaA(t)
			c.edit(r, s)
			v := r.Readiness(*s, today)
			if v.State != StateNotReady || !strings.Contains(reasonsText(v), c.want) {
				t.Fatalf("want not-ready mentioning %q, got %s\n%s", c.want, v.State, reasonsText(v))
			}
		})
	}
}

func TestStandardsMatchIgnoresSpacingAndCase(t *testing.T) {
	r, s := kenyaA(t)
	r.HSRules[0].Standards = "ks iec60076"
	if v := r.Readiness(*s, today); v.State != StateReady {
		t.Fatalf("standard typed differently should still match:\n%s", reasonsText(v))
	}
}

func TestUnansweredAskItemIsUnknownAndNoNeedsABasis(t *testing.T) {
	r := New()
	mustRule(t, r, HSRule{Scheme: "kenya-pvoc", Prefix: "8504", Outcome: HSCovered})
	s := mustShip(t, r, NewShipment{Scheme: "kenya-pvoc", Route: "B", Origin: "PH", Product: "Transformers", HS: "850440", FOB: "1000", ETD: "2027-01-10"})
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "registration", Status: StatusDone, Done: "2026-06-01", Reference: "REG-9", Expiry: "2027-05-31"})
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "application", Status: StatusDone, Done: "2026-12-10"})
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "coc", Status: StatusDone, Done: "2026-12-22", Reference: "COC-2", Expiry: "2027-06-01"})
	v := r.Readiness(*s, today)
	if v.State != StateUnknown {
		t.Fatalf("unanswered inspection/report questions: want unknown, got %s\n%s", v.State, reasonsText(v))
	}
	if _, err := r.SetItem(ItemUpdate{Shipment: s.ID, Key: "inspection", Applies: AppliesNo}, today, now); err == nil {
		t.Fatal("'not needed' with no basis was accepted")
	}
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "inspection", Applies: AppliesNo, Basis: "SGS email 20 Dec: not selected"})
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "reports", Applies: AppliesNo, Basis: "covered by registration"})
	if v := r.Readiness(*s, today); v.State != StateReady {
		t.Fatalf("after answering: want ready, got %s\n%s", v.State, reasonsText(v))
	}
	// A route-A inspection can never be waved away.
	ra, a := kenyaA(t)
	if _, err := ra.SetItem(ItemUpdate{Shipment: a.ID, Key: "inspection", Applies: AppliesNo, Basis: "x"}, today, now); err == nil {
		t.Fatal("a mandatory item was marked not needed")
	}
}

func TestFutureIssueDateRefused(t *testing.T) {
	r, s := kenyaA(t)
	if _, err := r.SetItem(ItemUpdate{Shipment: s.ID, Key: "coc", Status: StatusDone, Done: "2027-01-02", Reference: "X", Expiry: "2027-06-01"}, today, now); err == nil {
		t.Fatal("a certificate dated after today was recorded as issued")
	}
	if _, err := r.SetItem(ItemUpdate{Shipment: s.ID, Key: "coc", Status: StatusDone, Done: "2026-12-22", Expiry: "2027-06-01"}, today, now); err == nil {
		t.Fatal("a certificate with no number was recorded as issued")
	}
}

func TestNigeriaNeedsSingleWindowActivation(t *testing.T) {
	r := New()
	mustRule(t, r, HSRule{Scheme: "nigeria-soncap", Prefix: "7308", Outcome: HSCovered})
	s := mustShip(t, r, NewShipment{Scheme: "nigeria-soncap", Route: "PC-UNREG", Origin: "IN", Product: "Steel frames", HS: "7308.90", FOB: "20000", ETD: "2027-01-15"})
	addReport(t, r, s.ID, "NIS 1", "2026-11-01")
	for _, u := range []ItemUpdate{
		{Key: "nsw", Status: StatusDone, Done: "2026-11-10"},
		{Key: "pc", Status: StatusDone, Done: "2026-11-20", Reference: "PC-1", Expiry: "2027-05-19"},
		{Key: "pc-nsw", Status: StatusDone, Done: "2026-11-21"},
		{Key: "inspection", Status: StatusDone, Done: "2026-12-15"},
		{Key: "sc", Status: StatusDone, Done: "2026-12-20", Reference: "SC-1", NoExpiry: true},
	} {
		u.Shipment = s.ID
		mustItem(t, r, u)
	}
	v := r.Readiness(*s, today)
	if v.State != StateNotReady || !strings.Contains(reasonsText(v), "SONCAP Certificate activated on the National Single Window is not done") {
		t.Fatalf("a SONCAP certificate not activated on the Single Window must block:\n%s", reasonsText(v))
	}
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "sc-nsw", Status: StatusDone, Done: "2026-12-21"})
	if v := r.Readiness(*s, today); v.State != StateReady {
		t.Fatalf("want ready, got %s\n%s", v.State, reasonsText(v))
	}
	// Activation recorded before the certificate it activates is a typing error.
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "sc-nsw", Status: StatusDone, Done: "2026-12-19"})
	if v := r.Readiness(*s, today); v.State != StateNotReady {
		t.Fatalf("activation dated before issue: want not-ready\n%s", reasonsText(v))
	}
}

func saudiFile(t *testing.T, pid string) (*Register, *Shipment) {
	r := New()
	mustRule(t, r, HSRule{Scheme: "saudi-saber", Prefix: "8418", Outcome: HSCovered, PID: pid})
	s := mustShip(t, r, NewShipment{Scheme: "saudi-saber", Route: "SABER", Origin: "PH", Product: "Freezers", HS: "8418.30", FOB: "30000", ETD: "2027-01-12"})
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "pcoc", Status: StatusDone, Done: "2026-06-01", Reference: "P-1", Expiry: "2027-05-31"})
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "reports", Applies: AppliesNo, Basis: "PCoC covers testing"})
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "inspection", Applies: AppliesNo, Basis: "firm: document review only"})
	return r, s
}

func TestSaudiDeclarationMustBeValidWhenShipmentCertificateIssued(t *testing.T) {
	r, s := saudiFile(t, AppliesYes)
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "pid", Status: StatusDone, Done: "2026-10-01", Reference: "PID-1", Expiry: "2026-11-29"})
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "scoc", Status: StatusDone, Done: "2026-12-20", Reference: "S-1", Expiry: "2027-03-20"})
	v := r.Readiness(*s, today)
	if v.State != StateNotReady || !strings.Contains(reasonsText(v), "had expired on 2026-11-29") {
		t.Fatalf("an expired declaration at shipment-certificate issue must block:\n%s", reasonsText(v))
	}
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "pid", Status: StatusDone, Done: "2026-12-01", Reference: "PID-2", Expiry: "2027-01-29"})
	if v := r.Readiness(*s, today); v.State != StateReady {
		t.Fatalf("want ready:\n%s", reasonsText(v))
	}
}

func TestSaudiDeclarationFollowsHSRuleAndFlagsContradiction(t *testing.T) {
	r, s := saudiFile(t, AppliesYes)
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "pid", Applies: AppliesNo, Basis: "importer said so"})
	v := r.Readiness(*s, today)
	if !strings.Contains(reasonsText(v), "Settle which is right") || v.State != StateNotReady {
		t.Fatalf("contradiction must block:\n%s", reasonsText(v))
	}
	r2, s2 := saudiFile(t, "")
	mustItem(t, r2, ItemUpdate{Shipment: s2.ID, Key: "scoc", Status: StatusDone, Done: "2026-12-20", Reference: "S-1", Expiry: "2027-03-20"})
	if v := r2.Readiness(*s2, today); v.State != StateUnknown {
		t.Fatalf("declaration not stated anywhere: want unknown, got %s\n%s", v.State, reasonsText(v))
	}
}

// Failure mode 4: an expiry estimated from an unconfirmed, or since-changed, figure.
func TestEstimatedExpiryFromUnconfirmedOrChangedFigureIsNotReady(t *testing.T) {
	r, s := saudiFile(t, AppliesNo)
	// No printed expiry: estimated from the shipped 60-day PID figure is moot here (not needed);
	// the shipment certificate has no shipped validity at all.
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "scoc", Status: StatusDone, Done: "2026-12-20", Reference: "S-1"})
	if v := r.Readiness(*s, today); v.State != StateUnknown || !strings.Contains(reasonsText(v), "no expiry recorded") {
		t.Fatalf("no expiry and no figure: want unknown\n%s", reasonsText(v))
	}
	if _, err := r.SetSetting("saudi-saber.scoc.validity", "90", false, today); err != nil {
		t.Fatal(err)
	}
	mustItem(t, r, ItemUpdate{Shipment: s.ID, Key: "scoc", Status: StatusDone, Done: "2026-12-20", Reference: "S-1"})
	st := s.Item("scoc")
	if !st.Estimated || st.Expiry != "2027-03-19" || st.EstimatedDay != 90 {
		t.Fatalf("estimate: %+v", st)
	}
	if v := r.Readiness(*s, today); v.State != StateUnknown || !strings.Contains(reasonsText(v), "unconfirmed") {
		t.Fatalf("estimated from an unconfirmed figure: want unknown\n%s", reasonsText(v))
	}
	if _, err := r.SetSetting("saudi-saber.scoc.validity", "90", true, today); err != nil {
		t.Fatal(err)
	}
	if v := r.Readiness(*s, today); v.State != StateReady {
		t.Fatalf("figure confirmed: want ready\n%s", reasonsText(v))
	}
	stale, err := r.SetSetting("saudi-saber.scoc.validity", "30", false, today)
	if err != nil || len(stale) != 1 {
		t.Fatalf("changing the figure must name the file still carrying the old estimate, got %v %v", stale, err)
	}
	if v := r.Readiness(*s, today); v.State != StateUnknown || !strings.Contains(reasonsText(v), "the setting is now 30 days") {
		t.Fatalf("estimate from an old figure must not read ready\n%s", reasonsText(v))
	}
}

func TestChangingAFigureClearsItsConfirmation(t *testing.T) {
	r := New()
	if _, err := r.SetSetting("kenya-pvoc.fee.A", "0.6", true, today); err != nil {
		t.Fatal(err)
	}
	if s, _ := r.Setting("kenya-pvoc.fee.A"); s.ConfirmedOn != today || *s.Value != 60 {
		t.Fatalf("%+v", s)
	}
	if _, err := r.SetSetting("kenya-pvoc.fee.A", "0.65", false, today); err != nil {
		t.Fatal(err)
	}
	if s, _ := r.Setting("kenya-pvoc.fee.A"); s.ConfirmedOn != "" || *s.Value != 65 {
		t.Fatalf("a changed figure kept its confirmation: %+v", s)
	}
	if _, err := r.SetSetting("kenya-pvoc.fee.A", "", true, today); err == nil {
		t.Fatal("an empty figure was confirmed")
	}
	if _, err := r.SetSetting("saudi-saber.pid.validity", "60.5", false, today); err == nil {
		t.Fatal("half a day accepted")
	}
}

// Failure mode 5: a stale test report counts.
func TestReportOlderThanLimitBlocks(t *testing.T) {
	r, s := kenyaA(t)
	if _, err := r.SetSetting("kenya-pvoc.report.maxage", "30", true, today); err != nil {
		t.Fatal(err)
	}
	v := r.Readiness(*s, today) // report dated 2026-12-01, sailing 2027-01-10: 40 days
	if v.State != StateNotReady || !strings.Contains(reasonsText(v), "40 days old at sailing") {
		t.Fatalf("old report must block:\n%s", reasonsText(v))
	}
	r.Settings[indexOf(r, "kenya-pvoc.report.maxage")].Value = v64(40)
	if v := r.Readiness(*s, today); v.State != StateReady {
		t.Fatalf("40 days old with a 40-day limit is inside it:\n%s", reasonsText(v))
	}
}

func TestReportAgeUncheckedIsSaid(t *testing.T) {
	r, s := kenyaA(t)
	if v := r.Readiness(*s, today); !strings.Contains(reasonsText(v), "Report age is not checked") {
		t.Fatal("an unset report-age limit must be said out loud")
	}
}

func TestSailingSoonAndPassedAreInTheHeadline(t *testing.T) {
	r, s := kenyaA(t)
	*s.Item("application") = ItemState{Key: "application", Status: StatusTodo}
	if v := r.Readiness(*s, today); !strings.Contains(v.Headline, "sailing in 12 days") {
		t.Fatalf("headline %q", v.Headline)
	}
	if v := r.Readiness(*s, "2027-01-13"); !strings.Contains(v.Headline, "passed 3 days ago") {
		t.Fatalf("headline %q", v.Headline)
	}
}

func TestShipmentValidation(t *testing.T) {
	r := New()
	base := NewShipment{Scheme: "kenya-pvoc", Route: "A", Origin: "IN", Product: "x", HS: "8504", FOB: "1000", ETD: "2027-01-10"}
	bad := []func(*NewShipment){
		func(n *NewShipment) { n.Scheme = "ghana" },
		func(n *NewShipment) { n.Route = "PC-UNREG" },
		func(n *NewShipment) { n.Origin = "CN" },
		func(n *NewShipment) { n.FOB = "1,5" },
		func(n *NewShipment) { n.FOB = "0" },
		func(n *NewShipment) { n.ETD = "" },
		func(n *NewShipment) { n.ETA = "2027-01-01" },
		func(n *NewShipment) { n.BodyID = "nigeria-intertek" },
		func(n *NewShipment) { n.Scheme, n.Route, n.BodyID = "nigeria-soncap", "PC-UNREG", "nigeria-bv" },
	}
	for i, f := range bad {
		in := base
		f(&in)
		if _, err := r.AddShipment(in, now); err == nil {
			t.Errorf("case %d: bad shipment accepted: %+v", i, in)
		}
	}
	if len(r.Shipments) != 0 {
		t.Fatal("a refused shipment was kept")
	}
}

func TestFirmLookAlikeRefusedAndWithdrawalNamesFiles(t *testing.T) {
	r, s := kenyaA(t)
	s.Ref = "PO-77"
	if _, _, err := r.PutBody(Body{Scheme: "kenya-pvoc", Name: "S.G.S", Status: BodyListed, CheckedOn: today}); err == nil {
		t.Fatal("'S.G.S' was added beside 'SGS'")
	}
	b, _ := r.Body("kenya-sgs")
	b.Status = BodyWithdrawn
	_, using, err := r.PutBody(b)
	if err != nil || len(using) != 1 || using[0] != "PO-77" {
		t.Fatalf("withdrawing a firm must name the files using it: %v %v", using, err)
	}
}

func indexOf(r *Register, key string) int {
	for i, s := range r.Settings {
		if s.Key == key {
			return i
		}
	}
	return -1
}

func v64(n int64) *int64 { return &n }

// Review: a report for another part of a standard must not meet the rule.
func TestStandardMustMatchWholeNumbers(t *testing.T) {
	cases := []struct {
		rule, report string
		ready        bool
	}{
		{"IEC 60076-1", "IEC 60076-11", false},
		{"IEC 60076-1", "IEC 60076-1:2011", true},
		{"IEC 60076-1", "KS IEC60076-1", true},
		{"KS 1515", "KS 15150", false},
		{"KS 1515", "ks-1515 (2019)", true},
	}
	for _, c := range cases {
		r, s := kenyaA(t)
		r.HSRules[0].Standards = c.rule
		s.Reports[0].Standard = c.report
		v := r.Readiness(*s, today)
		if (v.State == StateReady) != c.ready {
			t.Errorf("rule %q, report %q: got %s, want ready=%v\n%s", c.rule, c.report, v.State, c.ready, reasonsText(v))
		}
	}
}

// Review: a per-consignment certificate recorded on two files blocks both.
func TestPerConsignmentCertificateOnTwoFilesBlocks(t *testing.T) {
	r, s := kenyaA(t)
	s2 := mustShip(t, r, NewShipment{Scheme: "kenya-pvoc", Route: "A", Origin: "IN", Ref: "PO-2", Product: "Transformers", HS: "8504.40", FOB: "48,000", ETD: "2027-01-10", BodyID: "kenya-sgs"})
	addReport(t, r, s2.ID, "KS IEC 60076", "2026-12-01")
	mustItem(t, r, ItemUpdate{Shipment: s2.ID, Key: "application", Status: StatusDone, Done: "2026-12-10"})
	mustItem(t, r, ItemUpdate{Shipment: s2.ID, Key: "inspection", Status: StatusDone, Done: "2026-12-20"})
	mustItem(t, r, ItemUpdate{Shipment: s2.ID, Key: "coc", Status: StatusDone, Done: "2026-12-22", Reference: "coc 1", Expiry: "2027-06-22"})
	s = r.Shipment(s.ID)
	for _, sh := range []*Shipment{s, r.Shipment(s2.ID)} {
		v := r.Readiness(*sh, today)
		if v.State != StateNotReady || !strings.Contains(reasonsText(v), "also recorded on the file") {
			t.Fatalf("%s: want not-ready naming the other file, got %s\n%s", sh.Product, v.State, reasonsText(v))
		}
	}
	mustItem(t, r, ItemUpdate{Shipment: s2.ID, Key: "coc", Status: StatusDone, Done: "2026-12-22", Reference: "COC-2", Expiry: "2027-06-22"})
	if v := r.Readiness(*r.Shipment(s.ID), today); v.State != StateReady {
		t.Fatalf("distinct numbers should be ready:\n%s", reasonsText(v))
	}
}
