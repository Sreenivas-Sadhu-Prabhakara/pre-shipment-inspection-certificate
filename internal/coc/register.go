package coc

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Setting is one editable figure. Value nil means "not set": nothing is
// estimated from it. ConfirmedOn is empty until the operator confirms the
// figure against their own current source; changing the value clears it.
type Setting struct {
	Key         string `json:"key"`
	Scheme      string `json:"scheme"`
	Label       string `json:"label"`
	Unit        string `json:"unit"`
	Value       *int64 `json:"value"`
	Source      string `json:"source"`
	SourceDate  string `json:"sourceDate"`
	Note        string `json:"note"`
	ConfirmedOn Date   `json:"confirmedOn"`
}

// Body statuses.
const (
	BodyListed    = "listed"
	BodyWithdrawn = "withdrawn"
)

// Body is an inspection or certification firm for a scheme.
type Body struct {
	ID        string `json:"id"`
	Scheme    string `json:"scheme"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	Source    string `json:"source"`
	CheckedOn Date   `json:"checkedOn"`
	Note      string `json:"note"`
}

// HS rule outcomes.
const (
	HSCovered = "covered"
	HSExempt  = "exempt"
)

// HSRule is the operator's own statement that a scheme covers (or exempts) an
// HS code prefix, with the test standards required and where they read it.
// The tool ships none: a code with no rule is "not in this tool's data".
type HSRule struct {
	ID        string `json:"id"`
	Scheme    string `json:"scheme"`
	Prefix    string `json:"prefix"`
	Outcome   string `json:"outcome"`
	Standards string `json:"standards"`
	PID       string `json:"pid"` // Saudi importer declaration: "yes", "no" or "" (not stated)
	Source    string `json:"source"`
	CheckedOn Date   `json:"checkedOn"`
}

// Item statuses.
const (
	StatusTodo   = "todo"
	StatusBooked = "booked"
	StatusDone   = "done"
)

// ItemState is the progress of one item on a shipment file. Done is the date
// the operator says it happened (issue date for a certificate); RecordedAt is
// when it was typed in. They are different facts and both are kept.
type ItemState struct {
	Key          string `json:"key"`
	Applies      string `json:"applies"` // "", "yes" or "no": the operator's answer for an "ask" item
	Basis        string `json:"basis"`   // why the operator says it is not needed
	Status       string `json:"status"`
	Booked       Date   `json:"booked"`
	Done         Date   `json:"done"`
	Reference    string `json:"reference"`
	Expiry       Date   `json:"expiry"`
	NoExpiry     bool   `json:"noExpiry"`      // the operator says the certificate prints no expiry
	Estimated    bool   `json:"estimated"`     // expiry worked out from a setting, not read off the paper
	EstimatedKey string `json:"estimatedKey"`  // the setting used
	EstimatedDay int64  `json:"estimatedDays"` // its value at the time (a snapshot)
	RecordedAt   string `json:"recordedAt"`
}

// Report is a test report uploaded to a shipment file. The file itself sits in
// the data folder under its SHA-256, which is checked again on every download.
type Report struct {
	ID         string `json:"id"`
	FileName   string `json:"fileName"`
	SHA256     string `json:"sha256"`
	Size       int64  `json:"size"`
	Standard   string `json:"standard"`
	Lab        string `json:"lab"`
	Number     string `json:"number"`
	ReportDate Date   `json:"reportDate"`
	RecordedAt string `json:"recordedAt"`
}

// Shipment is one consignment's file. Scheme, route and HS code are fixed when
// it is opened, because they decide which items exist; a different route is a
// new file, so no answer typed for one route lingers under another.
type Shipment struct {
	ID        string      `json:"id"`
	Ref       string      `json:"ref"`
	Scheme    string      `json:"scheme"`
	Route     string      `json:"route"`
	Origin    string      `json:"origin"`
	Product   string      `json:"product"`
	HS        string      `json:"hs"`
	FOBCents  int64       `json:"fobCents"` // US cents
	LabCents  int64       `json:"labCents"` // US cents, kept apart from the PVoC fee
	ETD       Date        `json:"etd"`
	ETA       Date        `json:"eta"`
	BodyID    string      `json:"bodyId"`
	Items     []ItemState `json:"items"`
	Reports   []Report    `json:"reports"`
	CreatedAt string      `json:"createdAt"`
}

// Item finds the state of an item on the file.
func (s *Shipment) Item(key string) *ItemState {
	for i := range s.Items {
		if s.Items[i].Key == key {
			return &s.Items[i]
		}
	}
	return nil
}

// Register is everything in the data file.
type Register struct {
	Version   int        `json:"version"`
	Settings  []Setting  `json:"settings"`
	Bodies    []Body     `json:"bodies"`
	HSRules   []HSRule   `json:"hsRules"`
	Shipments []Shipment `json:"shipments"`
}

// New is an empty register with the shipped settings and firms.
func New() *Register {
	r := &Register{Version: 1}
	r.Normalise()
	return r
}

// Normalise adds any shipped setting or firm the file does not have yet and
// fills empty lists, keeping every value the operator set.
func (r *Register) Normalise() {
	have := map[string]bool{}
	for _, s := range r.Settings {
		have[s.Key] = true
	}
	for _, s := range DefaultSettings() {
		if !have[s.Key] {
			r.Settings = append(r.Settings, s)
		}
	}
	if r.Bodies == nil {
		r.Bodies = DefaultBodies()
	}
	if r.HSRules == nil {
		r.HSRules = []HSRule{}
	}
	if r.Shipments == nil {
		r.Shipments = []Shipment{}
	}
	for i := range r.Shipments {
		if r.Shipments[i].Reports == nil {
			r.Shipments[i].Reports = []Report{}
		}
	}
	if r.Version == 0 {
		r.Version = 1
	}
}

// Setting finds a setting by key.
func (r *Register) Setting(key string) (Setting, bool) {
	for _, s := range r.Settings {
		if s.Key == key {
			return s, true
		}
	}
	return Setting{}, false
}

// SetSetting changes a figure. raw is typed text ("" clears it): a percentage
// for basis-point settings, dollars for cent settings, whole days for days.
// Confirming stamps today; any change of value without confirming clears the
// stamp. It returns the shipments whose expiries were estimated from the old
// value, so the caller can say which files still carry it.
func (r *Register) SetSetting(key, raw string, confirm bool, today Date) ([]string, error) {
	idx := -1
	for i := range r.Settings {
		if r.Settings[i].Key == key {
			idx = i
		}
	}
	if idx < 0 {
		return nil, fmt.Errorf("there is no setting %q", key)
	}
	s := &r.Settings[idx]
	var next *int64
	if strings.TrimSpace(raw) != "" {
		n, err := parseSetting(s.Unit, raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.Label, err)
		}
		next = &n
	}
	changed := (s.Value == nil) != (next == nil) || (s.Value != nil && *s.Value != *next)
	if confirm && next == nil {
		return nil, fmt.Errorf("%s: an empty figure cannot be confirmed", s.Label)
	}
	s.Value = next
	switch {
	case confirm:
		s.ConfirmedOn = today
	case changed:
		s.ConfirmedOn = ""
	}
	var stale []string
	if changed {
		for _, sh := range r.Shipments {
			for _, it := range sh.Items {
				if it.Estimated && it.EstimatedKey == key {
					stale = append(stale, shipmentName(sh))
					break
				}
			}
		}
	}
	return stale, nil
}

func parseSetting(unit, raw string) (int64, error) {
	n, err := ParseHundredths(raw)
	if err != nil {
		return 0, err
	}
	switch unit {
	case UnitDays:
		if n%100 != 0 {
			return 0, fmt.Errorf("%q: give whole days", raw)
		}
		n /= 100
		if n < 1 || n > 3660 {
			return 0, fmt.Errorf("%q: give between 1 and 3660 days", raw)
		}
	case UnitBP:
		if n > 10000 {
			return 0, fmt.Errorf("%q: a percentage above 100 is not a fee rate", raw)
		}
	}
	return n, nil
}

func shipmentName(s Shipment) string {
	if s.Ref != "" {
		return s.Ref
	}
	return s.Product + " (" + string(s.ETD) + ")"
}

// Body finds a firm.
func (r *Register) Body(id string) (Body, bool) {
	for _, b := range r.Bodies {
		if b.ID == id {
			return b, true
		}
	}
	return Body{}, false
}

// PutBody adds a firm (empty ID) or updates one. It returns the open shipments
// that name a firm being marked withdrawn.
func (r *Register) PutBody(in Body) (Body, []string, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return Body{}, nil, fmt.Errorf("give the firm's name")
	}
	if _, ok := SchemeByCode(in.Scheme); !ok {
		return Body{}, nil, fmt.Errorf("unknown scheme %q", in.Scheme)
	}
	if in.Status != BodyListed && in.Status != BodyWithdrawn {
		return Body{}, nil, fmt.Errorf("status must be listed or withdrawn")
	}
	checked, err := ParseDate(string(in.CheckedOn))
	if err != nil {
		return Body{}, nil, err
	}
	if checked == "" {
		return Body{}, nil, fmt.Errorf("give the date you last checked this firm is on the official list")
	}
	in.CheckedOn = checked
	key := matchKey(in.Name)
	for _, b := range r.Bodies {
		if b.ID != in.ID && b.Scheme == in.Scheme && matchKey(b.Name) == key {
			return Body{}, nil, fmt.Errorf("%q is already listed for this scheme as %q", in.Name, b.Name)
		}
	}
	if in.ID == "" {
		in.ID = newID()
		r.Bodies = append(r.Bodies, in)
	} else {
		found := false
		for i := range r.Bodies {
			if r.Bodies[i].ID == in.ID {
				if r.Bodies[i].Scheme != in.Scheme {
					return Body{}, nil, fmt.Errorf("a firm cannot move to another scheme: add it again under that scheme")
				}
				r.Bodies[i] = in
				found = true
			}
		}
		if !found {
			return Body{}, nil, fmt.Errorf("no such firm")
		}
	}
	var using []string
	if in.Status == BodyWithdrawn {
		for _, s := range r.Shipments {
			if s.BodyID == in.ID {
				using = append(using, shipmentName(s))
			}
		}
	}
	return in, using, nil
}

// matchKey folds case, spaces and punctuation, so "Intertek" and "INTERTEK."
// are found to be the same firm.
func matchKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// PutHSRule adds or replaces the operator's rule for a scheme and HS prefix.
func (r *Register) PutHSRule(in HSRule) (HSRule, error) {
	if _, ok := SchemeByCode(in.Scheme); !ok {
		return HSRule{}, fmt.Errorf("unknown scheme %q", in.Scheme)
	}
	prefix, err := NormaliseHSPrefix(in.Prefix)
	if err != nil {
		return HSRule{}, err
	}
	in.Prefix = prefix
	if in.Outcome != HSCovered && in.Outcome != HSExempt {
		return HSRule{}, fmt.Errorf("say whether the scheme covers or exempts this code")
	}
	if in.PID != "" && in.PID != AppliesYes && in.PID != AppliesNo {
		return HSRule{}, fmt.Errorf("importer declaration must be yes, no or not stated")
	}
	if in.PID != "" && in.Scheme != "saudi-saber" {
		return HSRule{}, fmt.Errorf("the importer declaration belongs to the Saudi scheme only")
	}
	in.Source = strings.TrimSpace(in.Source)
	if in.Source == "" {
		return HSRule{}, fmt.Errorf("say where you read this rule (a link or document), so it can be checked later")
	}
	checked, err := ParseDate(string(in.CheckedOn))
	if err != nil {
		return HSRule{}, err
	}
	if checked == "" {
		return HSRule{}, fmt.Errorf("give the date you checked this rule")
	}
	in.CheckedOn = checked
	in.Standards = strings.TrimSpace(in.Standards)
	for i, h := range r.HSRules {
		if h.Scheme == in.Scheme && h.Prefix == in.Prefix {
			in.ID = h.ID
			r.HSRules[i] = in
			return in, nil
		}
	}
	in.ID = newID()
	r.HSRules = append(r.HSRules, in)
	return in, nil
}

// RemoveHSRule deletes a rule.
func (r *Register) RemoveHSRule(id string) bool {
	for i, h := range r.HSRules {
		if h.ID == id {
			r.HSRules = append(r.HSRules[:i], r.HSRules[i+1:]...)
			return true
		}
	}
	return false
}

// HSMatch is what the operator's rules say about one code under one scheme.
type HSMatch struct {
	Code  string   `json:"code"`
	Rule  *HSRule  `json:"rule"`  // the longest matching prefix; nil = not in this tool's data
	Wider []HSRule `json:"wider"` // shorter prefixes that also match, shown beside the answer
}

// MatchHS finds the most specific rule for a normalised code.
func (r *Register) MatchHS(scheme, code string) HSMatch {
	var hits []HSRule
	for _, h := range r.HSRules {
		if h.Scheme == scheme && strings.HasPrefix(code, h.Prefix) {
			hits = append(hits, h)
		}
	}
	sort.Slice(hits, func(i, j int) bool { return len(hits[i].Prefix) > len(hits[j].Prefix) })
	m := HSMatch{Code: code, Wider: []HSRule{}}
	if len(hits) > 0 {
		m.Rule = &hits[0]
		m.Wider = hits[1:]
	}
	return m
}

// NewShipment is what opening a file takes. Money is typed text.
type NewShipment struct {
	Ref     string `json:"ref"`
	Scheme  string `json:"scheme"`
	Route   string `json:"route"`
	Origin  string `json:"origin"`
	Product string `json:"product"`
	HS      string `json:"hs"`
	FOB     string `json:"fob"`
	Lab     string `json:"lab"`
	ETD     string `json:"etd"`
	ETA     string `json:"eta"`
	BodyID  string `json:"bodyId"`
}

// AddShipment opens a file with every item of the route at "to do".
func (r *Register) AddShipment(in NewShipment, now time.Time) (Shipment, error) {
	scheme, ok := SchemeByCode(in.Scheme)
	if !ok {
		return Shipment{}, fmt.Errorf("choose a destination scheme")
	}
	route, ok := scheme.Route(in.Route)
	if !ok {
		return Shipment{}, fmt.Errorf("choose a route for %s", scheme.Name)
	}
	if in.Origin != "IN" && in.Origin != "PH" {
		return Shipment{}, fmt.Errorf("choose India or the Philippines as the exporting country")
	}
	hs, err := NormaliseHS(in.HS)
	if err != nil {
		return Shipment{}, err
	}
	s := Shipment{ID: newID(), Scheme: scheme.Code, Route: route.Code, Origin: in.Origin, HS: hs,
		Reports: []Report{}, CreatedAt: now.UTC().Format(time.RFC3339)}
	if err := r.applyEditable(&s, in.Ref, in.Product, in.FOB, in.Lab, in.ETD, in.ETA, in.BodyID); err != nil {
		return Shipment{}, err
	}
	for _, t := range route.Items {
		s.Items = append(s.Items, ItemState{Key: t.Key, Status: StatusTodo})
	}
	r.Shipments = append(r.Shipments, s)
	return s, nil
}

// EditShipment is the part of a file that may change after it is opened.
type EditShipment struct {
	ID      string `json:"id"`
	Ref     string `json:"ref"`
	Product string `json:"product"`
	FOB     string `json:"fob"`
	Lab     string `json:"lab"`
	ETD     string `json:"etd"`
	ETA     string `json:"eta"`
	BodyID  string `json:"bodyId"`
}

// UpdateShipment changes the editable details of a file.
func (r *Register) UpdateShipment(in EditShipment) (Shipment, error) {
	s := r.Shipment(in.ID)
	if s == nil {
		return Shipment{}, fmt.Errorf("no such shipment")
	}
	next := *s
	if err := r.applyEditable(&next, in.Ref, in.Product, in.FOB, in.Lab, in.ETD, in.ETA, in.BodyID); err != nil {
		return Shipment{}, err
	}
	*s = next
	return next, nil
}

func (r *Register) applyEditable(s *Shipment, ref, product, fob, lab, etd, eta, bodyID string) error {
	s.Ref, s.Product = strings.TrimSpace(ref), strings.TrimSpace(product)
	if s.Product == "" {
		return fmt.Errorf("describe the product")
	}
	var err error
	if s.FOBCents, err = ParseHundredths(fob); err != nil {
		return fmt.Errorf("FOB value: %w", err)
	}
	if s.FOBCents == 0 {
		return fmt.Errorf("FOB value: give the declared FOB value in US dollars")
	}
	s.LabCents = 0
	if strings.TrimSpace(lab) != "" {
		if s.LabCents, err = ParseHundredths(lab); err != nil {
			return fmt.Errorf("lab test cost: %w", err)
		}
	}
	if s.ETD, err = ParseDate(etd); err != nil {
		return fmt.Errorf("sailing date: %w", err)
	}
	if s.ETD == "" {
		return fmt.Errorf("give the vessel's sailing date (ETD)")
	}
	if s.ETA, err = ParseDate(eta); err != nil {
		return fmt.Errorf("arrival date: %w", err)
	}
	if s.ETA != "" && s.ETA < s.ETD {
		return fmt.Errorf("the arrival date %s is before the sailing date %s", s.ETA, s.ETD)
	}
	if bodyID != "" {
		b, ok := r.Body(bodyID)
		if !ok || b.Scheme != s.Scheme {
			return fmt.Errorf("that inspection firm is not listed for this scheme")
		}
		if b.Status == BodyWithdrawn && b.ID != s.BodyID {
			return fmt.Errorf("%s is marked withdrawn from this scheme", b.Name)
		}
	}
	s.BodyID = bodyID
	return nil
}

// Shipment finds a file.
func (r *Register) Shipment(id string) *Shipment {
	for i := range r.Shipments {
		if r.Shipments[i].ID == id {
			return &r.Shipments[i]
		}
	}
	return nil
}

// RemoveShipment deletes a file and returns the report hashes no other file uses.
func (r *Register) RemoveShipment(id string) ([]string, bool) {
	for i, s := range r.Shipments {
		if s.ID == id {
			r.Shipments = append(r.Shipments[:i], r.Shipments[i+1:]...)
			var orphans []string
			for _, rep := range s.Reports {
				if !r.hashInUse(rep.SHA256) {
					orphans = append(orphans, rep.SHA256)
				}
			}
			return orphans, true
		}
	}
	return nil, false
}

func (r *Register) hashInUse(sha string) bool {
	for _, s := range r.Shipments {
		for _, rep := range s.Reports {
			if rep.SHA256 == sha {
				return true
			}
		}
	}
	return false
}

// ItemUpdate is what the interface sends for one item.
type ItemUpdate struct {
	Shipment  string `json:"shipment"`
	Key       string `json:"key"`
	Applies   string `json:"applies"`
	Basis     string `json:"basis"`
	Status    string `json:"status"`
	Booked    string `json:"booked"`
	Done      string `json:"done"`
	Reference string `json:"reference"`
	Expiry    string `json:"expiry"`
	NoExpiry  bool   `json:"noExpiry"`
}

// SetItem records progress on one item. A completion or issue date cannot be
// after today: a certificate not yet issued is not done.
func (r *Register) SetItem(in ItemUpdate, today Date, now time.Time) (ItemState, error) {
	s := r.Shipment(in.Shipment)
	if s == nil {
		return ItemState{}, fmt.Errorf("no such shipment")
	}
	t, ok := template(*s, in.Key)
	st := s.Item(in.Key)
	if !ok || st == nil {
		return ItemState{}, fmt.Errorf("this shipment has no item %q", in.Key)
	}
	next := ItemState{Key: in.Key, RecordedAt: now.UTC().Format(time.RFC3339)}
	switch in.Applies {
	case "":
	case AppliesYes, AppliesNo:
		if t.Applies != AppliesAsk {
			return ItemState{}, fmt.Errorf("%s is always needed on this route", t.Label)
		}
		next.Applies = in.Applies
	default:
		return ItemState{}, fmt.Errorf("needed must be yes, no or not answered")
	}
	next.Basis = strings.TrimSpace(in.Basis)
	if next.Applies == AppliesNo {
		if next.Basis == "" {
			return ItemState{}, fmt.Errorf("say who told you %s is not needed for this consignment", t.Label)
		}
		*st = next
		return next, nil
	}
	if t.Kind == KindReports {
		next.Status = StatusTodo // met by the uploaded reports, not by a tick
		*st = next
		return next, nil
	}
	var err error
	switch in.Status {
	case StatusTodo:
	case StatusBooked:
		if t.Kind != KindInspection {
			return ItemState{}, fmt.Errorf("only an inspection is booked")
		}
		if next.Booked, err = ParseDate(in.Booked); err != nil {
			return ItemState{}, err
		}
		if next.Booked == "" {
			return ItemState{}, fmt.Errorf("give the date the inspection is booked for")
		}
	case StatusDone:
		if next.Done, err = ParseDate(in.Done); err != nil {
			return ItemState{}, err
		}
		if next.Done == "" {
			return ItemState{}, fmt.Errorf("give the date %s was done or issued", t.Label)
		}
		if next.Done > today {
			return ItemState{}, fmt.Errorf("%s is dated %s, after today: record it once it has happened", t.Label, next.Done)
		}
		if next.Booked, err = ParseDate(in.Booked); err != nil {
			return ItemState{}, err
		}
	default:
		return ItemState{}, fmt.Errorf("status must be to do, booked or done")
	}
	next.Status = in.Status
	next.Reference = strings.TrimSpace(in.Reference)
	if t.Kind == KindCert && next.Status == StatusDone {
		if next.Reference == "" {
			return ItemState{}, fmt.Errorf("give the certificate number printed on %s", t.Label)
		}
		if next.Expiry, err = ParseDate(in.Expiry); err != nil {
			return ItemState{}, err
		}
		if next.Expiry != "" && next.Expiry < next.Done {
			return ItemState{}, fmt.Errorf("the expiry %s is before the issue date %s", next.Expiry, next.Done)
		}
		if in.NoExpiry {
			if next.Expiry != "" {
				return ItemState{}, fmt.Errorf("give an expiry or tick that none is printed, not both")
			}
			next.NoExpiry = true
		} else if next.Expiry == "" && t.Validity != "" {
			if set, ok := r.Setting(t.Validity); ok && set.Value != nil {
				// A certificate is taken as valid through the day before issue + validity
				// (issued 1 Jan with 365 days -> valid to 31 Dec).
				next.Expiry = next.Done.AddDays(int(*set.Value) - 1)
				next.Estimated, next.EstimatedKey, next.EstimatedDay = true, t.Validity, *set.Value
			}
		}
	}
	*st = next
	return next, nil
}

func template(s Shipment, key string) (ItemTemplate, bool) {
	scheme, _ := SchemeByCode(s.Scheme)
	route, _ := scheme.Route(s.Route)
	for _, t := range route.Items {
		if t.Key == key {
			return t, true
		}
	}
	return ItemTemplate{}, false
}

// AddReport attaches an uploaded test report's details to a file.
func (r *Register) AddReport(shipmentID string, rep Report, today Date, now time.Time) (Report, error) {
	s := r.Shipment(shipmentID)
	if s == nil {
		return Report{}, fmt.Errorf("no such shipment")
	}
	rep.Standard, rep.Lab, rep.Number = strings.TrimSpace(rep.Standard), strings.TrimSpace(rep.Lab), strings.TrimSpace(rep.Number)
	if rep.Standard == "" {
		return Report{}, fmt.Errorf("name the standard the report tests against")
	}
	d, err := ParseDate(string(rep.ReportDate))
	if err != nil {
		return Report{}, err
	}
	if d == "" || d > today {
		return Report{}, fmt.Errorf("give the date printed on the report (not after today)")
	}
	rep.ReportDate = d
	rep.ID = newID()
	rep.RecordedAt = now.UTC().Format(time.RFC3339)
	s.Reports = append(s.Reports, rep)
	return rep, nil
}

// RemoveReport detaches a report; it returns the hash if no file uses it any more.
func (r *Register) RemoveReport(shipmentID, reportID string) (string, error) {
	s := r.Shipment(shipmentID)
	if s == nil {
		return "", fmt.Errorf("no such shipment")
	}
	for i, rep := range s.Reports {
		if rep.ID == reportID {
			s.Reports = append(s.Reports[:i], s.Reports[i+1:]...)
			if r.hashInUse(rep.SHA256) {
				return "", nil
			}
			return rep.SHA256, nil
		}
	}
	return "", fmt.Errorf("no such report on this shipment")
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
