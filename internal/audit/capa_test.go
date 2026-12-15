package audit

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func at(iso string) time.Time {
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		panic(err)
	}
	return t
}

// raise opens an action and returns the ledger, so each test starts from the
// same place.
func raise(t *testing.T, id string) *Ledger {
	t.Helper()
	l := &Ledger{}
	_, err := l.Append(Entry{
		CAPA:       id,
		Kind:       EntryRaised,
		Title:      "Guard rail missing on the cutting table",
		Finding:    "4.2",
		Owner:      "Maintenance",
		Severity:   SeverityMajor,
		DueOn:      MustParseDate("2026-12-31"),
		Author:     "Compliance manager",
		AssertedOn: MustParseDate("2026-11-20"),
		Supersedes: -1,
	}, at("2026-11-20T09:00:00Z"))
	if err != nil {
		t.Fatalf("raising: %v", err)
	}
	return l
}

// The three states are three different claims. Collapsing the last two is the
// bug this tool exists to prevent.

func TestCAPAOpen(t *testing.T) {
	l := raise(t, "CA-1")
	capas := l.Replay(MustParseDate("2026-12-01"))
	if len(capas) != 1 {
		t.Fatalf("%d actions, want 1", len(capas))
	}
	c := capas[0]
	if c.State != CAPAOpen {
		t.Fatalf("state %q, want open", c.State)
	}
	if c.Title != "Guard rail missing on the cutting table" || c.Owner != "Maintenance" || c.Severity != SeverityMajor {
		t.Errorf("the raised values did not survive the replay: %+v", c)
	}
	if c.DueOn.String() != "2026-12-31" {
		t.Errorf("due on %q", c.DueOn)
	}
	if c.Overdue {
		t.Error("not overdue on 1 December")
	}
	if c.Confirmed {
		t.Error("nothing in this tool is ever auditor-confirmed")
	}
	if !strings.Contains(c.Basis, "confirmed by nobody outside this factory") {
		t.Errorf("basis %q must say nobody outside confirmed it", c.Basis)
	}
}

func TestCAPAOverdue(t *testing.T) {
	l := raise(t, "CA-1")
	c := l.Replay(MustParseDate("2027-01-10"))[0]
	if !c.Overdue || c.DaysOverdue != 10 {
		t.Fatalf("overdue %v / %d days, want true / 10", c.Overdue, c.DaysOverdue)
	}
	if !strings.Contains(c.Label, "past its due date") {
		t.Errorf("label %q should say it is past due", c.Label)
	}
	if !strings.Contains(c.Basis, "2026-12-31") {
		t.Errorf("basis %q should name the due date it was measured against", c.Basis)
	}
}

// Closed with nothing behind it is NOT closed with evidence, and the tool says
// so in those words.
func TestCAPAClosedWithoutEvidence(t *testing.T) {
	l := raise(t, "CA-1")
	if _, err := l.Append(Entry{
		CAPA: "CA-1", Kind: EntryClosureClaimed, Author: "Maintenance",
		AssertedOn: MustParseDate("2026-12-10"), Text: "rail fitted", Supersedes: -1,
	}, at("2026-12-11T08:00:00Z")); err != nil {
		t.Fatalf("claiming closure: %v", err)
	}

	c := l.Replay(MustParseDate("2026-12-15"))[0]
	if c.State != CAPAClosedWithoutEvidence {
		t.Fatalf("state %q, want %q", c.State, CAPAClosedWithoutEvidence)
	}
	if !strings.Contains(c.Label, "NO evidence") {
		t.Errorf("label %q has to say there is no evidence", c.Label)
	}
	if c.Colour == "green" {
		t.Error("closed with no evidence is not green")
	}
	if !strings.Contains(c.Basis, "nothing to look at") {
		t.Errorf("basis %q should say an auditor has nothing to look at", c.Basis)
	}
	// The asserted closure date and the tool's recording clock are separate.
	if c.ClaimedClosedOn.String() != "2026-12-10" {
		t.Errorf("claimed closure date %q, want 2026-12-10", c.ClaimedClosedOn)
	}
	if c.RecordedClosedAt != "2026-12-11T08:00:00Z" {
		t.Errorf("recorded at %q, want the tool's own clock 2026-12-11T08:00:00Z", c.RecordedClosedAt)
	}
	if c.ClaimedClosedOn.String() == c.RecordedClosedAt {
		t.Error("the asserted date and the recording time must not be the same field")
	}
}

func TestCAPAClosedWithEvidence(t *testing.T) {
	l := raise(t, "CA-1")
	if _, err := l.Append(Entry{
		CAPA: "CA-1", Kind: EntryClosureClaimed, Author: "Maintenance",
		AssertedOn: MustParseDate("2026-12-10"), EvidenceKeys: []string{"doc-7"}, Supersedes: -1,
	}, at("2026-12-11T08:00:00Z")); err != nil {
		t.Fatalf("claiming closure: %v", err)
	}
	c := l.Replay(MustParseDate("2026-12-15"))[0]
	if c.State != CAPAClosedWithEvidence {
		t.Fatalf("state %q, want %q", c.State, CAPAClosedWithEvidence)
	}
	if len(c.EvidenceKeys) != 1 || c.EvidenceKeys[0] != "doc-7" {
		t.Errorf("evidence keys %v", c.EvidenceKeys)
	}
}

// Evidence attached after the closure claim still counts, because the state is
// derived at the end of the replay rather than written down when the claim
// arrived.
func TestEvidenceAttachedAfterClosureUpgradesTheState(t *testing.T) {
	l := raise(t, "CA-1")
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryClosureClaimed, AssertedOn: MustParseDate("2026-12-10"), Supersedes: -1}, "2026-12-11T08:00:00Z")
	if got := l.Replay(MustParseDate("2026-12-15"))[0].State; got != CAPAClosedWithoutEvidence {
		t.Fatalf("state %q before the evidence, want closedWithoutEvidence", got)
	}
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryEvidence, EvidenceKeys: []string{"doc-7", "doc-8"}, Supersedes: -1}, "2026-12-12T08:00:00Z")
	c := l.Replay(MustParseDate("2026-12-15"))[0]
	if c.State != CAPAClosedWithEvidence {
		t.Fatalf("state %q after the evidence, want closedWithEvidence", c.State)
	}
	if len(c.EvidenceKeys) != 2 {
		t.Errorf("%d evidence keys, want 2", len(c.EvidenceKeys))
	}
}

func TestReopenClearsTheClosure(t *testing.T) {
	l := raise(t, "CA-1")
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryClosureClaimed, AssertedOn: MustParseDate("2026-12-10"), EvidenceKeys: []string{"doc-7"}, Supersedes: -1}, "2026-12-11T08:00:00Z")
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryReopened, Text: "the rail came off again", Supersedes: -1}, "2026-12-14T08:00:00Z")

	c := l.Replay(MustParseDate("2026-12-15"))[0]
	if c.State != CAPAOpen {
		t.Fatalf("state %q, want open again", c.State)
	}
	if !c.ClaimedClosedOn.Zero() || c.RecordedClosedAt != "" {
		t.Error("reopening has to clear the closure claim")
	}
	if c.Reopens != 1 || !strings.Contains(c.Label, "reopened 1 time") {
		t.Errorf("reopens %d, label %q", c.Reopens, c.Label)
	}
	if c.VerifiedInternally {
		t.Error("reopening clears an internal verification too")
	}
}

func TestInternalVerificationIsNeverAnAuditorsVerdict(t *testing.T) {
	l := raise(t, "CA-1")
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryClosureClaimed, AssertedOn: MustParseDate("2026-12-10"), EvidenceKeys: []string{"doc-7"}, Supersedes: -1}, "2026-12-11T08:00:00Z")
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryVerifiedInternally, Author: "HR manager", Supersedes: -1}, "2026-12-12T08:00:00Z")

	c := l.Replay(MustParseDate("2026-12-15"))[0]
	if !c.VerifiedInternally {
		t.Fatal("the internal verification was not recorded")
	}
	if c.Confirmed {
		t.Fatal("an internal verification must never set the auditor-confirmed flag")
	}
	if !strings.Contains(c.Basis, "not an auditor's verification") {
		t.Errorf("basis %q must say what an internal verification is not", c.Basis)
	}
}

// ---------- append-only ----------

func TestThereIsNoEditPath(t *testing.T) {
	// This is a structural test, not a behavioural one: it documents that the
	// ledger's only mutating method is Append. If somebody adds an Update or a
	// Delete, the compiler will not complain, but the design has changed and
	// this test is where the argument has to be had.
	l := raise(t, "CA-1")
	before := l.Entries[0]
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryNote, Text: "parts ordered", Supersedes: -1}, "2026-11-25T08:00:00Z")
	if l.Entries[0].Hash != before.Hash || l.Entries[0].Text != before.Text || l.Entries[0].RecordedAt != before.RecordedAt {
		t.Fatal("appending changed an entry already in the ledger")
	}
	if len(l.Entries) != 2 {
		t.Fatalf("%d entries, want 2 — an append adds, it never replaces", len(l.Entries))
	}
}

func TestCorrectionSupersedesRatherThanOverwrites(t *testing.T) {
	l := raise(t, "CA-1")
	// The due date was typed wrongly. The fix is a new entry, not an edit.
	mustAppend(t, l, Entry{
		CAPA: "CA-1", Kind: EntryCorrection, Supersedes: 0,
		Text:  "the due date was typed as 31 December; the buyer's deadline is 15 December",
		Title: "Guard rail missing on the cutting table", Owner: "Maintenance",
		Severity: SeverityMajor, Finding: "4.2", DueOn: MustParseDate("2026-12-15"),
		Author: "Compliance manager",
	}, "2026-11-21T10:00:00Z")

	if len(l.Entries) != 2 {
		t.Fatalf("%d entries, want 2 — the original stays", len(l.Entries))
	}
	c := l.Replay(MustParseDate("2026-12-20"))[0]
	if c.DueOn.String() != "2026-12-15" {
		t.Errorf("due on %q, want the corrected 2026-12-15", c.DueOn)
	}
	if len(c.Trail) != 2 {
		t.Fatalf("%d trail entries, want 2", len(c.Trail))
	}
	if !c.Trail[0].Superseded || c.Trail[0].SupersededBy != 1 {
		t.Errorf("the original should be marked superseded by entry 1, got %+v", c.Trail[0])
	}
	if c.Trail[1].Superseded {
		t.Error("the correction itself is not superseded")
	}
	if !c.Overdue {
		t.Error("the corrected due date is in the past on 20 December, so it is overdue")
	}
}

// A correction REPLACES the entry it supersedes. A half-filled correction
// against a raised entry would blank a due date nobody meant to touch, so it is
// refused rather than applied.
func TestPartialCorrectionIsRefusedRatherThanBlankingTheRecord(t *testing.T) {
	l := raise(t, "CA-1")
	_, err := l.Append(Entry{
		CAPA: "CA-1", Kind: EntryCorrection, Supersedes: 0,
		Text: "owner was wrong", Owner: "Production",
	}, at("2026-11-21T10:00:00Z"))
	if err == nil {
		t.Fatal("a correction with no title would have blanked the action's title; it must be refused")
	}
	if !strings.Contains(err.Error(), "in full") {
		t.Errorf("error %q should explain that a correction replaces the entry in full", err)
	}
	// The action is untouched.
	if l.Replay(MustParseDate("2026-12-01"))[0].Owner != "Maintenance" {
		t.Error("the refused correction changed the action anyway")
	}
}

func TestFullCorrectionCarriesEverythingOver(t *testing.T) {
	l := raise(t, "CA-1")
	mustAppend(t, l, Entry{
		CAPA: "CA-1", Kind: EntryCorrection, Supersedes: 0,
		Text: "owner was wrong", Owner: "Production",
		Title: "Guard rail missing on the cutting table", Finding: "4.2",
		Severity: SeverityMajor, DueOn: MustParseDate("2026-12-31"),
	}, "2026-11-21T10:00:00Z")
	c := l.Replay(MustParseDate("2026-12-01"))[0]
	if c.Owner != "Production" {
		t.Errorf("owner %q, want the corrected Production", c.Owner)
	}
	if c.Title == "" || c.Severity != SeverityMajor || c.DueOn.String() != "2026-12-31" {
		t.Errorf("the carried-over fields did not survive: %+v", c)
	}
}

func TestAClosureClaimCannotBeCorrectedAway(t *testing.T) {
	l := raise(t, "CA-1")
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryClosureClaimed, AssertedOn: MustParseDate("2026-12-10"), Supersedes: -1}, "2026-12-11T08:00:00Z")
	_, err := l.Append(Entry{CAPA: "CA-1", Kind: EntryCorrection, Supersedes: 1, Text: "it was not really closed"}, at("2026-12-12T08:00:00Z"))
	if err == nil || !strings.Contains(err.Error(), "reopen the action") {
		t.Fatalf("a closure claim must be withdrawn by reopening, not corrected away; got %v", err)
	}
}

func TestANoteCanBeCorrected(t *testing.T) {
	l := raise(t, "CA-1")
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryNote, Text: "parts ordered on the 3rd", Supersedes: -1}, "2026-11-25T08:00:00Z")
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryCorrection, Supersedes: 1, Text: "the parts were ordered on the 5th, not the 3rd"}, "2026-11-26T08:00:00Z")
	c := l.Replay(MustParseDate("2026-12-01"))[0]
	if c.Title == "" || c.Owner != "Maintenance" {
		t.Errorf("correcting a note disturbed the action itself: %+v", c)
	}
	if len(c.Trail) != 3 || !c.Trail[1].Superseded {
		t.Errorf("the corrected note should still be in the trail, marked superseded: %+v", c.Trail)
	}
}

func TestCorrectionNeedsAValidTarget(t *testing.T) {
	l := raise(t, "CA-1")
	cases := []struct {
		name  string
		entry Entry
		want  string
	}{
		{"no target", Entry{CAPA: "CA-1", Kind: EntryCorrection, Supersedes: -1, Text: "x"}, "supersedes"},
		{"out of range", Entry{CAPA: "CA-1", Kind: EntryCorrection, Supersedes: 9, Text: "x"}, "not an entry"},
		{"no text", Entry{CAPA: "CA-1", Kind: EntryCorrection, Supersedes: 0, Title: "x"}, "what was wrong"},
	}
	for _, c := range cases {
		if _, err := l.Append(c.entry, at("2026-11-22T08:00:00Z")); err == nil {
			t.Errorf("%s: expected an error", c.name)
		} else if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %q does not mention %q", c.name, err, c.want)
		}
	}
}

func TestOnlyACorrectionSupersedes(t *testing.T) {
	l := raise(t, "CA-1")
	_, err := l.Append(Entry{CAPA: "CA-1", Kind: EntryNote, Text: "x", Supersedes: 0}, at("2026-11-22T08:00:00Z"))
	if err == nil || !strings.Contains(err.Error(), "only a correction") {
		t.Fatalf("a note that supersedes should be refused, got %v", err)
	}
}

// Back-dating. The recording clock is the tool's; the asserted date is the
// author's and may not be in the future.
func TestRecordingClockIsNotSettable(t *testing.T) {
	l := &Ledger{}
	saved, err := l.Append(Entry{
		CAPA: "CA-1", Kind: EntryRaised, Title: "x", Supersedes: -1,
		// All of these are ignored.
		Index: 99, Chain: "forged-v9", RecordedAt: "1999-01-01T00:00:00Z",
		PrevHash: "deadbeef", Hash: "deadbeef",
	}, at("2026-11-20T09:00:00Z"))
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	if saved.RecordedAt != "2026-11-20T09:00:00Z" {
		t.Errorf("recorded at %q — the caller back-dated the entry", saved.RecordedAt)
	}
	if saved.Index != 0 {
		t.Errorf("index %d, want 0", saved.Index)
	}
	if saved.Chain != EntryVersion {
		t.Errorf("chain %q, want %q", saved.Chain, EntryVersion)
	}
	if saved.PrevHash != "" {
		t.Errorf("prev hash %q, want empty on the first entry", saved.PrevHash)
	}
	if saved.Hash == "deadbeef" || len(saved.Hash) != 64 {
		t.Errorf("hash %q was not recomputed", saved.Hash)
	}
}

func TestAssertedDateMayBePastButNotFuture(t *testing.T) {
	l := raise(t, "CA-1")
	// The past is fine: the fix happened before anybody typed it in.
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryNote, Text: "fitted on the 3rd", AssertedOn: MustParseDate("2026-11-03"), Supersedes: -1}, "2026-11-25T08:00:00Z")

	_, err := l.Append(Entry{
		CAPA: "CA-1", Kind: EntryClosureClaimed, AssertedOn: MustParseDate("2027-01-01"), Supersedes: -1,
	}, at("2026-11-25T08:00:00Z"))
	if err == nil || !strings.Contains(err.Error(), "in the future") {
		t.Fatalf("a closure asserted in the future should be refused, got %v", err)
	}
}

func TestEntryValidation(t *testing.T) {
	l := raise(t, "CA-1")
	cases := []struct {
		name  string
		entry Entry
		want  string
	}{
		{"no capa", Entry{Kind: EntryNote, Text: "x", Supersedes: -1}, "which corrective action"},
		{"bad kind", Entry{CAPA: "CA-1", Kind: "invented", Supersedes: -1}, "not an entry kind"},
		{"empty note", Entry{CAPA: "CA-1", Kind: EntryNote, Supersedes: -1}, "says nothing"},
		{"evidence with no keys", Entry{CAPA: "CA-1", Kind: EntryEvidence, Supersedes: -1}, "at least one vault reference"},
		{"reopen with no reason", Entry{CAPA: "CA-1", Kind: EntryReopened, Supersedes: -1}, "why"},
		{"raised twice", Entry{CAPA: "CA-1", Kind: EntryRaised, Title: "x", Supersedes: -1}, "already been raised"},
		{"note on nothing", Entry{CAPA: "CA-9", Kind: EntryNote, Text: "x", Supersedes: -1}, "not been raised yet"},
		{"raised with no title", Entry{CAPA: "CA-2", Kind: EntryRaised, Supersedes: -1}, "one line"},
	}
	for _, c := range cases {
		if _, err := l.Append(c.entry, at("2026-11-25T08:00:00Z")); err == nil {
			t.Errorf("%s: expected an error", c.name)
		} else if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %q does not mention %q", c.name, err, c.want)
		}
	}
}

// ---------- the hash chain ----------

func TestVerifyWholeChain(t *testing.T) {
	l := raise(t, "CA-1")
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryNote, Text: "parts ordered", Supersedes: -1}, "2026-11-25T08:00:00Z")
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryClosureClaimed, AssertedOn: MustParseDate("2026-12-10"), EvidenceKeys: []string{"doc-7"}, Supersedes: -1}, "2026-12-11T08:00:00Z")

	v := l.Verify()
	if !v.OK || v.BrokenAt != -1 {
		t.Fatalf("a fresh chain did not verify: %+v", v)
	}
	if v.Checked != 3 || v.Entries != 3 {
		t.Errorf("checked %d of %d, want 3 of 3", v.Checked, v.Entries)
	}
	if v.Head != l.Entries[2].Hash {
		t.Errorf("head %q, want the last entry's hash", v.Head)
	}
	// Each entry points at the one before it.
	for i := 1; i < len(l.Entries); i++ {
		if l.Entries[i].PrevHash != l.Entries[i-1].Hash {
			t.Errorf("entry %d does not point at entry %d", i, i-1)
		}
	}
}

func TestEmptyLedgerVerifiesAndSaysItIsEmpty(t *testing.T) {
	v := (&Ledger{}).Verify()
	if !v.OK {
		t.Error("an empty ledger is not a broken one")
	}
	if !strings.Contains(v.Reason, "empty") {
		t.Errorf("reason %q should say it is empty rather than imply a clean trail", v.Reason)
	}
}

// The test that earns the words "tamper-evident": serialise the ledger, change
// one field inside it the way somebody editing the data file would, read it
// back, and check Verify names the entry.
func TestVerifyNamesTheEntryThatWasEdited(t *testing.T) {
	l := raise(t, "CA-1")
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryNote, Text: "parts ordered", Supersedes: -1}, "2026-11-25T08:00:00Z")
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryClosureClaimed, AssertedOn: MustParseDate("2026-12-10"), Supersedes: -1}, "2026-12-11T08:00:00Z")

	raw, err := json.Marshal(l)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	// Somebody decides the closure "really" happened earlier.
	edited := strings.Replace(string(raw), `"2026-12-10"`, `"2026-11-25"`, 1)
	if edited == string(raw) {
		t.Fatal("the test did not actually change anything")
	}

	var reloaded Ledger
	if err := json.Unmarshal([]byte(edited), &reloaded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	v := reloaded.Verify()
	if v.OK {
		t.Fatal("a ledger with an edited entry verified as whole")
	}
	if v.BrokenAt != 2 {
		t.Errorf("broken at %d, want 2 — the entry that was edited", v.BrokenAt)
	}
	if !strings.Contains(v.Reason, "entry 2") || !strings.Contains(v.Reason, "changed since it was recorded") {
		t.Errorf("reason %q does not name the entry and what happened to it", v.Reason)
	}
}

func TestVerifyCatchesARemovedEntry(t *testing.T) {
	l := raise(t, "CA-1")
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryNote, Text: "a", Supersedes: -1}, "2026-11-25T08:00:00Z")
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryNote, Text: "b", Supersedes: -1}, "2026-11-26T08:00:00Z")

	// The middle entry is deleted — the classic "that note was embarrassing".
	cut := &Ledger{Entries: []Entry{l.Entries[0], l.Entries[2]}}
	v := cut.Verify()
	if v.OK {
		t.Fatal("a ledger with an entry cut out verified as whole")
	}
	if v.BrokenAt != 1 {
		t.Errorf("broken at %d, want 1", v.BrokenAt)
	}
	if !strings.Contains(v.Reason, "removed or reordered") {
		t.Errorf("reason %q should say an entry was removed or reordered", v.Reason)
	}
}

func TestVerifyCatchesACutChain(t *testing.T) {
	l := raise(t, "CA-1")
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryNote, Text: "a", Supersedes: -1}, "2026-11-25T08:00:00Z")
	// Re-point the second entry at nothing, keeping its own hash consistent
	// with the new prev — which is exactly what a careful forger would do.
	l.Entries[1].PrevHash = ""
	l.Entries[1].Hash = hashOf(l.Entries[1])
	v := l.Verify()
	if v.OK {
		t.Fatal("a cut chain verified as whole")
	}
	if v.BrokenAt != 1 || !strings.Contains(v.Reason, "chain is cut") {
		t.Errorf("verify said %+v, want a cut chain at entry 1", v)
	}
}

// The version tag is what lets a later build add a field without every chain
// in the field verifying as broken.
func TestCanonicalFormIsVersionTagged(t *testing.T) {
	l := raise(t, "CA-1")
	e := l.Entries[0]
	if e.Chain != EntryVersion {
		t.Fatalf("chain tag %q, want %q", e.Chain, EntryVersion)
	}
	if !strings.HasPrefix(canonical(e), EntryVersion) {
		t.Error("the version tag is not part of the hashed bytes, so a future field would silently break old chains")
	}
	// Changing the tag changes the hash, which is the whole mechanism.
	other := e
	other.Chain = "social-audit-capa-v2"
	if hashOf(other) == hashOf(e) {
		t.Error("the version tag does not affect the hash")
	}
}

// A field value containing the separator must not be able to impersonate the
// next field.
func TestCanonicalFormResistsFieldSmuggling(t *testing.T) {
	a := Entry{CAPA: "CA-1", Kind: EntryNote, Author: "A", Text: "B"}
	b := Entry{CAPA: "CA-1", Kind: EntryNote, Author: "A\x1fB", Text: ""}
	if hashOf(a) == hashOf(b) {
		t.Error("two different entries hash the same; the canonical form can be smuggled through")
	}
}

// ---------- tallies ----------

func TestTallyKeepsTheThreeClosureStatesApart(t *testing.T) {
	asOf := MustParseDate("2027-01-10")
	l := &Ledger{}
	build := func(id string, closed bool, evidence bool, due string, sev Severity) {
		t.Helper()
		mustAppend(t, l, Entry{CAPA: id, Kind: EntryRaised, Title: id, Severity: sev, DueOn: MustParseDate(due), Supersedes: -1}, "2026-11-20T09:00:00Z")
		if !closed {
			return
		}
		keys := []string(nil)
		if evidence {
			keys = []string{"doc-1"}
		}
		mustAppend(t, l, Entry{CAPA: id, Kind: EntryClosureClaimed, AssertedOn: MustParseDate("2026-12-10"), EvidenceKeys: keys, Supersedes: -1}, "2026-12-11T08:00:00Z")
	}
	build("CA-1", false, false, "2026-12-31", SeverityCritical) // open, overdue
	build("CA-2", false, false, "2027-03-01", SeverityMajor)    // open, in time
	build("CA-3", true, true, "2026-12-31", SeverityMinor)      // closed with evidence
	build("CA-4", true, false, "2026-12-31", SeverityMajor)     // closed, nothing behind it

	tl := TallyCAPAs(l.Replay(asOf))
	if tl.Total != 4 {
		t.Fatalf("total %d, want 4", tl.Total)
	}
	if tl.Open != 2 || tl.OpenOverdue != 1 {
		t.Errorf("open %d / overdue %d, want 2 / 1", tl.Open, tl.OpenOverdue)
	}
	if tl.ClosedWithEvidence != 1 {
		t.Errorf("closed with evidence %d, want 1", tl.ClosedWithEvidence)
	}
	if tl.ClosedWithoutEvidence != 1 {
		t.Errorf("closed without evidence %d, want 1", tl.ClosedWithoutEvidence)
	}
	if tl.ClosedWithEvidence+tl.ClosedWithoutEvidence+tl.Open != tl.Total {
		t.Error("the states do not add up to the total")
	}
	if tl.OpenCritical != 1 || tl.OpenMajor != 1 {
		t.Errorf("open critical %d / major %d, want 1 / 1", tl.OpenCritical, tl.OpenMajor)
	}
}

func TestSortPutsOverdueFirstAndClosedWithoutEvidenceAboveClosed(t *testing.T) {
	asOf := MustParseDate("2027-01-10")
	l := &Ledger{}
	mustAppend(t, l, Entry{CAPA: "CA-done", Kind: EntryRaised, Title: "x", Severity: SeverityMinor, Supersedes: -1}, "2026-11-20T09:00:00Z")
	mustAppend(t, l, Entry{CAPA: "CA-done", Kind: EntryClosureClaimed, AssertedOn: MustParseDate("2026-12-10"), EvidenceKeys: []string{"doc-1"}, Supersedes: -1}, "2026-12-11T08:00:00Z")
	mustAppend(t, l, Entry{CAPA: "CA-hollow", Kind: EntryRaised, Title: "x", Severity: SeverityMinor, Supersedes: -1}, "2026-11-20T09:00:00Z")
	mustAppend(t, l, Entry{CAPA: "CA-hollow", Kind: EntryClosureClaimed, AssertedOn: MustParseDate("2026-12-10"), Supersedes: -1}, "2026-12-11T08:00:00Z")
	mustAppend(t, l, Entry{CAPA: "CA-open", Kind: EntryRaised, Title: "x", Severity: SeverityMinor, DueOn: MustParseDate("2027-06-01"), Supersedes: -1}, "2026-11-20T09:00:00Z")
	mustAppend(t, l, Entry{CAPA: "CA-late", Kind: EntryRaised, Title: "x", Severity: SeverityMinor, DueOn: MustParseDate("2026-12-01"), Supersedes: -1}, "2026-11-20T09:00:00Z")

	capas := l.Replay(asOf)
	SortCAPAs(capas)
	want := []string{"CA-late", "CA-open", "CA-hollow", "CA-done"}
	for i, id := range want {
		if capas[i].ID != id {
			t.Errorf("position %d is %q, want %q", i, capas[i].ID, id)
		}
	}
}

func TestEvidenceKeysAreDeduplicated(t *testing.T) {
	l := raise(t, "CA-1")
	mustAppend(t, l, Entry{CAPA: "CA-1", Kind: EntryEvidence, EvidenceKeys: []string{"doc-7", " doc-7 ", "", "doc-8"}, Supersedes: -1}, "2026-12-01T08:00:00Z")
	c := l.Replay(MustParseDate("2026-12-15"))[0]
	if len(c.EvidenceKeys) != 2 {
		t.Fatalf("evidence keys %v, want two distinct ones", c.EvidenceKeys)
	}
}

func mustAppend(t *testing.T, l *Ledger, e Entry, now string) {
	t.Helper()
	if _, err := l.Append(e, at(now)); err != nil {
		t.Fatalf("appending %s/%s: %v", e.CAPA, e.Kind, err)
	}
}
