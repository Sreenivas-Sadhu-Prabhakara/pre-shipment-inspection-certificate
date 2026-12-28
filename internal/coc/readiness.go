package coc

import (
	"fmt"
	"strings"
)

// Verdict states. "ready" is earned only when every item is in place; anything
// the tool cannot judge makes the answer "unknown", never "ready".
const (
	StateReady    = "ready"
	StateNotReady = "not-ready"
	StateUnknown  = "unknown"
	StateExempt   = "exempt"
)

// Reason levels.
const (
	LevelBlock   = "block"   // stops the shipment being ready
	LevelUnknown = "unknown" // the tool cannot judge it
	LevelNote    = "note"    // worth knowing, does not change the answer
)

// Reason is one line under the verdict, naming the item it comes from.
type Reason struct {
	Level string `json:"level"`
	Item  string `json:"item"`
	Text  string `json:"text"`
}

// ItemView is an item as the file shows it.
type ItemView struct {
	Template ItemTemplate `json:"template"`
	State    ItemState    `json:"state"`
	Applies  string       `json:"applies"` // effective: yes, no or "" (unanswered)
	Level    string       `json:"level"`   // worst reason on this item, "" if none
}

// Verdict is the answer to "can this consignment sail?".
type Verdict struct {
	State      string     `json:"state"`
	Headline   string     `json:"headline"`
	CheckDates []Date     `json:"checkDates"`
	DaysToETD  int        `json:"daysToEtd"`
	Reasons    []Reason   `json:"reasons"`
	Items      []ItemView `json:"items"`
	HS         HSMatch    `json:"hs"`
}

// Readiness judges a shipment file on today's date. It reads only the file and
// the operator's own reference data, and says so.
func (r *Register) Readiness(s Shipment, today Date) Verdict {
	scheme, _ := SchemeByCode(s.Scheme)
	route, _ := scheme.Route(s.Route)
	v := Verdict{CheckDates: []Date{s.ETD}, DaysToETD: today.DaysUntil(s.ETD), Reasons: []Reason{}, Items: []ItemView{}}
	if s.ETA != "" {
		v.CheckDates = append(v.CheckDates, s.ETA)
	}
	add := func(level, item, format string, args ...any) {
		v.Reasons = append(v.Reasons, Reason{Level: level, Item: item, Text: fmt.Sprintf(format, args...)})
	}
	v.HS = r.MatchHS(s.Scheme, s.HS)
	rule := v.HS.Rule
	switch {
	case rule == nil:
		add(LevelUnknown, "", "HS code %s is not in this tool's data for %s. That is not a finding that no certificate is needed: check the scheme's product list with your firm, then add your own rule under Reference data.", s.HS, scheme.Name)
	case rule.Outcome == HSExempt:
		v.State = StateExempt
		v.Headline = fmt.Sprintf("Your own rule says HS %s is exempt from %s", rule.Prefix, scheme.Name)
		add(LevelNote, "", "This rests only on the rule you entered (source: %s, checked %s). Confirm the exemption with your inspection firm before the goods ship.", rule.Source, rule.CheckedOn)
		return v
	}

	if b, ok := r.Body(s.BodyID); s.BodyID == "" {
		add(LevelNote, "", "No inspection firm is chosen on this file.")
	} else if ok && b.Status == BodyWithdrawn {
		level := LevelBlock
		if pc := perShipmentDone(s, route); pc {
			level = LevelNote
		}
		add(level, "", "%s is marked withdrawn from %s in your reference data (checked %s). Confirm the firm can still certify this consignment.", b.Name, scheme.Name, b.CheckedOn)
	}

	states := map[string]ItemState{}
	for _, st := range s.Items {
		states[st.Key] = st
	}
	applies := map[string]string{}
	for _, t := range route.Items {
		applies[t.Key] = r.effectiveApplies(t, states[t.Key], rule, add)
	}

	for _, t := range route.Items {
		st := states[t.Key]
		before := len(v.Reasons)
		switch applies[t.Key] {
		case "":
			add(LevelUnknown, t.Key, "Answer whether %s is needed for this consignment: %s", t.Label, t.Why)
		case AppliesNo:
			add(LevelNote, t.Key, "%s marked not needed: %s", t.Label, st.Basis)
		default:
			r.judgeItem(s, t, st, rule, v.CheckDates, add)
			for _, dep := range t.After {
				ds, ok := states[dep]
				if !ok || applies[dep] != AppliesYes || st.Status != StatusDone || ds.Status != StatusDone {
					continue
				}
				dt, _ := template(s, dep)
				if st.Done < ds.Done {
					add(LevelBlock, t.Key, "%s is dated %s, before %s (%s) which it depends on. Check both dates.", t.Label, st.Done, dt.Label, ds.Done)
				}
				if ds.Expiry != "" && st.Done > ds.Expiry {
					add(LevelBlock, t.Key, "%s had expired on %s when %s was done on %s.", dt.Label, ds.Expiry, t.Label, st.Done)
				}
			}
		}
		view := ItemView{Template: t, State: st, Applies: applies[t.Key]}
		for _, reason := range v.Reasons[before:] {
			view.Level = worse(view.Level, reason.Level)
		}
		v.Items = append(v.Items, view)
	}

	blocks, unknowns := 0, 0
	for _, reason := range v.Reasons {
		switch reason.Level {
		case LevelBlock:
			blocks++
		case LevelUnknown:
			unknowns++
		}
	}
	switch {
	case blocks > 0:
		v.State = StateNotReady
		v.Headline = fmt.Sprintf("Not ready to sail: %d %s outstanding", blocks, plural(blocks, "item", "items"))
	case unknowns > 0:
		v.State = StateUnknown
		v.Headline = fmt.Sprintf("Cannot say yet: %d %s open", unknowns, plural(unknowns, "question", "questions"))
	default:
		v.State = StateReady
		v.Headline = "Every item on this file is in place for sailing on " + string(s.ETD)
	}
	if v.State != StateReady {
		margin, _ := r.Setting("plan.margin")
		switch {
		case v.DaysToETD < 0:
			v.Headline += fmt.Sprintf(" — the sailing date passed %d %s ago", -v.DaysToETD, plural(-v.DaysToETD, "day", "days"))
		case margin.Value != nil && int64(v.DaysToETD) <= *margin.Value:
			v.Headline += fmt.Sprintf(" — sailing in %d %s", v.DaysToETD, plural(v.DaysToETD, "day", "days"))
		}
	}
	return v
}

// effectiveApplies settles whether an item is needed: shipped as needed, or the
// operator's answer, or (for the Saudi declaration) the operator's HS rule.
func (r *Register) effectiveApplies(t ItemTemplate, st ItemState, rule *HSRule, add func(string, string, string, ...any)) string {
	if t.Applies == AppliesYes {
		return AppliesYes
	}
	if t.Key == "pid" && rule != nil && rule.PID != "" {
		if st.Applies != "" && st.Applies != rule.PID {
			add(LevelBlock, t.Key, "Your HS rule says the importer declaration is %s for this code, but this file says %s. Settle which is right.", needWord(rule.PID), needWord(st.Applies))
			return AppliesYes
		}
		return rule.PID
	}
	return st.Applies
}

func needWord(a string) string {
	if a == AppliesYes {
		return "needed"
	}
	return "not needed"
}

func (r *Register) judgeItem(s Shipment, t ItemTemplate, st ItemState, rule *HSRule, checks []Date, add func(string, string, string, ...any)) {
	etd := s.ETD
	switch t.Kind {
	case KindReports:
		r.judgeReports(s, t, rule, add)
	case KindStep:
		if st.Status != StatusDone {
			add(LevelBlock, t.Key, "%s is not done yet.", t.Label)
		}
	case KindInspection:
		switch {
		case st.Status == StatusTodo || st.Status == "":
			add(LevelBlock, t.Key, "%s is not booked.", t.Label)
		case st.Status == StatusBooked && st.Booked > etd:
			add(LevelBlock, t.Key, "%s is booked for %s, after the sailing date %s.", t.Label, st.Booked, etd)
		case st.Status == StatusBooked:
			add(LevelBlock, t.Key, "%s is booked for %s but not done yet.", t.Label, st.Booked)
		case st.Done > etd:
			add(LevelBlock, t.Key, "%s was done on %s, after the sailing date %s.", t.Label, st.Done, etd)
		}
	case KindCert:
		if st.Status != StatusDone {
			add(LevelBlock, t.Key, "%s is not issued yet.", t.Label)
			return
		}
		if t.PerShipment && st.Done > etd {
			add(LevelBlock, t.Key, "%s is dated %s, after the sailing date %s: it must be issued before the goods ship.", t.Label, st.Done, etd)
		}
		if t.PerShipment {
			if other := r.sameCertificateElsewhere(s, t.Key, st.Reference); other != "" {
				add(LevelBlock, t.Key, "%s number %s is also recorded on the file %s. It covers one consignment only: check which file it belongs to.", t.Label, st.Reference, other)
			}
		}
		switch {
		case st.NoExpiry:
			add(LevelNote, t.Key, "You recorded that %s prints no expiry date.", t.Label)
			return
		case st.Expiry == "":
			add(LevelUnknown, t.Key, "%s has no expiry recorded: type the date printed on it, or tick that it prints none.", t.Label)
			return
		case st.Estimated:
			cur, _ := r.Setting(st.EstimatedKey)
			if cur.Value == nil || *cur.Value != st.EstimatedDay {
				add(LevelUnknown, t.Key, "%s expiry %s was estimated from %d days, but the setting is now %s. Type the printed expiry.", t.Label, st.Expiry, st.EstimatedDay, describeDays(cur.Value))
				return
			}
			if cur.ConfirmedOn == "" {
				add(LevelUnknown, t.Key, "%s expiry %s is estimated from an unconfirmed figure (%d days). Type the printed expiry, or confirm the figure under Reference data.", t.Label, st.Expiry, st.EstimatedDay)
			}
		}
		for i, d := range checks {
			if st.Expiry < d {
				what := "sailing"
				if i == 1 {
					what = "arrival"
				}
				add(LevelBlock, t.Key, "%s expires %s, before %s on %s.", t.Label, st.Expiry, what, d)
				break
			}
		}
	}
}

func describeDays(v *int64) string {
	if v == nil {
		return "empty"
	}
	return fmt.Sprintf("%d days", *v)
}

func (r *Register) judgeReports(s Shipment, t ItemTemplate, rule *HSRule, add func(string, string, string, ...any)) {
	if len(s.Reports) == 0 {
		add(LevelBlock, t.Key, "No test report is uploaded to this file.")
		return
	}
	usable := s.Reports
	if limit, _ := r.Setting(s.Scheme + ".report.maxage"); limit.Value == nil {
		add(LevelNote, t.Key, "Report age is not checked: no limit is set for this scheme under Reference data.")
	} else {
		usable = nil
		for _, rep := range s.Reports {
			if age := rep.ReportDate.DaysUntil(s.ETD); int64(age) > *limit.Value {
				add(LevelBlock, t.Key, "Report %q (%s, dated %s) will be %d days old at sailing; your limit is %d.", rep.Standard, rep.FileName, rep.ReportDate, age, *limit.Value)
			} else {
				usable = append(usable, rep)
			}
		}
	}
	if rule == nil || rule.Standards == "" {
		return
	}
	for _, std := range strings.FieldsFunc(rule.Standards, func(c rune) bool { return c == ';' || c == '\n' }) {
		want := standardTokens(std)
		if len(want) == 0 {
			continue
		}
		found := false
		for _, rep := range usable {
			if namesStandard(standardTokens(rep.Standard), want) {
				found = true
			}
		}
		if !found {
			add(LevelBlock, t.Key, "Your HS rule lists %q, and no usable uploaded report names it.", strings.TrimSpace(std))
		}
	}
}

// standardTokens splits a standard's name into lower-case runs of letters and
// runs of digits: "KS IEC60335-2-1:2010" -> ks iec 60335 2 1 2010.
func standardTokens(s string) []string {
	var out []string
	var cur strings.Builder
	kind := 0 // 1 letter, 2 digit
	for _, r := range strings.ToLower(s) {
		k := 0
		switch {
		case r >= 'a' && r <= 'z':
			k = 1
		case r >= '0' && r <= '9':
			k = 2
		}
		if k != kind && cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
		if k != 0 {
			cur.WriteRune(r)
		}
		kind = k
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// namesStandard says whether a report's standard contains want as whole
// tokens, so "IEC 60335-2-1" is met by "IEC 60335-2-1:2010" but not by
// "IEC 60335-2-14", and "KS 1515" not by "KS 15150".
func namesStandard(report, want []string) bool {
	for i := 0; i+len(want) <= len(report); i++ {
		match := true
		for j := range want {
			if report[i+j] != want[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

// sameCertificateElsewhere names another file of the same scheme that records
// the same per-consignment certificate number (typed with any case or punctuation).
func (r *Register) sameCertificateElsewhere(s Shipment, key, reference string) string {
	want := matchKey(reference)
	if want == "" {
		return ""
	}
	for _, other := range r.Shipments {
		if other.ID == s.ID || other.Scheme != s.Scheme {
			continue
		}
		if st := other.Item(key); st != nil && st.Status == StatusDone && matchKey(st.Reference) == want {
			return shipmentName(other)
		}
	}
	return ""
}

func perShipmentDone(s Shipment, route Route) bool {
	for _, t := range route.Items {
		if t.PerShipment {
			if st := s.Item(t.Key); st != nil && st.Status == StatusDone {
				return true
			}
		}
	}
	return false
}

func worse(a, b string) string {
	rank := map[string]int{"": 0, LevelNote: 1, LevelUnknown: 2, LevelBlock: 3}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
