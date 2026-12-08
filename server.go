package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/threshold-watch-gst-readiness/internal/watch"
)

// maxBodyBytes caps every request body. A CSV of several years of daily
// takings is well inside this.
const maxBodyBytes = 4 << 20 // 4 MiB

// maxConsignments caps one e-way bill check.
const maxConsignments = 200

// Server wires the local web interface and the JSON API over one Store. The
// interface is served from the binary and talks to /api on the same loopback
// address; there is no other origin and no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	today func() time.Time
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), today: func() time.Time { return watch.Day(time.Now()) }}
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
	s.mux.HandleFunc("GET /api/report", s.handleReport)
	s.mux.HandleFunc("GET /api/log.csv", s.handleExport)

	s.mux.HandleFunc("PUT /api/entry", s.handlePutEntry)
	s.mux.HandleFunc("DELETE /api/entry", s.handleDeleteEntry)
	s.mux.HandleFunc("PUT /api/profile", s.handlePutProfile)
	s.mux.HandleFunc("POST /api/preset", s.handlePreset)
	s.mux.HandleFunc("POST /api/eway", s.handleEWay)
	s.mux.HandleFunc("POST /api/log.csv", s.handleImport)
}

// ---------- reads ----------

type entryView struct {
	watch.Entry
	AmountText  string `json:"amountText"`
	AmountPlain string `json:"amountPlain"`
}

// profileForm is the profile as the settings form shows and sends it: every
// amount as text in rupees, parsed exactly on the server.
type profileForm struct {
	BusinessName    string            `json:"businessName"`
	Preset          string            `json:"preset"`
	Registration    string            `json:"registration"`
	Composition     string            `json:"composition"`
	EInvoice        string            `json:"einvoice"`
	EWayInterState  string            `json:"ewayInterState"`
	EWayIntraState  string            `json:"ewayIntraState"`
	Registered      bool              `json:"registered"`
	OptedComp       bool              `json:"optedComposition"`
	InterStateGoods bool              `json:"interStateGoods"`
	WatchPercent    int               `json:"watchPercent"`
	UrgentPercent   int               `json:"urgentPercent"`
	ProjectionDays  int               `json:"projectionDays"`
	ExpectedMonthly string            `json:"expectedMonthly"`
	YearTotals      map[string]string `json:"yearTotals"`
}

func formOf(p watch.Profile) profileForm {
	f := profileForm{
		BusinessName:    p.BusinessName,
		Preset:          p.Preset,
		Registration:    p.Limits.Registration.Plain(),
		Composition:     p.Limits.Composition.Plain(),
		EInvoice:        p.Limits.EInvoice.Plain(),
		EWayInterState:  p.Limits.EWayInterState.Plain(),
		EWayIntraState:  p.Limits.EWayIntraState.Plain(),
		Registered:      p.Registered,
		OptedComp:       p.Composition,
		InterStateGoods: p.InterStateGoods,
		WatchPercent:    p.WatchPercent,
		UrgentPercent:   p.UrgentPercent,
		ProjectionDays:  p.ProjectionDays,
		YearTotals:      map[string]string{},
	}
	if p.ExpectedMonthly > 0 {
		f.ExpectedMonthly = p.ExpectedMonthly.Plain()
	}
	for k, v := range p.YearTotals {
		f.YearTotals[k] = v.Plain()
	}
	return f
}

func (f profileForm) parse() (watch.Profile, error) {
	p := watch.Profile{
		BusinessName:    strings.TrimSpace(f.BusinessName),
		Preset:          f.Preset,
		Registered:      f.Registered,
		Composition:     f.OptedComp,
		InterStateGoods: f.InterStateGoods,
		WatchPercent:    f.WatchPercent,
		UrgentPercent:   f.UrgentPercent,
		ProjectionDays:  f.ProjectionDays,
		YearTotals:      map[string]watch.Paise{},
	}
	if len([]rune(p.BusinessName)) > 120 {
		return p, errors.New("the business name can be at most 120 characters")
	}
	for _, field := range []struct {
		name string
		raw  string
		dst  *watch.Paise
	}{
		{"registration limit", f.Registration, &p.Limits.Registration},
		{"composition limit", f.Composition, &p.Limits.Composition},
		{"e-invoice limit", f.EInvoice, &p.Limits.EInvoice},
		{"inter-State e-way bill limit", f.EWayInterState, &p.Limits.EWayInterState},
		{"intra-State e-way bill limit", f.EWayIntraState, &p.Limits.EWayIntraState},
	} {
		v, err := watch.ParseRupees(field.raw)
		if err != nil {
			return p, fmt.Errorf("%s: %w", field.name, err)
		}
		*field.dst = v
	}
	if strings.TrimSpace(f.ExpectedMonthly) != "" {
		v, err := watch.ParseRupees(f.ExpectedMonthly)
		if err != nil {
			return p, fmt.Errorf("expected monthly turnover: %w", err)
		}
		p.ExpectedMonthly = v
	}
	for label, raw := range f.YearTotals {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		fy, err := watch.ParseFY(label)
		if err != nil {
			return p, err
		}
		v, err := watch.ParseRupees(raw)
		if err != nil {
			return p, fmt.Errorf("turnover for %s: %w", fy, err)
		}
		p.YearTotals[fy.String()] = v
	}
	return p, p.Validate()
}

type stateResponse struct {
	Today    string         `json:"today"`
	DataFile string         `json:"dataFile"`
	Profile  profileForm    `json:"profile"`
	Presets  []watch.Preset `json:"presets"`
	Entries  []entryView    `json:"entries"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:    s.today().Format(watch.DateLayout),
		DataFile: s.store.Path(),
		Presets:  watch.Presets(),
		Entries:  []entryView{},
	}
	s.store.Read(func(b *watch.Book) {
		out.Profile = formOf(b.Profile)
		// Newest first: the last thing typed in is at the top.
		for i := len(b.Entries) - 1; i >= 0; i-- {
			e := b.Entries[i]
			out.Entries = append(out.Entries, entryView{Entry: e, AmountText: e.Amount.String(), AmountPlain: e.Amount.Plain()})
		}
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out watch.Report
	s.store.Read(func(b *watch.Book) { out = watch.Assess(b, asOf) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="turnover-log.csv"`)
	// The status line goes out with the first byte, so a write that fails
	// part-way can only stop; the data file is untouched by an export.
	s.store.Read(func(b *watch.Book) { _ = watch.WriteCSV(w, b.Entries) })
}

// ---------- writes ----------

type entryRequest struct {
	ID     int    `json:"id"`
	Date   string `json:"date"`
	Amount string `json:"amount"`
	Note   string `json:"note"`
}

func (s *Server) handlePutEntry(w http.ResponseWriter, r *http.Request) {
	var in entryRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	amount, err := watch.ParseRupees(in.Amount)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved watch.Entry
	if err := s.store.Write(func(b *watch.Book) error {
		var err error
		saved, err = b.Put(watch.Entry{ID: in.ID, Date: in.Date, Amount: amount, Note: in.Note})
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteEntry(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not an entry id", r.URL.Query().Get("id")))
		return
	}
	if err := s.store.Write(func(b *watch.Book) error {
		if !b.Remove(id) {
			return fmt.Errorf("there is no entry %d", id)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"removed": id})
}

func (s *Server) handlePutProfile(w http.ResponseWriter, r *http.Request) {
	var in profileForm
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	p, err := in.parse()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(b *watch.Book) error {
		b.Profile = p
		b.Profile.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handlePreset(w http.ResponseWriter, r *http.Request) {
	preset, ok := watch.PresetByKey(r.URL.Query().Get("key"))
	if !ok {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a preset", r.URL.Query().Get("key")))
		return
	}
	if err := s.store.Write(func(b *watch.Book) error {
		b.Profile.Preset = preset.Key
		b.Profile.Limits = preset.Limits
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.handleState(w, r)
}

type consignmentRequest struct {
	Label      string `json:"label"`
	Taxable    string `json:"taxable"`
	Tax        string `json:"tax"`
	Exempt     string `json:"exempt"`
	InterState bool   `json:"interState"`
}

type ewayRequest struct {
	Consignments []consignmentRequest `json:"consignments"`
}

type ewayResponse struct {
	Results  []watch.EWayResult `json:"results"`
	Required int                `json:"required"`
}

func (s *Server) handleEWay(w http.ResponseWriter, r *http.Request) {
	var in ewayRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if len(in.Consignments) == 0 || len(in.Consignments) > maxConsignments {
		writeError(w, http.StatusBadRequest, fmt.Errorf("send between 1 and %d consignments", maxConsignments))
		return
	}
	var profile watch.Profile
	s.store.Read(func(b *watch.Book) { profile = b.Profile })

	out := ewayResponse{Results: []watch.EWayResult{}}
	for i, c := range in.Consignments {
		label := strings.TrimSpace(c.Label)
		if label == "" {
			label = fmt.Sprintf("Consignment %d", i+1)
		}
		cons := watch.Consignment{Label: label, InterState: c.InterState}
		for _, field := range []struct {
			name string
			raw  string
			dst  *watch.Paise
		}{
			{"taxable value", c.Taxable, &cons.Taxable},
			{"tax", c.Tax, &cons.Tax},
			{"exempt value", c.Exempt, &cons.Exempt},
		} {
			if strings.TrimSpace(field.raw) == "" {
				continue
			}
			v, err := watch.ParseRupees(field.raw)
			if err != nil {
				writeError(w, http.StatusBadRequest, fmt.Errorf("%s, %s: %w", label, field.name, err))
				return
			}
			*field.dst = v
		}
		res, err := watch.CheckConsignment(cons, profile.Limits, profile.WatchPercent)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("%s: %w", label, err))
			return
		}
		if res.Required {
			out.Required++
		}
		out.Results = append(out.Results, res)
	}
	writeJSON(w, http.StatusOK, out)
}

type importResponse struct {
	Mode     string   `json:"mode"`
	Read     int      `json:"read"`
	Added    int      `json:"added"`
	Entries  int      `json:"entries"`
	Warnings []string `json:"warnings"`
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("that file is too large to import: %w", err))
		return
	}
	imported, warnings, err := watch.ReadCSV(strings.NewReader(string(body)))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	if mode == "" {
		mode = "merge"
	}
	out := importResponse{Mode: mode, Read: len(imported), Warnings: warnings}
	if out.Warnings == nil {
		out.Warnings = []string{}
	}
	switch mode {
	case "replace":
		if err := s.store.ReplaceEntries(imported); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		out.Added = len(imported)
	case "merge":
		if err := s.store.Write(func(b *watch.Book) error {
			out.Added = b.Merge(imported)
			return nil
		}); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	default:
		writeError(w, http.StatusBadRequest, fmt.Errorf("mode %q is not \"merge\" or \"replace\"", mode))
		return
	}
	s.store.Read(func(b *watch.Book) { out.Entries = len(b.Entries) })
	writeJSON(w, http.StatusOK, out)
}

// ---------- plumbing ----------

// asOfParam reads the day being asked about: today unless the owner looks
// back or ahead.
func (s *Server) asOfParam(r *http.Request) (time.Time, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("asOf"))
	if raw == "" {
		return s.today(), nil
	}
	d, err := watch.ParseDate(raw)
	if err != nil {
		return time.Time{}, err
	}
	if watch.FYOf(d) < watch.FirstGSTYear {
		return time.Time{}, errors.New("GST began in 2017-18; ask about a day from 1 April 2017 on")
	}
	return d, nil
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
