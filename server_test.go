package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/buyer-social-audit-capa-tracker/internal/audit"
)

// newTestServer gives each test its own data file under t.TempDir() and a
// pinned clock, so the ledger's recording stamps are predictable.
func newTestServer(t *testing.T) *Server {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatalf("opening the store: %v", err)
	}
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!doctype html><title>t</title>")}}
	s := NewServer(store, ui)
	s.now = func() time.Time { return time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC) }
	return s
}

func call(t *testing.T, s *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding %s: %v", rec.Body.String(), err)
	}
	return out
}

func TestStateIsEmptyAndSaysSo(t *testing.T) {
	s := newTestServer(t)
	rec := call(t, s, "GET", "/api/state", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	out := decode[map[string]any](t, rec)
	if len(out["documents"].([]any)) != 0 || len(out["requirements"].([]any)) != 0 {
		t.Error("a fresh install ships vault rows or requirements; it must ship neither")
	}
	if !strings.Contains(out["caveat"].(string), "proves nothing to an auditor") {
		t.Errorf("caveat %q", out["caveat"])
	}
	if out["chainTag"] != audit.EntryVersion {
		t.Errorf("chain tag %v", out["chainTag"])
	}
	// The scheme names are offered; nothing about their content is.
	if len(out["schemes"].([]any)) < 4 {
		t.Error("the scheme names should be offered for a dropdown")
	}
}

func TestTheLedgerHasNoEditOrDeleteRoute(t *testing.T) {
	s := newTestServer(t)
	// Raise one so there is something to try to edit.
	if rec := call(t, s, "POST", "/api/capa-entry", map[string]any{
		"capa": "CA-1", "kind": "raised", "title": "fix the rail", "severity": "major",
		"finding": "4.2", "dueOn": "2026-12-31",
	}); rec.Code != http.StatusOK {
		t.Fatalf("raising: %d %s", rec.Code, rec.Body)
	}
	for _, attempt := range []struct{ method, path string }{
		{"PUT", "/api/capa-entry"},
		{"DELETE", "/api/capa-entry"},
		{"PUT", "/api/capa"},
		{"DELETE", "/api/capa?id=CA-1"},
	} {
		rec := call(t, s, attempt.method, attempt.path, map[string]any{"capa": "CA-1"})
		if rec.Code == http.StatusOK {
			t.Errorf("%s %s succeeded; the ledger must have no edit or delete path", attempt.method, attempt.path)
		}
	}
	// And the one entry is still there, unchanged.
	board := decode[audit.Board](t, call(t, s, "GET", "/api/board", nil))
	if len(board.CAPAs) != 1 || board.CAPAs[0].Title != "fix the rail" {
		t.Errorf("the ledger changed: %+v", board.CAPAs)
	}
}

func TestAPIRefusesABackDatedClosure(t *testing.T) {
	s := newTestServer(t)
	call(t, s, "POST", "/api/capa-entry", map[string]any{"capa": "CA-1", "kind": "raised", "title": "x", "severity": "minor"})

	// recordedAt is not a field the request shape has at all, so sending it is
	// rejected outright rather than quietly ignored.
	rec := call(t, s, "POST", "/api/capa-entry", map[string]any{
		"capa": "CA-1", "kind": "note", "text": "done", "recordedAt": "2020-01-01T00:00:00Z",
	})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status %d, want 400 — recordedAt is not the caller's to set", rec.Code)
	}

	// An asserted date in the future is refused with a reason.
	rec = call(t, s, "POST", "/api/capa-entry", map[string]any{
		"capa": "CA-1", "kind": "closureClaimed", "assertedOn": "2027-06-01",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "in the future") {
		t.Errorf("body %s", rec.Body)
	}
}

func TestTheClosureClockComesFromTheServer(t *testing.T) {
	s := newTestServer(t)
	call(t, s, "POST", "/api/capa-entry", map[string]any{"capa": "CA-1", "kind": "raised", "title": "x", "severity": "minor"})
	call(t, s, "POST", "/api/capa-entry", map[string]any{
		"capa": "CA-1", "kind": "closureClaimed", "assertedOn": "2026-11-01", "evidenceKeys": []string{"doc-1"},
	})
	board := decode[audit.Board](t, call(t, s, "GET", "/api/board", nil))
	c := board.CAPAs[0]
	if c.ClaimedClosedOn.String() != "2026-11-01" {
		t.Errorf("claimed closure %q", c.ClaimedClosedOn)
	}
	if c.RecordedClosedAt != "2026-12-15T10:00:00Z" {
		t.Errorf("recorded at %q, want the server's clock", c.RecordedClosedAt)
	}
}

func TestSupersedesZeroIsNotTheSameAsAbsent(t *testing.T) {
	s := newTestServer(t)
	call(t, s, "POST", "/api/capa-entry", map[string]any{"capa": "CA-1", "kind": "raised", "title": "x", "severity": "minor"})

	// Absent: the entry supersedes nothing, which a note must not do.
	if rec := call(t, s, "POST", "/api/capa-entry", map[string]any{"capa": "CA-1", "kind": "note", "text": "a"}); rec.Code != http.StatusOK {
		t.Fatalf("a plain note was refused: %d %s", rec.Code, rec.Body)
	}
	// Explicitly 0: a correction against the first entry.
	rec := call(t, s, "POST", "/api/capa-entry", map[string]any{
		"capa": "CA-1", "kind": "correction", "supersedes": 0, "text": "the title was wrong",
		"title": "fix the rail properly", "severity": "major",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("a correction against entry 0 was refused: %d %s", rec.Code, rec.Body)
	}
	board := decode[audit.Board](t, call(t, s, "GET", "/api/board", nil))
	if board.CAPAs[0].Title != "fix the rail properly" {
		t.Errorf("title %q, want the corrected one", board.CAPAs[0].Title)
	}
}

func TestVerifyEndpointReportsAnEditedDataFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!doctype html><title>t</title>")}}
	s := NewServer(store, ui)
	s.now = func() time.Time { return time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC) }

	call(t, s, "POST", "/api/capa-entry", map[string]any{"capa": "CA-1", "kind": "raised", "title": "x", "severity": "minor"})
	call(t, s, "POST", "/api/capa-entry", map[string]any{"capa": "CA-1", "kind": "note", "text": "the rail is still off"})

	if v := decode[audit.VerifyResult](t, call(t, s, "GET", "/api/verify", nil)); !v.OK {
		t.Fatalf("a fresh chain did not verify: %+v", v)
	}

	// Somebody edits the data file by hand to soften a note, then restarts.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(raw), "the rail is still off", "the rail is fine now", 1)
	if edited == string(raw) {
		t.Fatal("the test did not change the file")
	}
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	s2 := NewServer(reopened, ui)
	v := decode[audit.VerifyResult](t, call(t, s2, "GET", "/api/verify", nil))
	if v.OK {
		t.Fatal("the edited file verified as whole")
	}
	if v.BrokenAt != 1 {
		t.Errorf("broken at %d, want 1", v.BrokenAt)
	}
}

func TestDocumentRoundTripAndBoard(t *testing.T) {
	s := newTestServer(t)
	rec := call(t, s, "PUT", "/api/document", map[string]any{
		"label": "Fire safety NOC", "category": "Fire", "required": true,
		"locator": "Compliance cabinet", "expiresOn": "2026-06-30", "confirmed": true,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	saved := decode[audit.Document](t, rec)
	if saved.Key == "" {
		t.Fatal("no key was assigned")
	}
	if saved.RecordedAt != "2026-12-15T10:00:00Z" {
		t.Errorf("recorded at %q", saved.RecordedAt)
	}

	board := decode[audit.Board](t, call(t, s, "GET", "/api/board", nil))
	if board.DocTotal.Expired != 1 || board.DocTotal.RequiredExpired != 1 {
		t.Errorf("expired %d / required expired %d", board.DocTotal.Expired, board.DocTotal.RequiredExpired)
	}
	if board.Docs[0].DaysElapsed != 168 {
		t.Errorf("days elapsed %d", board.Docs[0].DaysElapsed)
	}

	// Removing it is allowed — a vault row is a working index, not the ledger.
	if rec := call(t, s, "DELETE", "/api/document?key="+saved.Key, nil); rec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, s, "DELETE", "/api/document?key="+saved.Key, nil); rec.Code != http.StatusNotFound {
		t.Errorf("deleting twice gave %d, want 404", rec.Code)
	}
}

func TestUnknownFieldsAreRefusedRatherThanIgnored(t *testing.T) {
	s := newTestServer(t)
	req := httptest.NewRequest("PUT", "/api/document", strings.NewReader(`{"label":"x","surprise":1}`))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status %d, want 400 — a field the tool does not understand must not be silently dropped", rec.Code)
	}
}

func TestBadAsOfIsRefusedLoudly(t *testing.T) {
	s := newTestServer(t)
	rec := call(t, s, "GET", "/api/board?asOf=2026-02-30", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "2026-02-30") || !strings.Contains(rec.Body.String(), "not a real date") {
		t.Errorf("body %s", rec.Body)
	}
}

func TestSettingsRejectABackwardsWindowWithoutHalfSaving(t *testing.T) {
	s := newTestServer(t)
	call(t, s, "PUT", "/api/settings", map[string]any{"factory": map[string]any{"name": "Unit A", "workers": 120}})

	rec := call(t, s, "PUT", "/api/settings", map[string]any{
		"factory": map[string]any{"name": "Changed", "workers": 120},
		"window":  map[string]any{"from": "2027-03-01", "to": "2027-01-01"},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", rec.Code)
	}
	state := decode[map[string]any](t, call(t, s, "GET", "/api/state", nil))
	if state["factory"].(map[string]any)["name"] != "Unit A" {
		t.Error("a rejected settings change left half of itself behind")
	}
}

func TestExportsCarryFixedFilenames(t *testing.T) {
	s := newTestServer(t)
	call(t, s, "PUT", "/api/settings", map[string]any{"factory": map[string]any{"name": "Shanti Garments Unit 2", "workers": 120}})
	call(t, s, "PUT", "/api/document", map[string]any{"label": "Age proof file", "sensitive": true, "locator": "HR cabinet 1"})

	for path, want := range map[string]string{
		"/api/evidence-vault.csv":     audit.VaultCSVName,
		"/api/corrective-actions.csv": audit.CAPACSVName,
		"/api/self-assessment.csv":    audit.AssessmentCSVName,
		"/api/capa-ledger-trail.csv":  audit.LedgerCSVName,
	} {
		rec := call(t, s, "GET", path, nil)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", path, rec.Code)
			continue
		}
		disposition := rec.Header().Get("Content-Disposition")
		if !strings.Contains(disposition, want) {
			t.Errorf("%s: disposition %q, want the fixed name %q", path, disposition, want)
		}
		if strings.Contains(disposition, "Shanti") {
			t.Errorf("%s: the factory name reached the filename: %q", path, disposition)
		}
	}
}

func TestStarterRowsEndpoint(t *testing.T) {
	s := newTestServer(t)
	rec := call(t, s, "POST", "/api/starter-rows", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	first := decode[map[string]any](t, rec)
	if first["count"].(float64) == 0 {
		t.Fatal("no rows were added")
	}
	second := decode[map[string]any](t, call(t, s, "POST", "/api/starter-rows", nil))
	if second["count"].(float64) != 0 {
		t.Error("pressing it twice added rows again")
	}
	board := decode[audit.Board](t, call(t, s, "GET", "/api/board", nil))
	if board.DocTotal.Missing != int(first["count"].(float64)) {
		t.Error("the starting rows do not all read as missing")
	}
}

func TestHeadersAreSetOnEveryResponse(t *testing.T) {
	s := newTestServer(t)
	rec := call(t, s, "GET", "/api/state", nil)
	for header, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "no-referrer",
		"Cache-Control":          "no-store",
	} {
		if got := rec.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
}
