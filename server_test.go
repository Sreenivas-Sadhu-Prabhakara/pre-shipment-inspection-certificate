package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "coc-data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(store, fstest.MapFS{"index.html": {Data: []byte("ok")}})
	s.now = func() time.Time { return time.Date(2026, 12, 29, 9, 0, 0, 0, time.Local) }
	return s, path
}

func call(t *testing.T, s *Server, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(method, url, rd))
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestLookupUnknownDestinationIsNeverAllClear(t *testing.T) {
	s, _ := newTestServer(t)
	code, out := call(t, s, "GET", "/api/lookup?destination=other&hs=8504", nil)
	if code != 200 || out["known"] != false || !strings.Contains(out["message"].(string), "not a finding that none is needed") {
		t.Fatalf("%d %v", code, out)
	}
}

func TestLookupKnownDestination(t *testing.T) {
	s, _ := newTestServer(t)
	code, out := call(t, s, "GET", "/api/lookup?destination=Kenya&hs=8504.40&fob=1,00,000&lab=250", nil)
	if code != 200 || out["known"] != true {
		t.Fatalf("%d %v", code, out)
	}
	if hs := out["hs"].(map[string]any); hs["rule"] != nil || hs["code"] != "850440" {
		t.Fatalf("no rules shipped, so there must be no match: %v", hs)
	}
	fee := out["fees"].(map[string]any)["A"].(map[string]any)
	if fee["feeCents"].(float64) != 60000 || fee["labCents"].(float64) != 25000 || fee["draft"] != true {
		t.Fatalf("fee %v", fee)
	}
	if code, out := call(t, s, "GET", "/api/lookup?destination=Kenya&hs=8504&fob=80,50", nil); code != 400 || !strings.Contains(out["error"].(string), "80,50") {
		t.Fatalf("a decimal comma must be refused: %d %v", code, out)
	}
}

func openKenyaFile(t *testing.T, s *Server) string {
	t.Helper()
	code, out := call(t, s, "POST", "/api/shipment", map[string]string{"scheme": "kenya-pvoc", "route": "A", "origin": "IN", "product": "Transformers",
		"hs": "8504.40", "fob": "48,000", "etd": "2027-01-10", "bodyId": "kenya-sgs"})
	if code != 200 {
		t.Fatalf("open: %d %v", code, out)
	}
	return out["shipment"].(map[string]any)["id"].(string)
}

func TestUnknownSelectionsRefused(t *testing.T) {
	s, _ := newTestServer(t)
	for _, body := range []map[string]string{
		{"scheme": "— choose —", "route": "A", "origin": "IN", "product": "x", "hs": "8504", "fob": "1", "etd": "2027-01-10"},
		{"scheme": "kenya-pvoc", "route": "A", "origin": "IN", "product": "x", "hs": "8504", "fob": "1", "etd": "2027-01-10", "bodyId": "Every firm"},
	} {
		if code, _ := call(t, s, "POST", "/api/shipment", body); code != 400 {
			t.Fatalf("an unknown selection was accepted: %v", body)
		}
	}
}

func upload(t *testing.T, s *Server, id string, content []byte, fields map[string]string) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "../../etc/report \"one\".pdf")
	fw.Write(content)
	for k, v := range fields {
		mw.WriteField(k, v)
	}
	mw.Close()
	req := httptest.NewRequest("POST", "/api/report?shipment="+id, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// Failure mode 5: an uploaded report is lost or silently changed on disk.
func TestReportUploadDownloadAndDamageIsLoud(t *testing.T) {
	s, path := newTestServer(t)
	id := openKenyaFile(t, s)
	content := []byte("%PDF-1.4 test report for KS IEC 60076")
	code, out := upload(t, s, id, content, map[string]string{"standard": "KS IEC 60076", "lab": "Lab A", "reportDate": "2026-12-01"})
	if code != 200 {
		t.Fatalf("upload %d %v", code, out)
	}
	reps := out["shipment"].(map[string]any)["reports"].([]any)
	rep := reps[0].(map[string]any)
	if rep["fileName"] != "report one.pdf" {
		t.Fatalf("file name not cleaned: %v", rep["fileName"])
	}
	url := "/api/report?shipment=" + id + "&id=" + rep["id"].(string)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), content) || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("download: %d %q", rec.Code, rec.Body.String())
	}
	// Damage the stored file: the download must refuse, not hand back the wrong bytes.
	blob := filepath.Join(path+".files", rep["sha256"].(string))
	if err := os.WriteFile(blob, []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), "no longer matches") {
		t.Fatalf("a damaged report was served: %d %s", rec.Code, rec.Body.String())
	}
	// Removing the report removes the stored file.
	if code, _ := call(t, s, "DELETE", url, nil); code != 200 {
		t.Fatal("remove failed")
	}
	if _, err := os.Stat(blob); !os.IsNotExist(err) {
		t.Fatal("the stored file outlived its report")
	}
}

func TestUploadRefusesEmptyFileAndMissingDetails(t *testing.T) {
	s, _ := newTestServer(t)
	id := openKenyaFile(t, s)
	if code, _ := upload(t, s, id, nil, map[string]string{"standard": "X", "reportDate": "2026-12-01"}); code != 400 {
		t.Fatal("an empty file was accepted")
	}
	if code, _ := upload(t, s, id, []byte("x"), map[string]string{"reportDate": "2026-12-01"}); code != 400 {
		t.Fatal("a report with no standard was accepted")
	}
	if code, _ := upload(t, s, id, []byte("x"), map[string]string{"standard": "X", "reportDate": "2027-02-01"}); code != 400 {
		t.Fatal("a report dated after today was accepted")
	}
}

func TestItemThroughAPIAndRestartKeepsIt(t *testing.T) {
	s, path := newTestServer(t)
	id := openKenyaFile(t, s)
	code, out := call(t, s, "PUT", "/api/item", map[string]any{"shipment": id, "key": "inspection", "status": "booked", "booked": "2027-01-04"})
	if code != 200 {
		t.Fatalf("%d %v", code, out)
	}
	if v := out["verdict"].(map[string]any); v["state"] != "not-ready" {
		t.Fatalf("verdict %v", v)
	}
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	s2 := NewServer(store, fstest.MapFS{})
	_, out = call(t, s2, "GET", "/api/shipment?id="+id, nil)
	items := out["shipment"].(map[string]any)["items"].([]any)
	found := false
	for _, it := range items {
		m := it.(map[string]any)
		found = found || (m["key"] == "inspection" && m["booked"] == "2027-01-04")
	}
	if !found {
		t.Fatal("the booking did not survive a restart")
	}
}

func TestSettingChangeNamesStaleFiles(t *testing.T) {
	s, _ := newTestServer(t)
	_, out := call(t, s, "POST", "/api/shipment", map[string]string{"scheme": "saudi-saber", "route": "SABER", "origin": "PH", "ref": "PO-9", "product": "Freezers",
		"hs": "8418", "fob": "1000", "etd": "2027-01-10"})
	id := out["shipment"].(map[string]any)["id"].(string)
	if code, out := call(t, s, "PUT", "/api/item", map[string]any{"shipment": id, "key": "pcoc", "status": "done", "done": "2026-12-01", "reference": "P1"}); code != 200 {
		t.Fatalf("%d %v", code, out)
	}
	code, out := call(t, s, "PUT", "/api/setting", map[string]any{"key": "saudi-saber.pcoc.validity", "value": "180"})
	if code != 200 || len(out["stale"].([]any)) != 1 || out["stale"].([]any)[0] != "PO-9" {
		t.Fatalf("%d %v", code, out)
	}
}

func TestDamagedDataFileRefused(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{"empty.json": "", "cut.json": `{"version":1,"shipments":[{"id":`, "null.json": "null", "bare.json": "{}", "newer.json": `{"version":2}`} {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(content), 0o600)
		if _, err := OpenStore(p); err == nil {
			t.Fatalf("%s opened as if it were fine", name)
		}
	}
}

func TestFailedSaveLeavesMemoryAndDiskAlone(t *testing.T) {
	s, path := newTestServer(t)
	openKenyaFile(t, s)
	before, _ := os.ReadFile(path)
	if code, _ := call(t, s, "POST", "/api/shipment", map[string]string{"scheme": "kenya-pvoc", "route": "A", "origin": "IN", "product": "x", "hs": "85O4", "fob": "1", "etd": "2027-01-10"}); code != 400 {
		t.Fatal("bad HS accepted")
	}
	after, _ := os.ReadFile(path)
	_, st := call(t, s, "GET", "/api/state", nil)
	if !bytes.Equal(before, after) || len(st["shipments"].([]any)) != 1 {
		t.Fatal("a refused write changed the register")
	}
}
