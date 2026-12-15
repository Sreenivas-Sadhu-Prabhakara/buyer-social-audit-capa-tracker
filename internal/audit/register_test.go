package audit

import (
	"strings"
	"testing"
)

const stamp = "2026-12-15T10:00:00Z"

func TestNewRegisterShipsNothing(t *testing.T) {
	r := New()
	if len(r.Reqs) != 0 {
		t.Errorf("%d requirements shipped; this tool seeds no audit code at all", len(r.Reqs))
	}
	if len(r.Docs) != 0 {
		t.Errorf("%d vault rows shipped", len(r.Docs))
	}
	if len(r.Ledger.Entries) != 0 {
		t.Errorf("%d ledger entries shipped", len(r.Ledger.Entries))
	}
	if r.LeadDays != DefaultLeadDays {
		t.Errorf("lead days %d, want %d", r.LeadDays, DefaultLeadDays)
	}
}

func TestEmptyBoardSaysNothingIsLoaded(t *testing.T) {
	b := New().Readiness(MustParseDate("2026-12-15"))
	if !strings.Contains(b.Headline, "Nothing has been loaded yet") {
		t.Errorf("headline %q", b.Headline)
	}
	if !strings.Contains(b.Headline, "ships no audit code") {
		t.Errorf("the empty headline must say the tool seeds nothing: %q", b.Headline)
	}
	if b.Caveat != TheCaveat {
		t.Error("every board carries the caveat")
	}
}

// Nothing this tool prints may read as a claim that the factory is compliant.
func TestNoBoardEverClaimsCompliance(t *testing.T) {
	r := New()
	r.Code = LoadedCode{Scheme: SchemeSMETA, Title: "buyer's code", Version: "1", Confirmed: true}
	mustPutReq(t, r, Requirement{Ref: "1.1", Section: "Wages", Text: "minimum wage paid", Answer: AnswerConforms, AssessedOn: MustParseDate("2026-12-01")})
	mustPutDoc(t, r, Document{Label: "Wage register", Category: "Wages", Required: true,
		Locator: "HR cabinet 2", ExpiresOn: MustParseDate("2030-01-01"), Confirmed: true})

	b := r.Readiness(MustParseDate("2026-12-15"))
	if len(b.Blocking) != 0 {
		t.Fatalf("expected a clean file, got %v", b.Blocking)
	}
	// Even a clean file is not a pass.
	low := strings.ToLower(b.Headline)
	for _, bad := range []string{"compliant", "certified", "you pass", "audit-ready", "ready for audit"} {
		if strings.Contains(low, bad) {
			t.Errorf("headline claims %q: %q", bad, b.Headline)
		}
	}
	if !strings.Contains(b.Headline, "not a pass") {
		t.Errorf("even a clean file has to say it is not a pass: %q", b.Headline)
	}
	if !strings.Contains(b.Caveat, "proves nothing to an auditor") {
		t.Errorf("caveat %q", b.Caveat)
	}
}

// Every roll-up keeps missing visible, and the headline names it.
func TestBoardNamesMissingEvidenceAsBlocking(t *testing.T) {
	r := New()
	r.Code = LoadedCode{Scheme: SchemeBSCI, Title: "buyer's code", Confirmed: true}
	mustPutDoc(t, r, Document{Label: "Fire safety NOC", Category: "Fire", Required: true})
	mustPutDoc(t, r, Document{Label: "Age proof file", Category: "Child labour", Required: true, Sensitive: true,
		Locator: "HR cabinet 1", ExpiresOn: MustParseDate("2026-06-30"), Confirmed: true})

	b := r.Readiness(MustParseDate("2026-12-15"))
	if b.DocTotal.Missing != 1 || b.DocTotal.RequiredMissing != 1 {
		t.Fatalf("missing %d / required missing %d, want 1 / 1", b.DocTotal.Missing, b.DocTotal.RequiredMissing)
	}
	if b.DocTotal.Sensitive != 1 {
		t.Errorf("sensitive %d, want 1", b.DocTotal.Sensitive)
	}
	joined := strings.Join(b.Blocking, "\n")
	if !strings.Contains(joined, "NOTHING recorded") {
		t.Errorf("the blocking list must name the missing document: %v", b.Blocking)
	}
	if !strings.Contains(joined, "not the same as compliant") {
		t.Errorf("the missing line must say what it is not: %v", b.Blocking)
	}
	if !strings.Contains(joined, "expired") {
		t.Errorf("the blocking list must name the expired document: %v", b.Blocking)
	}
	if strings.Contains(b.Headline, "in order") {
		t.Errorf("headline reads as a pass with two blocking items: %q", b.Headline)
	}
}

func TestBoardNamesUnassessedRequirements(t *testing.T) {
	r := New()
	r.Code = LoadedCode{Scheme: SchemeWRAP, Title: "buyer's code", Confirmed: true}
	mustPutReq(t, r, Requirement{Ref: "1", Section: "Wages", Text: "a"})
	mustPutReq(t, r, Requirement{Ref: "2", Section: "Wages", Text: "b", Answer: AnswerConforms})

	b := r.Readiness(MustParseDate("2026-12-15"))
	if b.ReqTotal.NotAssessed != 1 {
		t.Fatalf("not assessed %d, want 1", b.ReqTotal.NotAssessed)
	}
	joined := strings.Join(b.Blocking, "\n")
	if !strings.Contains(joined, "not been assessed at all") || !strings.Contains(joined, "absence, not a pass") {
		t.Errorf("the blocking list must name the unassessed requirement as an absence: %v", b.Blocking)
	}
}

func TestBoardFlagsAnUnconfirmedCode(t *testing.T) {
	r := New()
	r.Code = LoadedCode{Scheme: SchemeSA8000, Title: "buyer's code", Confirmed: false}
	mustPutReq(t, r, Requirement{Ref: "1", Text: "a", Answer: AnswerConforms})

	b := r.Readiness(MustParseDate("2026-12-15"))
	if !strings.Contains(strings.Join(b.Blocking, "\n"), "marked unconfirmed") {
		t.Errorf("an unconfirmed code has to be flagged on the board, not only in the README: %v", b.Blocking)
	}
}

func TestBoardFlagsClosureWithoutEvidence(t *testing.T) {
	r := New()
	r.Code = LoadedCode{Scheme: SchemeSMETA, Title: "x", Confirmed: true}
	mustAppend(t, &r.Ledger, Entry{CAPA: "CA-1", Kind: EntryRaised, Title: "fix the rail", Finding: "4.2", Severity: SeverityMajor, DueOn: MustParseDate("2026-12-31"), Supersedes: -1}, "2026-11-20T09:00:00Z")
	mustAppend(t, &r.Ledger, Entry{CAPA: "CA-1", Kind: EntryClosureClaimed, AssertedOn: MustParseDate("2026-12-10"), Supersedes: -1}, "2026-12-11T08:00:00Z")

	b := r.Readiness(MustParseDate("2026-12-15"))
	if b.CAPACounts.ClosedWithoutEvidence != 1 {
		t.Fatalf("closed without evidence %d, want 1", b.CAPACounts.ClosedWithoutEvidence)
	}
	joined := strings.Join(b.Blocking, "\n")
	if !strings.Contains(joined, "NO evidence recorded") {
		t.Errorf("the blocking list has to name it: %v", b.Blocking)
	}
	if !strings.Contains(joined, "nothing to look at") {
		t.Errorf("the line should say what it costs at the audit: %v", b.Blocking)
	}
}

// A non-conformance with a corrective action against it is not flagged as
// uncovered; one without is.
func TestFindingsKnowWhetherACorrectiveActionExists(t *testing.T) {
	r := New()
	mustPutReq(t, r, Requirement{Ref: "4.2", Section: "H&S", Text: "guarding", Answer: AnswerNonConformance, Severity: SeverityMajor})
	mustPutReq(t, r, Requirement{Ref: "5.1", Section: "H&S", Text: "exits", Answer: AnswerNonConformance, Severity: SeverityMinor})
	mustAppend(t, &r.Ledger, Entry{CAPA: "CA-1", Kind: EntryRaised, Title: "guarding", Finding: "4.2", Severity: SeverityMajor, Supersedes: -1}, "2026-11-20T09:00:00Z")

	findings := r.Findings(MustParseDate("2026-12-15"))
	byRef := map[string]Finding{}
	for _, f := range findings {
		byRef[f.Requirement.Ref] = f
	}
	if byRef["4.2"].NeedsCAPA {
		t.Error("4.2 has an action raised against it")
	}
	if !byRef["5.1"].NeedsCAPA {
		t.Error("5.1 has nothing raised against it and must be flagged")
	}
	b := r.Readiness(MustParseDate("2026-12-15"))
	if b.ReqTotal.WithoutCAPA != 1 {
		t.Errorf("without CAPA %d, want 1", b.ReqTotal.WithoutCAPA)
	}
}

// A dangling evidence reference is reported loudly rather than dropped.
func TestDeletedVaultRowLeavesALoudDanglingReference(t *testing.T) {
	r := New()
	saved := mustPutDoc(t, r, Document{Label: "Guard rail photo log", Category: "H&S", Locator: "Maintenance file"})
	mustAppend(t, &r.Ledger, Entry{CAPA: "CA-1", Kind: EntryRaised, Title: "fix the rail", Finding: "4.2", Severity: SeverityMajor, Supersedes: -1}, "2026-11-20T09:00:00Z")
	mustAppend(t, &r.Ledger, Entry{CAPA: "CA-1", Kind: EntryClosureClaimed, AssertedOn: MustParseDate("2026-12-10"), EvidenceKeys: []string{saved.Key}, Supersedes: -1}, "2026-12-11T08:00:00Z")

	if !r.RemoveDocument(saved.Key) {
		t.Fatal("the vault row was not removed")
	}
	b := r.Readiness(MustParseDate("2026-12-15"))
	if len(b.Unresolved) != 1 || b.Unresolved[0] != saved.Key {
		t.Fatalf("unresolved %v, want [%s]", b.Unresolved, saved.Key)
	}
	if !strings.Contains(strings.Join(b.Blocking, "\n"), "no longer matches a vault row") {
		t.Errorf("a dangling reference has to be on the blocking list: %v", b.Blocking)
	}
	// The ledger keeps the reference — it cannot be edited.
	if got := b.CAPAs[0].EvidenceKeys; len(got) != 1 {
		t.Errorf("the ledger lost its reference: %v", got)
	}
	// And the action still reads as closed-with-evidence, because that is what
	// the trail says; the dangling reference is reported separately rather
	// than silently downgrading a record nobody changed.
	if b.CAPAs[0].State != CAPAClosedWithEvidence {
		t.Errorf("state %q", b.CAPAs[0].State)
	}
}

func TestStarterRowsAreIdempotentAndReadAsMissing(t *testing.T) {
	r := New()
	first := r.AddStarterRows(stamp)
	if len(first) == 0 {
		t.Fatal("no starting rows were added")
	}
	second := r.AddStarterRows(stamp)
	if len(second) != 0 {
		t.Errorf("pressing the button twice added %d more rows", len(second))
	}
	b := r.Readiness(MustParseDate("2026-12-15"))
	if b.DocTotal.Missing != len(first) {
		t.Errorf("missing %d of %d starting rows; a labelled empty slot is missing, not recorded", b.DocTotal.Missing, len(first))
	}
	if b.DocTotal.RequiredMissing != 0 {
		t.Error("a starting row is not marked required until the factory says its code requires it")
	}
}

func TestPutDocumentStampsTheToolsOwnClock(t *testing.T) {
	r := New()
	saved := mustPutDoc(t, r, Document{Label: "Fire NOC", RecordedAt: "1999-01-01T00:00:00Z"})
	if saved.RecordedAt != stamp {
		t.Errorf("recorded at %q — the caller set the recording clock", saved.RecordedAt)
	}
}

func TestPutDocumentReplacesByKeyAndAddsWithout(t *testing.T) {
	r := New()
	a := mustPutDoc(t, r, Document{Label: "Fire NOC"})
	b := mustPutDoc(t, r, Document{Label: "ESI challan"})
	if a.Key == b.Key {
		t.Fatal("two rows got the same key")
	}
	a.Locator = "Cabinet 3"
	if _, err := r.PutDocument(a, stamp); err != nil {
		t.Fatalf("replacing: %v", err)
	}
	if len(r.Docs) != 2 {
		t.Fatalf("%d rows, want 2 — a replace must not add", len(r.Docs))
	}
	for _, d := range r.Docs {
		if d.Key == a.Key && d.Locator != "Cabinet 3" {
			t.Error("the replacement did not take")
		}
	}
}

func TestNormaliseFillsKeysForAHandEditedFile(t *testing.T) {
	r := &Register{
		Docs: []Document{{Label: "a"}, {Label: "b"}},
		Reqs: []Requirement{{Ref: "1"}},
	}
	r.Normalise()
	seen := map[string]bool{}
	for _, d := range r.Docs {
		if d.Key == "" {
			t.Error("a hand-edited row got no key")
		}
		if seen[d.Key] {
			t.Errorf("duplicate key %q", d.Key)
		}
		seen[d.Key] = true
	}
	if r.Reqs[0].ID == "" || seen[r.Reqs[0].ID] {
		t.Errorf("requirement id %q collides with a vault key or is empty", r.Reqs[0].ID)
	}
	if r.Reqs[0].Answer != AnswerNotAssessed {
		t.Errorf("answer %q, want notAssessed — an unanswered requirement must not default to anything else", r.Reqs[0].Answer)
	}
	if r.Code.Scheme == "" {
		t.Error("the scheme should default to something parseable")
	}
}

func TestSettingsValidation(t *testing.T) {
	r := New()
	r.Window = Window{From: MustParseDate("2027-03-01"), To: MustParseDate("2027-01-01")}
	if err := r.ValidateSettings(); err == nil || !strings.Contains(err.Error(), "before it starts") {
		t.Errorf("a backwards window should be refused, got %v", err)
	}
	r = New()
	r.Code.Scheme = "invented"
	if err := r.ValidateSettings(); err == nil {
		t.Error("an unknown scheme should be refused")
	}
	r = New()
	r.Code.ReceivedOn = AddDays(Today(), 1)
	if err := r.ValidateSettings(); err == nil || !strings.Contains(err.Error(), "in the future") {
		t.Errorf("a code received in the future should be refused, got %v", err)
	}
	r = New()
	r.Factory.Workers = -1
	if err := r.ValidateSettings(); err == nil {
		t.Error("a negative headcount should be refused")
	}
}

func TestBoardIsNotAScore(t *testing.T) {
	// There is no percentage anywhere in a Board, and there must not be: a
	// score is how eleven missing documents become "89 per cent ready".
	r := New()
	r.Code = LoadedCode{Scheme: SchemeSMETA, Title: "x", Confirmed: true}
	for i := 0; i < 9; i++ {
		mustPutReq(t, r, Requirement{Ref: string(rune('a' + i)), Text: "x", Answer: AnswerConforms})
	}
	mustPutReq(t, r, Requirement{Ref: "bad", Text: "x", Answer: AnswerNonConformance, Severity: SeverityCritical})
	b := r.Readiness(MustParseDate("2026-12-15"))
	if strings.Contains(b.Headline, "%") || strings.Contains(b.Headline, "per cent") {
		t.Errorf("the headline carries a score: %q", b.Headline)
	}
	if b.ReqTotal.NonConformance != 1 {
		t.Errorf("the one critical finding was lost among the nine passes")
	}
}

func mustPutDoc(t *testing.T, r *Register, d Document) Document {
	t.Helper()
	saved, err := r.PutDocument(d, stamp)
	if err != nil {
		t.Fatalf("putting %q: %v", d.Label, err)
	}
	return saved
}

func mustPutReq(t *testing.T, r *Register, q Requirement) Requirement {
	t.Helper()
	saved, err := r.PutRequirement(q)
	if err != nil {
		t.Fatalf("putting %q: %v", q.Ref, err)
	}
	return saved
}
