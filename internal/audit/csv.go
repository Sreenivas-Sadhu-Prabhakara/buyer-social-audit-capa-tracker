package audit

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Exports.
//
// THE COLUMN LAYOUT BELOW IS THIS TOOL'S OWN WORKING LAYOUT. It is not any
// audit scheme's prescribed format, it is not a CAP template any brand issues,
// and no auditor has asked for it. SMETA, amfori BSCI, WRAP and SA8000 each
// have their own corrective-action plan formats, which are their owners'
// property and are not reproduced here. If your buyer sent you a CAP
// spreadsheet, their columns are the ones to fill in; this export is for your
// own records and for pasting into theirs.
//
// Every layout in this tool is in this one file. If a column has to change, it
// changes here and nowhere else.
//
// Filenames are fixed strings. Nothing from the data — no factory name, no
// buyer, and above all nothing identifying a worker — is ever put into an
// export filename. See README, "What a copy of this file would expose".

// Export filenames, fixed, carrying nothing from the data.
const (
	VaultCSVName      = "evidence-vault.csv"
	CAPACSVName       = "corrective-actions.csv"
	AssessmentCSVName = "self-assessment.csv"
	LedgerCSVName     = "capa-ledger-trail.csv"
)

// writeCaveat puts the honesty line at the top of every export, as a row of
// its own, so a sheet that is forwarded on carries it.
func writeCaveat(w *csv.Writer, what string) error {
	if err := w.Write([]string{"# " + what + " — this tool's own working layout, not any audit scheme's prescribed format"}); err != nil {
		return err
	}
	return w.Write([]string{"# " + TheCaveat})
}

// WriteVaultCSV exports the evidence vault as read on a day.
func WriteVaultCSV(out io.Writer, readings []DocReading, asOf Date) error {
	w := csv.NewWriter(out)
	if err := writeCaveat(w, "Evidence vault as of "+asOf.String()); err != nil {
		return err
	}
	if err := w.Write([]string{
		"key", "label", "category", "required", "sensitive", "status",
		"status_label", "basis", "dates_confirmed", "issued_on", "validity_months",
		"effective_expiry", "days_left", "days_expired", "blocking", "where_kept",
		"coverage_note", "content_sha256", "recorded_at",
	}); err != nil {
		return err
	}
	for _, r := range readings {
		d := r.Document
		validity := ""
		if d.ValidityMonths > 0 {
			validity = strconv.Itoa(d.ValidityMonths)
		}
		daysLeft := ""
		if r.Status == StatusRecorded || r.Status == StatusExpiringSoon {
			daysLeft = strconv.Itoa(r.DaysLeft)
		}
		daysExpired := ""
		if r.Status == StatusExpired {
			daysExpired = strconv.Itoa(r.DaysElapsed)
		}
		if err := w.Write([]string{
			d.Key, d.Label, d.Category, yesNo(d.Required), yesNo(d.Sensitive), string(r.Status),
			r.Label, r.Basis, yesNo(d.Confirmed), d.IssuedOn.String(), validity,
			r.EffectiveExpiry.String(), daysLeft, daysExpired, yesNo(r.Blocking), d.Locator,
			d.Coverage, d.ContentSHA256, d.RecordedAt,
		}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

// WriteCAPACSV exports the corrective actions as derived on a day.
func WriteCAPACSV(out io.Writer, capas []CAPA, asOf Date) error {
	w := csv.NewWriter(out)
	if err := writeCaveat(w, "Corrective actions as of "+asOf.String()); err != nil {
		return err
	}
	if err := w.Write([]string{
		"id", "finding_ref", "title", "owner", "severity", "due_on", "state",
		"state_label", "basis", "claimed_closed_on", "recorded_closed_at",
		"evidence_refs", "evidence_count", "verified_internally",
		"confirmed_by_auditor", "overdue", "days_overdue", "reopened_times", "entries",
	}); err != nil {
		return err
	}
	for _, c := range capas {
		daysOverdue := ""
		if c.Overdue {
			daysOverdue = strconv.Itoa(c.DaysOverdue)
		}
		if err := w.Write([]string{
			c.ID, c.Finding, c.Title, c.Owner, string(c.Severity), c.DueOn.String(), string(c.State),
			c.Label, c.Basis, c.ClaimedClosedOn.String(), c.RecordedClosedAt,
			strings.Join(c.EvidenceKeys, " "), strconv.Itoa(len(c.EvidenceKeys)), yesNo(c.VerifiedInternally),
			"no", yesNo(c.Overdue), daysOverdue, strconv.Itoa(c.Reopens), strconv.Itoa(len(c.Trail)),
		}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

// WriteAssessmentCSV exports the self-assessment.
//
// The requirement text in these rows is the factory's own transcription of the
// code its customer sent it. Where that code is a proprietary document, the
// export is as restricted as the document is: it is for the factory and its
// customer, not for publication.
func WriteAssessmentCSV(out io.Writer, findings []Finding, code LoadedCode, asOf Date) error {
	w := csv.NewWriter(out)
	title := code.Title
	if title == "" {
		title = "(no code title recorded)"
	}
	if err := writeCaveat(w, fmt.Sprintf("Self-assessment against %s — %s, version %s — as of %s",
		code.Scheme.Label(), title, orNone(code.Version), asOf)); err != nil {
		return err
	}
	if err := w.Write([]string{"# the requirement text below is this factory's own summary of the code its customer sent it, not a reproduction of that code"}); err != nil {
		return err
	}
	if err := w.Write([]string{
		"id", "section", "ref", "requirement_summary", "answer", "answer_label",
		"severity", "basis", "confirmed_by_auditor", "reason", "evidence_refs",
		"assessed_on", "corrective_action_raised",
	}); err != nil {
		return err
	}
	for _, f := range findings {
		q := f.Requirement
		capa := "yes"
		if f.NeedsCAPA {
			capa = "NO — non-conformance with nothing raised against it"
		} else if f.Status != AnswerNonConformance {
			capa = "n/a"
		}
		if err := w.Write([]string{
			q.ID, q.Section, q.Ref, q.Text, string(f.Status), f.Label,
			string(q.Severity), f.Basis, "no", q.Why, strings.Join(q.EvidenceKeys, " "),
			q.AssessedOn.String(), capa,
		}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

// WriteLedgerCSV exports the append-only trail itself, hashes included, so the
// factory can keep a copy outside the tool.
func WriteLedgerCSV(out io.Writer, l *Ledger, verify VerifyResult) error {
	w := csv.NewWriter(out)
	if err := writeCaveat(w, "Corrective-action ledger trail, "+EntryVersion); err != nil {
		return err
	}
	status := "whole"
	if !verify.OK {
		status = fmt.Sprintf("BROKEN at entry %d: %s", verify.BrokenAt, verify.Reason)
	}
	if err := w.Write([]string{"# chain check at export: " + status + "; head hash " + orNone(verify.Head)}); err != nil {
		return err
	}
	if err := w.Write([]string{
		"index", "chain_version", "capa", "kind", "recorded_at_tool_clock",
		"asserted_on_by_author", "author", "text", "finding_ref", "title", "owner",
		"severity", "due_on", "evidence_refs", "supersedes_entry", "prev_hash", "hash",
	}); err != nil {
		return err
	}
	for _, e := range l.Entries {
		supersedes := ""
		if e.Supersedes >= 0 {
			supersedes = strconv.Itoa(e.Supersedes)
		}
		if err := w.Write([]string{
			strconv.Itoa(e.Index), e.Chain, e.CAPA, string(e.Kind), e.RecordedAt,
			e.AssertedOn.String(), e.Author, e.Text, e.Finding, e.Title, e.Owner,
			string(e.Severity), e.DueOn.String(), strings.Join(e.EvidenceKeys, " "),
			supersedes, e.PrevHash, e.Hash,
		}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "(none recorded)"
	}
	return s
}
