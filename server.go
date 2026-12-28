package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/pre-shipment-inspection-certificate/internal/coc"
)

// maxBodyBytes caps every JSON request body.
const maxBodyBytes = 1 << 20

// Server wires the local interface and the JSON API over one Store. Everything
// is same-origin on the loopback address; nothing is fetched from anywhere.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: time.Now}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/lookup", s.handleLookup)
	s.mux.HandleFunc("GET /api/shipment", s.handleShipment)
	s.mux.HandleFunc("POST /api/shipment", s.handleAddShipment)
	s.mux.HandleFunc("PUT /api/shipment", s.handleEditShipment)
	s.mux.HandleFunc("DELETE /api/shipment", s.handleDeleteShipment)
	s.mux.HandleFunc("PUT /api/item", s.handleItem)
	s.mux.HandleFunc("POST /api/report", s.handleUpload)
	s.mux.HandleFunc("GET /api/report", s.handleDownload)
	s.mux.HandleFunc("DELETE /api/report", s.handleDeleteReport)
	s.mux.HandleFunc("PUT /api/setting", s.handleSetting)
	s.mux.HandleFunc("PUT /api/body", s.handleBody)
	s.mux.HandleFunc("PUT /api/hsrule", s.handleHSRule)
	s.mux.HandleFunc("DELETE /api/hsrule", s.handleDeleteHSRule)
}

func (s *Server) today() coc.Date { return coc.Date(s.now().Format("2006-01-02")) }

// ---------- reads ----------

type summary struct {
	ID        string   `json:"id"`
	Ref       string   `json:"ref"`
	Scheme    string   `json:"scheme"`
	Route     string   `json:"route"`
	Product   string   `json:"product"`
	HS        string   `json:"hs"`
	ETD       coc.Date `json:"etd"`
	DaysToETD int      `json:"daysToEtd"`
	State     string   `json:"state"`
	Headline  string   `json:"headline"`
}

type stateResponse struct {
	Today     coc.Date      `json:"today"`
	DataFile  string        `json:"dataFile"`
	Schemes   []coc.Scheme  `json:"schemes"`
	Settings  []coc.Setting `json:"settings"`
	Bodies    []coc.Body    `json:"bodies"`
	HSRules   []coc.HSRule  `json:"hsRules"`
	Shipments []summary     `json:"shipments"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	today := s.today()
	out := stateResponse{Today: today, DataFile: s.store.Path(), Schemes: coc.Schemes, Shipments: []summary{}}
	s.store.Read(func(reg *coc.Register) {
		out.Settings = append([]coc.Setting{}, reg.Settings...)
		out.Bodies = append([]coc.Body{}, reg.Bodies...)
		out.HSRules = append([]coc.HSRule{}, reg.HSRules...)
		for _, sh := range reg.Shipments {
			v := reg.Readiness(sh, today)
			out.Shipments = append(out.Shipments, summary{ID: sh.ID, Ref: sh.Ref, Scheme: sh.Scheme, Route: sh.Route, Product: sh.Product,
				HS: sh.HS, ETD: sh.ETD, DaysToETD: v.DaysToETD, State: v.State, Headline: v.Headline})
		}
	})
	sort.SliceStable(out.Shipments, func(i, j int) bool { return out.Shipments[i].ETD < out.Shipments[j].ETD })
	writeJSON(w, http.StatusOK, out)
}

type lookupResponse struct {
	Known   bool               `json:"known"`
	Message string             `json:"message,omitempty"`
	Scheme  *coc.Scheme        `json:"scheme,omitempty"`
	HS      *coc.HSMatch       `json:"hs,omitempty"`
	Bodies  []coc.Body         `json:"bodies"`
	Fees    map[string]coc.Fee `json:"fees,omitempty"`
}

// handleLookup answers "what does this destination need for this HS code?"
func (s *Server) handleLookup(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	dest := strings.TrimSpace(q.Get("destination"))
	if dest == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("choose a destination"))
		return
	}
	out := lookupResponse{Bodies: []coc.Body{}}
	scheme, ok := coc.SchemeForDestination(dest)
	if !ok {
		out.Message = "This tool has no conformity scheme for that destination. That is not a finding that none is needed: many countries run pre-shipment programmes this tool does not cover. Ask your buyer and the destination's standards body."
		writeJSON(w, http.StatusOK, out)
		return
	}
	hs, err := coc.NormaliseHS(q.Get("hs"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var fob, lab int64
	if raw := strings.TrimSpace(q.Get("fob")); raw != "" && scheme.HasFee {
		if fob, err = coc.ParseHundredths(raw); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("FOB value: %w", err))
			return
		}
	}
	if raw := strings.TrimSpace(q.Get("lab")); raw != "" && scheme.HasFee {
		if lab, err = coc.ParseHundredths(raw); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("lab test cost: %w", err))
			return
		}
	}
	out.Known, out.Scheme = true, &scheme
	s.store.Read(func(reg *coc.Register) {
		m := reg.MatchHS(scheme.Code, hs)
		out.HS = &m
		for _, b := range reg.Bodies {
			if b.Scheme == scheme.Code {
				out.Bodies = append(out.Bodies, b)
			}
		}
		if fob > 0 {
			out.Fees = map[string]coc.Fee{}
			for _, route := range scheme.Routes {
				out.Fees[route.Code] = reg.PVoCFee(route.Code, fob, lab)
			}
		}
	})
	writeJSON(w, http.StatusOK, out)
}

type shipmentResponse struct {
	Shipment coc.Shipment `json:"shipment"`
	Verdict  coc.Verdict  `json:"verdict"`
	Fee      *coc.Fee     `json:"fee,omitempty"`
	Scheme   coc.Scheme   `json:"scheme"`
	Route    coc.Route    `json:"route"`
	Body     *coc.Body    `json:"body,omitempty"`
}

func (s *Server) shipmentView(reg *coc.Register, id string) (shipmentResponse, bool) {
	sh := reg.Shipment(id)
	if sh == nil {
		return shipmentResponse{}, false
	}
	scheme, _ := coc.SchemeByCode(sh.Scheme)
	route, _ := scheme.Route(sh.Route)
	out := shipmentResponse{Shipment: *sh, Verdict: reg.Readiness(*sh, s.today()), Scheme: scheme, Route: route}
	if scheme.HasFee {
		f := reg.PVoCFee(sh.Route, sh.FOBCents, sh.LabCents)
		out.Fee = &f
	}
	if b, ok := reg.Body(sh.BodyID); ok {
		out.Body = &b
	}
	return out, true
}

func (s *Server) handleShipment(w http.ResponseWriter, r *http.Request) {
	var out shipmentResponse
	var ok bool
	s.store.Read(func(reg *coc.Register) { out, ok = s.shipmentView(reg, r.URL.Query().Get("id")) })
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Errorf("no such shipment"))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------- writes ----------

// write runs fn under the store's write lock and answers with the shipment's
// fresh view, so the page always shows what was saved.
func (s *Server) writeThenShow(w http.ResponseWriter, id func() string, fn func(reg *coc.Register) error) {
	if err := s.store.Write(fn); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out shipmentResponse
	var ok bool
	s.store.Read(func(reg *coc.Register) { out, ok = s.shipmentView(reg, id()) })
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Errorf("no such shipment"))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAddShipment(w http.ResponseWriter, r *http.Request) {
	var in coc.NewShipment
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var id string
	s.writeThenShow(w, func() string { return id }, func(reg *coc.Register) error {
		sh, err := reg.AddShipment(in, s.now())
		id = sh.ID
		return err
	})
}

func (s *Server) handleEditShipment(w http.ResponseWriter, r *http.Request) {
	var in coc.EditShipment
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.writeThenShow(w, func() string { return in.ID }, func(reg *coc.Register) error {
		_, err := reg.UpdateShipment(in)
		return err
	})
}

func (s *Server) handleDeleteShipment(w http.ResponseWriter, r *http.Request) {
	var orphans []string
	if err := s.store.Write(func(reg *coc.Register) error {
		var ok bool
		if orphans, ok = reg.RemoveShipment(r.URL.Query().Get("id")); !ok {
			return fmt.Errorf("no such shipment")
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	for _, sum := range orphans { // only after the data file no longer names them
		s.store.blobs.Remove(sum)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"removed": true})
}

func (s *Server) handleItem(w http.ResponseWriter, r *http.Request) {
	var in coc.ItemUpdate
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.writeThenShow(w, func() string { return in.Shipment }, func(reg *coc.Register) error {
		_, err := reg.SetItem(in, s.today(), s.now())
		return err
	})
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("shipment")
	r.Body = http.MaxBytesReader(w, r.Body, maxReportBytes+maxBodyBytes)
	if err := r.ParseMultipartForm(maxBodyBytes); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("could not read the upload (the limit is %d MiB): %w", maxReportBytes>>20, err))
		return
	}
	defer r.MultipartForm.RemoveAll()
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("choose the report file to upload"))
		return
	}
	defer file.Close()
	var exists bool
	s.store.Read(func(reg *coc.Register) { exists = reg.Shipment(id) != nil })
	if !exists {
		writeError(w, http.StatusNotFound, fmt.Errorf("no such shipment"))
		return
	}
	sum, size, err := s.store.blobs.Put(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// shortcut: if the data-file save below fails, the stored file stays in the
	// folder unreferenced; it is harmless and is reused if the same file is uploaded again.
	rep := coc.Report{FileName: cleanName(header.Filename), SHA256: sum, Size: size,
		Standard: r.FormValue("standard"), Lab: r.FormValue("lab"), Number: r.FormValue("number"), ReportDate: coc.Date(r.FormValue("reportDate"))}
	s.writeThenShow(w, func() string { return id }, func(reg *coc.Register) error {
		_, err := reg.AddReport(id, rep, s.today(), s.now())
		return err
	})
}

func (s *Server) findReport(r *http.Request) (coc.Report, bool) {
	var rep coc.Report
	var ok bool
	s.store.Read(func(reg *coc.Register) {
		if sh := reg.Shipment(r.URL.Query().Get("shipment")); sh != nil {
			for _, x := range sh.Reports {
				if x.ID == r.URL.Query().Get("id") {
					rep, ok = x, true
				}
			}
		}
	})
	return rep, ok
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	rep, ok := s.findReport(r)
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Errorf("no such report"))
		return
	}
	raw, err := s.store.blobs.Get(rep.SHA256)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", rep.FileName))
	_, _ = w.Write(raw)
}

func (s *Server) handleDeleteReport(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("shipment")
	var orphan string
	if err := s.store.Write(func(reg *coc.Register) error {
		var err error
		orphan, err = reg.RemoveReport(id, r.URL.Query().Get("id"))
		return err
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if orphan != "" {
		s.store.blobs.Remove(orphan)
	}
	var out shipmentResponse
	s.store.Read(func(reg *coc.Register) { out, _ = s.shipmentView(reg, id) })
	writeJSON(w, http.StatusOK, out)
}

type settingRequest struct {
	Key     string `json:"key"`
	Value   string `json:"value"`
	Confirm bool   `json:"confirm"`
}

func (s *Server) handleSetting(w http.ResponseWriter, r *http.Request) {
	var in settingRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var stale []string
	if err := s.store.Write(func(reg *coc.Register) error {
		var err error
		stale, err = reg.SetSetting(in.Key, in.Value, in.Confirm, s.today())
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stale": orEmpty(stale)})
}

func (s *Server) handleBody(w http.ResponseWriter, r *http.Request) {
	var in coc.Body
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved coc.Body
	var using []string
	if err := s.store.Write(func(reg *coc.Register) error {
		var err error
		saved, using, err = reg.PutBody(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"body": saved, "using": orEmpty(using)})
}

func (s *Server) handleHSRule(w http.ResponseWriter, r *http.Request) {
	var in coc.HSRule
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved coc.HSRule
	if err := s.store.Write(func(reg *coc.Register) error {
		var err error
		saved, err = reg.PutHSRule(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteHSRule(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Write(func(reg *coc.Register) error {
		if !reg.RemoveHSRule(r.URL.Query().Get("id")) {
			return fmt.Errorf("no such rule")
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"removed": true})
}

// ---------- plumbing ----------

// cleanName keeps a safe display name for a download: no folders, no quotes or control characters.
func cleanName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	var b strings.Builder
	for _, r := range name {
		if r >= 0x20 && r < 0x7f && r != '"' && r != '/' {
			b.WriteRune(r)
		}
	}
	if out := strings.TrimSpace(b.String()); out != "" && out != "." && len(out) <= 120 {
		return out
	}
	return "test-report"
}

func orEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
