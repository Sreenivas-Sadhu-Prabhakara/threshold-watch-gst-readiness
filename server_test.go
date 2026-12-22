package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/threshold-watch-gst-readiness/internal/watch"
)

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(store, ui)
	s.today = func() time.Time { d, _ := watch.ParseDate("2025-12-08"); return d }
	return s, path
}

func call(t *testing.T, s *Server, method, url, body string, want int) []byte {
	t.Helper()
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != want {
		t.Fatalf("%s %s: %d %s", method, url, rec.Code, rec.Body.String())
	}
	return rec.Body.Bytes()
}

func TestEndToEnd(t *testing.T) {
	s, path := newTestServer(t)

	for _, m := range []string{"04-30", "05-31", "06-30", "07-31", "08-31", "09-30", "10-31", "11-30"} {
		call(t, s, "PUT", "/api/entry", `{"date":"2025-`+m+`","amount":"4,00,000","note":"month"}`, 200)
	}
	call(t, s, "PUT", "/api/entry", `{"date":"2025-12-05","amount":"9 lakh"}`, 200)
	call(t, s, "PUT", "/api/entry", `{"date":"nope","amount":"1"}`, 400)
	call(t, s, "PUT", "/api/entry", `{"date":"2025-12-05","amount":"1.234"}`, 400)
	call(t, s, "PUT", "/api/entry", `{"date":"2025-12-05","amount":"1","extra":1}`, 400)

	var report watch.Report
	if err := json.Unmarshal(call(t, s, "GET", "/api/report", "", 200), &report); err != nil {
		t.Fatal(err)
	}
	if report.AsOf != "2025-12-08" || report.YTD.Paise != 41*watch.Lakh {
		t.Fatalf("%s %s", report.AsOf, report.YTD.Text)
	}
	if report.Lines[0].Status != watch.StatusCrossed || report.Lines[0].Deadline != "2026-01-04" {
		t.Errorf("registration %+v", report.Lines[0])
	}
	if report.Worst != watch.StatusCrossed {
		t.Errorf("worst %s", report.Worst)
	}

	// Looking back to before the 9 lakh week.
	if err := json.Unmarshal(call(t, s, "GET", "/api/report?asOf=2025-12-01", "", 200), &report); err != nil {
		t.Fatal(err)
	}
	if report.Lines[0].Status != watch.StatusWatch {
		t.Errorf("1 Dec: %s", report.Lines[0].Status)
	}
	call(t, s, "GET", "/api/report?asOf=2016-01-01", "", 400)

	// Saved to disk with owner-only permissions.
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("data file mode %v", info.Mode().Perm())
	}
	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	reopened.Read(func(b *watch.Book) {
		if len(b.Entries) != 9 {
			t.Errorf("reopened with %d entries", len(b.Entries))
		}
	})

	// Register and the registration line settles.
	var state stateResponse
	if err := json.Unmarshal(call(t, s, "GET", "/api/state", "", 200), &state); err != nil {
		t.Fatal(err)
	}
	if state.Entries[0].Date != "2025-12-05" || state.Profile.Registration != "4000000" {
		t.Fatalf("%+v %+v", state.Entries[0], state.Profile)
	}
	form := state.Profile
	form.Registered = true
	form.YearTotals = map[string]string{"2024-25": "38L"}
	body, _ := json.Marshal(form)
	call(t, s, "PUT", "/api/profile", string(body), 200)
	if err := json.Unmarshal(call(t, s, "GET", "/api/report", "", 200), &report); err != nil {
		t.Fatal(err)
	}
	if report.Lines[0].Status != watch.StatusSettled || len(report.Years) != 2 || report.Years[0].Source != "books" {
		t.Errorf("after registering: %s %+v", report.Lines[0].Status, report.Years)
	}

	form.Registration = "-5"
	body, _ = json.Marshal(form)
	call(t, s, "PUT", "/api/profile", string(body), 400)
	form.Registration = "40L"
	form.Registered = false
	form.OptedComp = true
	body, _ = json.Marshal(form)
	call(t, s, "PUT", "/api/profile", string(body), 400)

	// A preset swaps the limits only.
	if err := json.Unmarshal(call(t, s, "POST", "/api/preset?key=services", "", 200), &state); err != nil {
		t.Fatal(err)
	}
	if state.Profile.Registration != "2000000" || !state.Profile.Registered {
		t.Errorf("preset: %+v", state.Profile)
	}
	call(t, s, "POST", "/api/preset?key=nope", "", 400)

	// The button beside the notice sends the saved settings back with the
	// limit it names, and nothing else changes.
	if err := json.Unmarshal(call(t, s, "GET", "/api/report", "", 200), &report); err != nil {
		t.Fatal(err)
	}
	form = state.Profile
	form.EWayIntraState = "100000"
	form.Composition, form.Preset = report.Lines[1].NoticeLimit, report.Lines[1].NoticePreset
	body, _ = json.Marshal(form)
	if err := json.Unmarshal(call(t, s, "PUT", "/api/profile", string(body), 200), &state); err != nil {
		t.Fatal(err)
	}
	if p := state.Profile; p.Composition != "15000000" || p.Preset != "goods-services" || p.EWayIntraState != "100000" || p.Registration != "2000000" || p.YearTotals["2024-25"] != "3800000" {
		t.Errorf("after taking the limit: %+v", p)
	}

	// Delete.
	call(t, s, "DELETE", "/api/entry?id=1", "", 200)
	call(t, s, "DELETE", "/api/entry?id=1", "", 404)
	call(t, s, "DELETE", "/api/entry?id=x", "", 400)
}

func TestEWayEndpoint(t *testing.T) {
	s, _ := newTestServer(t)
	var out ewayResponse
	body := `{"consignments":[{"label":"Load A","taxable":"42,373","tax":"7,628"},{"taxable":"10000","tax":"1800","interState":true}]}`
	if err := json.Unmarshal(call(t, s, "POST", "/api/eway", body, 200), &out); err != nil {
		t.Fatal(err)
	}
	if out.Required != 1 || !out.Results[0].Required || out.Results[1].Label != "Consignment 2" {
		t.Errorf("%+v", out)
	}
	call(t, s, "POST", "/api/eway", `{"consignments":[]}`, 400)
	call(t, s, "POST", "/api/eway", `{"consignments":[{"taxable":"abc"}]}`, 400)
	call(t, s, "POST", "/api/eway", `{"consignments":[{"taxable":""}]}`, 400)
}

func TestCSVImportExport(t *testing.T) {
	s, _ := newTestServer(t)
	csv := "date,amount,note\n2025-04-30,\"4,00,000\",April\n2025-05-31,450000,May\nbad,1,x\n"
	var imp importResponse
	if err := json.Unmarshal(call(t, s, "POST", "/api/log.csv", csv, 200), &imp); err != nil {
		t.Fatal(err)
	}
	if imp.Added != 2 || len(imp.Warnings) != 1 {
		t.Fatalf("%+v", imp)
	}
	if err := json.Unmarshal(call(t, s, "POST", "/api/log.csv?mode=merge", csv, 200), &imp); err != nil {
		t.Fatal(err)
	}
	if imp.Added != 0 || imp.Entries != 2 {
		t.Errorf("re-merge: %+v", imp)
	}
	out := string(call(t, s, "GET", "/api/log.csv", "", 200))
	if !strings.HasPrefix(out, "date,amount,note\n2025-04-30,400000,April\n") {
		t.Errorf("export:\n%s", out)
	}
	if err := json.Unmarshal(call(t, s, "POST", "/api/log.csv?mode=replace", "2025-06-30,1L\n", 200), &imp); err != nil {
		t.Fatal(err)
	}
	if imp.Entries != 1 {
		t.Errorf("replace: %+v", imp)
	}
	call(t, s, "POST", "/api/log.csv?mode=wipe", csv, 400)
	call(t, s, "POST", "/api/log.csv", "", 400)
}

func TestServesInterface(t *testing.T) {
	s, _ := newTestServer(t)
	req := httptest.NewRequest("GET", "/", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Threshold Watch") {
		t.Fatalf("%d", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("security headers missing")
	}
}
