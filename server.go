package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/buyer-social-audit-capa-tracker/internal/audit"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind.
//
// Nothing in this file logs the contents of a request. Vault locators,
// coverage notes and ledger text can describe where a worker's age proof is
// kept, and a log line is a copy of that in a second place nobody is watching.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	// now is the clock the ledger is stamped from. It is a field so a test can
	// pin it; it is never settable from a request.
	now func() time.Time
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
	s.mux.HandleFunc("GET /api/board", s.handleBoard)
	s.mux.HandleFunc("GET /api/verify", s.handleVerify)
	s.mux.HandleFunc("GET /api/evidence-vault.csv", s.handleVaultCSV)
	s.mux.HandleFunc("GET /api/corrective-actions.csv", s.handleCAPACSV)
	s.mux.HandleFunc("GET /api/self-assessment.csv", s.handleAssessmentCSV)
	s.mux.HandleFunc("GET /api/capa-ledger-trail.csv", s.handleLedgerCSV)

	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	s.mux.HandleFunc("PUT /api/document", s.handlePutDocument)
	s.mux.HandleFunc("DELETE /api/document", s.handleDeleteDocument)
	s.mux.HandleFunc("POST /api/starter-rows", s.handleStarterRows)
	s.mux.HandleFunc("PUT /api/requirement", s.handlePutRequirement)
	s.mux.HandleFunc("DELETE /api/requirement", s.handleDeleteRequirement)

	// The ledger has one write route and no others. There is no PUT and no
	// DELETE for a corrective action, by design: a correction is a new entry.
	s.mux.HandleFunc("POST /api/capa-entry", s.handleAppendEntry)
}

// ---------- reads ----------

type stateResponse struct {
	Today      audit.Date          `json:"today"`
	DataFile   string              `json:"dataFile"`
	Factory    audit.Factory       `json:"factory"`
	Code       audit.LoadedCode    `json:"code"`
	Window     audit.Window        `json:"window"`
	LeadDays   int                 `json:"leadDays"`
	Schemes    []audit.SchemeInfo  `json:"schemes"`
	Documents  []audit.Document    `json:"documents"`
	Reqs       []audit.Requirement `json:"requirements"`
	EntryKinds []string            `json:"entryKinds"`
	Caveat     string              `json:"caveat"`
	ChainTag   string              `json:"chainTag"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:     audit.Today(),
		DataFile:  s.store.Path(),
		Schemes:   audit.AllSchemes(),
		Documents: []audit.Document{},
		Reqs:      []audit.Requirement{},
		Caveat:    audit.TheCaveat,
		ChainTag:  audit.EntryVersion,
		EntryKinds: []string{
			string(audit.EntryNote), string(audit.EntryEvidence),
			string(audit.EntryClosureClaimed), string(audit.EntryVerifiedInternally),
			string(audit.EntryReopened), string(audit.EntryCorrection),
		},
	}
	s.store.Read(func(reg *audit.Register) {
		out.Factory = reg.Factory
		out.Code = reg.Code
		out.Window = reg.Window
		out.LeadDays = reg.LeadDays
		out.Documents = append(out.Documents, reg.Docs...)
		out.Reqs = append(out.Reqs, reg.Reqs...)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out audit.Board
	s.store.Read(func(reg *audit.Register) { out = reg.Readiness(asOf) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	var out audit.VerifyResult
	s.store.Read(func(reg *audit.Register) { out = reg.Ledger.Verify() })
	writeJSON(w, http.StatusOK, out)
}

// ---------- exports ----------

// An export's status line goes out with the first byte, so a write that fails
// part-way can only stop. Nothing is lost: an export does not touch the data
// file and the user simply downloads it again.

func (s *Server) handleVaultCSV(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	csvHeaders(w, audit.VaultCSVName)
	s.store.Read(func(reg *audit.Register) {
		_ = audit.WriteVaultCSV(w, reg.Readings(asOf), asOf)
	})
}

func (s *Server) handleCAPACSV(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	csvHeaders(w, audit.CAPACSVName)
	s.store.Read(func(reg *audit.Register) {
		_ = audit.WriteCAPACSV(w, reg.CAPAs(asOf), asOf)
	})
}

func (s *Server) handleAssessmentCSV(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	csvHeaders(w, audit.AssessmentCSVName)
	s.store.Read(func(reg *audit.Register) {
		_ = audit.WriteAssessmentCSV(w, reg.Findings(asOf), reg.Code, asOf)
	})
}

func (s *Server) handleLedgerCSV(w http.ResponseWriter, r *http.Request) {
	csvHeaders(w, audit.LedgerCSVName)
	s.store.Read(func(reg *audit.Register) {
		_ = audit.WriteLedgerCSV(w, &reg.Ledger, reg.Ledger.Verify())
	})
}

// csvHeaders sets a FIXED filename. Nothing from the data goes into it.
func csvHeaders(w http.ResponseWriter, name string) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
}

// ---------- writes ----------

type settingsRequest struct {
	Factory  *audit.Factory    `json:"factory"`
	Code     *audit.LoadedCode `json:"code"`
	Window   *audit.Window     `json:"window"`
	LeadDays *int              `json:"leadDays"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *audit.Register) error {
		// Work on a copy so a rejected settings change cannot leave half of
		// itself behind in memory.
		next := *reg
		if in.Factory != nil {
			next.Factory = *in.Factory
		}
		if in.Code != nil {
			next.Code = *in.Code
		}
		if in.Window != nil {
			next.Window = *in.Window
		}
		if in.LeadDays != nil {
			next.LeadDays = *in.LeadDays
		}
		if err := next.ValidateSettings(); err != nil {
			return err
		}
		reg.Factory, reg.Code, reg.Window, reg.LeadDays = next.Factory, next.Code, next.Window, next.LeadDays
		reg.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handlePutDocument(w http.ResponseWriter, r *http.Request) {
	var in audit.Document
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved audit.Document
	if err := s.store.Write(func(reg *audit.Register) error {
		var err error
		saved, err = reg.PutDocument(in, s.stamp())
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteDocument(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.URL.Query().Get("key"))
	if key == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("say which vault row to remove"))
		return
	}
	if err := s.store.Write(func(reg *audit.Register) error {
		if !reg.RemoveDocument(key) {
			return fmt.Errorf("there is no vault row %q", key)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": key})
}

func (s *Server) handleStarterRows(w http.ResponseWriter, r *http.Request) {
	added := []audit.Document{}
	if err := s.store.Write(func(reg *audit.Register) error {
		added = reg.AddStarterRows(s.stamp())
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"added": added, "count": len(added)})
}

func (s *Server) handlePutRequirement(w http.ResponseWriter, r *http.Request) {
	var in audit.Requirement
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved audit.Requirement
	if err := s.store.Write(func(reg *audit.Register) error {
		var err error
		saved, err = reg.PutRequirement(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteRequirement(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("say which requirement to remove"))
		return
	}
	if err := s.store.Write(func(reg *audit.Register) error {
		if !reg.RemoveRequirement(id) {
			return fmt.Errorf("there is no requirement %q", id)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

// entryRequest is the only shape that reaches the ledger. Note what is NOT
// here: index, chain, recordedAt, prevHash and hash. They are the tool's, not
// the caller's, which is what makes back-dating impossible through the API.
type entryRequest struct {
	CAPA         string   `json:"capa"`
	Kind         string   `json:"kind"`
	AssertedOn   string   `json:"assertedOn"`
	Author       string   `json:"author"`
	Text         string   `json:"text"`
	Finding      string   `json:"finding"`
	Title        string   `json:"title"`
	Owner        string   `json:"owner"`
	Severity     string   `json:"severity"`
	DueOn        string   `json:"dueOn"`
	EvidenceKeys []string `json:"evidenceKeys"`
	// Supersedes is a pointer so that "entry 0" and "no entry" are different
	// requests. Absent means the entry supersedes nothing.
	Supersedes *int `json:"supersedes"`
}

func (s *Server) handleAppendEntry(w http.ResponseWriter, r *http.Request) {
	var in entryRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	kind, err := audit.ParseEntryKind(in.Kind)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	severity, err := audit.ParseSeverity(in.Severity)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	assertedOn, err := audit.ParseDate(in.AssertedOn)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	dueOn, err := audit.ParseDate(in.DueOn)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	supersedes := -1
	if in.Supersedes != nil {
		supersedes = *in.Supersedes
	}

	entry := audit.Entry{
		CAPA:         in.CAPA,
		Kind:         kind,
		AssertedOn:   assertedOn,
		Author:       in.Author,
		Text:         in.Text,
		Finding:      in.Finding,
		Title:        in.Title,
		Owner:        in.Owner,
		Severity:     severity,
		DueOn:        dueOn,
		EvidenceKeys: in.EvidenceKeys,
		Supersedes:   supersedes,
	}

	var saved audit.Entry
	if err := s.store.Write(func(reg *audit.Register) error {
		var err error
		saved, err = reg.Ledger.Append(entry, s.now())
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

// ---------- plumbing ----------

// stamp is this tool's clock as a string, for the RecordedAt on a vault row.
func (s *Server) stamp() string { return s.now().UTC().Format(time.RFC3339) }

// asOfParam reads the day being asked about. The interface normally leaves it
// off and gets today, but it can be set to look ahead — "what will the vault
// look like on the first day of the audit?" — or back.
func asOfParam(r *http.Request) (audit.Date, error) {
	raw := r.URL.Query().Get("asOf")
	if strings.TrimSpace(raw) == "" {
		return audit.Today(), nil
	}
	parsed, err := audit.ParseDate(raw)
	if err != nil {
		return audit.Date{}, err
	}
	if parsed.Zero() {
		return audit.Today(), nil
	}
	return parsed, nil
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
