package audit

import (
	"encoding/csv"
	"strings"
	"testing"
)

func parse(t *testing.T, raw string) [][]string {
	t.Helper()
	reader := csv.NewReader(strings.NewReader(raw))
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("the export is not valid CSV: %v", err)
	}
	return rows
}

func TestExportFilenamesCarryNothingFromTheData(t *testing.T) {
	// Fixed strings. Nothing about the factory, the buyer, or any worker can
	// reach a filename that ends up in somebody's Downloads folder or an email
	// attachment list.
	for _, name := range []string{VaultCSVName, CAPACSVName, AssessmentCSVName, LedgerCSVName} {
		if strings.ContainsAny(name, " %{}$") {
			t.Errorf("%q looks templated", name)
		}
		if !strings.HasSuffix(name, ".csv") {
			t.Errorf("%q", name)
		}
	}
}

func TestVaultExportSaysItIsThisToolsOwnLayout(t *testing.T) {
	asOf := MustParseDate("2026-12-15")
	readings := []DocReading{
		Read(doc("Fire safety NOC", nil), asOf, Window{}, 60),
		Read(doc("Wage register", func(d *Document) {
			d.Category = "Wages"
			d.Sensitive = true
			d.Locator = "HR cabinet 2"
			d.ExpiresOn = MustParseDate("2026-09-30")
			d.Confirmed = true
		}), asOf, Window{}, 60),
	}
	var out strings.Builder
	if err := WriteVaultCSV(&out, readings, asOf); err != nil {
		t.Fatalf("export: %v", err)
	}
	rows := parse(t, out.String())

	if !strings.Contains(rows[0][0], "this tool's own working layout") {
		t.Errorf("the first row must disclaim the layout, got %q", rows[0][0])
	}
	if !strings.Contains(rows[1][0], "proves nothing to an auditor") {
		t.Errorf("the second row must carry the caveat, got %q", rows[1][0])
	}
	header := rows[2]
	if header[0] != "key" || header[5] != "status" {
		t.Fatalf("unexpected header %v", header)
	}

	// Find the expired row and check the two day columns are kept apart.
	var expired []string
	for _, row := range rows[3:] {
		if row[1] == "Wage register" {
			expired = row
		}
	}
	if expired == nil {
		t.Fatal("the wage register row is not in the export")
	}
	if expired[5] != string(StatusExpired) {
		t.Errorf("status %q, want expired", expired[5])
	}
	if expired[12] != "" {
		t.Errorf("days_left on an expired row is %q; it must be blank, never 0", expired[12])
	}
	if expired[13] != "76" {
		t.Errorf("days_expired %q, want 76", expired[13])
	}

	// And the missing row is exported as missing, not as a blank that reads
	// like a pass.
	var missing []string
	for _, row := range rows[3:] {
		if row[1] == "Fire safety NOC" {
			missing = row
		}
	}
	if missing == nil || missing[5] != string(StatusMissing) {
		t.Fatalf("the missing row exported as %v", missing)
	}
	if missing[7] == "" {
		t.Error("a missing row still has to carry its basis")
	}
	if missing[14] != "yes" {
		t.Errorf("blocking %q, want yes", missing[14])
	}
}

func TestCAPAExportKeepsTheThreeStatesAndNeverClaimsConfirmation(t *testing.T) {
	asOf := MustParseDate("2026-12-15")
	l := &Ledger{}
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryRaised, Title: "fix the rail", Finding: "4.2", Severity: SeverityMajor, DueOn: MustParseDate("2026-12-01"), Supersedes: -1}, "2026-11-20T09:00:00Z")
	mustAppend(t, l, Entry{CAPA: "CA-2", Kind: EntryRaised, Title: "replace the extinguisher", Severity: SeverityMinor, Supersedes: -1}, "2026-11-20T09:00:00Z")
	mustAppend(t, l, Entry{CAPA: "CA-2", Kind: EntryClosureClaimed, AssertedOn: MustParseDate("2026-12-10"), Supersedes: -1}, "2026-12-11T08:00:00Z")

	var out strings.Builder
	if err := WriteCAPACSV(&out, l.Replay(asOf), asOf); err != nil {
		t.Fatalf("export: %v", err)
	}
	rows := parse(t, out.String())
	header := rows[2]
	col := map[string]int{}
	for i, h := range header {
		col[h] = i
	}
	for _, needed := range []string{"state", "claimed_closed_on", "recorded_closed_at", "evidence_count", "confirmed_by_auditor"} {
		if _, ok := col[needed]; !ok {
			t.Fatalf("the export has no %q column", needed)
		}
	}
	for _, row := range rows[3:] {
		if row[col["confirmed_by_auditor"]] != "no" {
			t.Errorf("%s: confirmed_by_auditor is %q; this tool never confirms anything", row[0], row[col["confirmed_by_auditor"]])
		}
		switch row[0] {
		case "CA-1":
			if row[col["state"]] != string(CAPAOpen) || row[col["overdue"]] != "yes" {
				t.Errorf("CA-1 exported as %q / overdue %q", row[col["state"]], row[col["overdue"]])
			}
		case "CA-2":
			if row[col["state"]] != string(CAPAClosedWithoutEvidence) {
				t.Errorf("CA-2 exported as %q, want closedWithoutEvidence", row[col["state"]])
			}
			if row[col["evidence_count"]] != "0" {
				t.Errorf("evidence count %q", row[col["evidence_count"]])
			}
			if row[col["claimed_closed_on"]] == row[col["recorded_closed_at"]] {
				t.Error("the asserted date and the recording clock exported as the same value")
			}
		}
	}
}

func TestAssessmentExportNamesTheLoadedCodeAndTheTranscription(t *testing.T) {
	asOf := MustParseDate("2026-12-15")
	code := LoadedCode{Scheme: SchemeSMETA, Title: "buyer's code pack", Version: "2026-A"}
	findings := []Finding{
		Assess(req(func(q *Requirement) { q.ID = "a"; q.Answer = AnswerNonConformance; q.Severity = SeverityMajor }), false),
		Assess(req(func(q *Requirement) { q.ID = "b" }), false),
	}
	var out strings.Builder
	if err := WriteAssessmentCSV(&out, findings, code, asOf); err != nil {
		t.Fatalf("export: %v", err)
	}
	rows := parse(t, out.String())
	if !strings.Contains(rows[0][0], "SMETA / Sedex") || !strings.Contains(rows[0][0], "2026-A") {
		t.Errorf("the header must name the code and version the answers are against: %q", rows[0][0])
	}
	if !strings.Contains(rows[2][0], "not a reproduction of that code") {
		t.Errorf("the export must say the text is the factory's own summary: %q", rows[2][0])
	}
	header := rows[3]
	col := map[string]int{}
	for i, h := range header {
		col[h] = i
	}
	for _, row := range rows[4:] {
		if row[col["confirmed_by_auditor"]] != "no" {
			t.Errorf("%s: confirmed_by_auditor %q", row[0], row[col["confirmed_by_auditor"]])
		}
		switch row[0] {
		case "a":
			if !strings.Contains(row[col["corrective_action_raised"]], "NO") {
				t.Errorf("an uncovered non-conformance exported as %q", row[col["corrective_action_raised"]])
			}
		case "b":
			if row[col["answer"]] != string(AnswerNotAssessed) {
				t.Errorf("an unanswered requirement exported as %q", row[col["answer"]])
			}
		}
	}
}

func TestLedgerExportCarriesTheChainCheck(t *testing.T) {
	l := &Ledger{}
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryRaised, Title: "fix the rail", Severity: SeverityMajor, Supersedes: -1}, "2026-11-20T09:00:00Z")
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryNote, Text: "parts ordered", Supersedes: -1}, "2026-11-25T08:00:00Z")

	var out strings.Builder
	if err := WriteLedgerCSV(&out, l, l.Verify()); err != nil {
		t.Fatalf("export: %v", err)
	}
	rows := parse(t, out.String())
	if !strings.Contains(rows[2][0], "chain check at export: whole") {
		t.Errorf("the export must state the chain check, got %q", rows[2][0])
	}
	if !strings.Contains(rows[2][0], l.Entries[1].Hash) {
		t.Error("the export must carry the head hash so the factory can pin the trail")
	}
	header := rows[3]
	if header[4] != "recorded_at_tool_clock" || header[5] != "asserted_on_by_author" {
		t.Errorf("the two clocks must be labelled for what they are: %v", header[4:6])
	}

	// A broken chain is reported as broken, loudly, in the export itself.
	l.Entries[1].Text = "parts never ordered"
	var broken strings.Builder
	if err := WriteLedgerCSV(&broken, l, l.Verify()); err != nil {
		t.Fatalf("export: %v", err)
	}
	if !strings.Contains(broken.String(), "BROKEN at entry 1") {
		t.Error("an edited ledger must export with its chain check failing, not silently")
	}
}
