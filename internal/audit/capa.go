package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
)

// The corrective-action ledger.
//
// A CAPA list that can be edited is worth nothing at a follow-up audit,
// because the version an auditor is shown is not the version that existed when
// the action was raised. This ledger is APPEND-ONLY: there is no edit path and
// no delete path, in the domain or in the API. A correction is a NEW entry
// that names the entry it supersedes, and both stay in the trail.
//
// Two clocks, never mixed:
//   - RecordedAt is this tool's own clock at the moment the entry was appended.
//     It cannot be set from a request. It is what makes back-dating impossible.
//   - AssertedOn is the date the author SAYS something happened — "the guard
//     rail went on on the 3rd". It may be in the past; it may not be in the
//     future; and it is labelled as an assertion everywhere it is shown.
//
// The chain of hashes is tamper-EVIDENT, which is a narrow claim and the only
// one made: it will not stop anyone editing the data file, but Verify will
// name the entry where the edit landed. See README.

// EntryVersion tags the canonical form the hash is computed over. It is part
// of the hashed bytes, so a later version of this tool that adds a field to
// Entry must add a NEW version and keep hashing old entries under this one —
// otherwise every chain already in the field would verify as broken.
const EntryVersion = "social-audit-capa-v1"

// EntryKind is what an entry in the trail says.
type EntryKind string

const (
	// EntryRaised opens a corrective action against a finding.
	EntryRaised EntryKind = "raised"
	// EntryNote is progress, in the author's words.
	EntryNote EntryKind = "note"
	// EntryEvidence attaches references to vault rows that evidence the fix.
	EntryEvidence EntryKind = "evidence"
	// EntryClosureClaimed is the factory asserting the action is done. It is
	// a CLAIM. Whether any evidence stands behind it is a separate question
	// and the ledger answers it separately.
	EntryClosureClaimed EntryKind = "closureClaimed"
	// EntryVerifiedInternally is somebody inside the factory saying they
	// checked the fix. It is not an auditor's verdict and is never shown as
	// one.
	EntryVerifiedInternally EntryKind = "verifiedInternally"
	// EntryReopened reopens an action that was claimed closed.
	EntryReopened EntryKind = "reopened"
	// EntryCorrection supersedes an earlier entry. The earlier entry stays in
	// the trail, struck through, and the correction REPLACES IT IN FULL: the
	// superseded entry contributes nothing to the replayed state, so the
	// correction has to carry every value that is still right as well as the
	// one that was wrong. That is deliberate. A correction that merged into
	// what it replaced would let a half-filled form blank a due date nobody
	// meant to touch, and this is a register where a blanked due date is a
	// corrective action that stops being overdue.
	//
	// Only a "raised" or a "note" entry may be superseded. A closure claim is
	// withdrawn by reopening the action, not corrected away.
	EntryCorrection EntryKind = "correction"
)

// ParseEntryKind reads a kind from a request or a data file.
func ParseEntryKind(raw string) (EntryKind, error) {
	switch EntryKind(strings.TrimSpace(raw)) {
	case EntryRaised:
		return EntryRaised, nil
	case EntryNote:
		return EntryNote, nil
	case EntryEvidence:
		return EntryEvidence, nil
	case EntryClosureClaimed:
		return EntryClosureClaimed, nil
	case EntryVerifiedInternally:
		return EntryVerifiedInternally, nil
	case EntryReopened:
		return EntryReopened, nil
	case EntryCorrection:
		return EntryCorrection, nil
	}
	return "", fmt.Errorf("%q is not an entry kind this ledger accepts", raw)
}

// Entry is one immutable line of the trail.
type Entry struct {
	Index int    `json:"index"`
	Chain string `json:"chain"`
	// CAPA is the action this entry belongs to. A corrective action is not a
	// row that gets updated; it is the replay of every entry carrying its id.
	CAPA string    `json:"capa"`
	Kind EntryKind `json:"kind"`
	// RecordedAt is this tool's clock, RFC 3339, set at append and never from
	// a request.
	RecordedAt string `json:"recordedAt"`
	// AssertedOn is the event date the author claims, which is not the same
	// thing and is never printed as though it were.
	AssertedOn Date `json:"assertedOn"`
	// Author is a name or a role, typed by the factory.
	Author string `json:"author"`
	// Text is what happened, in the author's words.
	Text string `json:"text"`
	// Finding is the requirement or clause reference the action came from.
	Finding string `json:"finding"`
	// Title is the short name of the action, carried on raised and correction.
	Title    string   `json:"title"`
	Owner    string   `json:"owner"`
	Severity Severity `json:"severity"`
	DueOn    Date     `json:"dueOn"`
	// EvidenceKeys reference vault rows. They are keys, never documents.
	EvidenceKeys []string `json:"evidenceKeys"`
	// Supersedes is the index of the entry this one corrects, or -1.
	Supersedes int `json:"supersedes"`
	// PrevHash and Hash form the chain.
	PrevHash string `json:"prevHash"`
	Hash     string `json:"hash"`
}

// canonical is the exact byte string an entry is hashed over. The field order
// is fixed by this function and by the version tag, and must never be
// reordered or extended for an existing version.
func canonical(e Entry) string {
	var b strings.Builder
	write := func(v string) {
		// \x1f separates fields so that a value containing a newline cannot
		// be made to look like the next field.
		b.WriteString(v)
		b.WriteByte(0x1f)
	}
	write(e.Chain)
	write(fmt.Sprintf("%d", e.Index))
	write(e.CAPA)
	write(string(e.Kind))
	write(e.RecordedAt)
	write(e.AssertedOn.String())
	write(e.Author)
	write(e.Text)
	write(e.Finding)
	write(e.Title)
	write(e.Owner)
	write(string(e.Severity))
	write(e.DueOn.String())
	write(strings.Join(e.EvidenceKeys, "\x1e"))
	write(fmt.Sprintf("%d", e.Supersedes))
	write(e.PrevHash)
	return b.String()
}

// hashOf computes the chained hash of an entry from its own fields and its
// predecessor's hash, which is already in PrevHash.
func hashOf(e Entry) string {
	sum := sha256.Sum256([]byte(canonical(e)))
	return hex.EncodeToString(sum[:])
}

// Ledger is the append-only trail. It is the only mutable thing in the
// corrective-action half of this tool, and the only mutation is append.
type Ledger struct {
	Entries []Entry `json:"entries"`
}

// Append validates an entry, stamps it with this tool's clock and the chain,
// and adds it. Index, Chain, RecordedAt, PrevHash and Hash are set here and
// any values a caller put in them are discarded. Supersedes is taken as given:
// anything below nought means the entry supersedes nothing.
func (l *Ledger) Append(in Entry, now time.Time) (Entry, error) {
	e := in
	e.Index = len(l.Entries)
	e.Chain = EntryVersion
	e.RecordedAt = now.UTC().Format(time.RFC3339)
	e.CAPA = strings.TrimSpace(e.CAPA)
	e.Author = strings.TrimSpace(e.Author)
	e.Text = strings.TrimSpace(e.Text)
	e.Title = strings.TrimSpace(e.Title)
	e.Owner = strings.TrimSpace(e.Owner)
	e.Finding = strings.TrimSpace(e.Finding)
	e.EvidenceKeys = cleanKeys(e.EvidenceKeys)

	if err := l.validate(e, now); err != nil {
		return Entry{}, err
	}

	if len(l.Entries) == 0 {
		e.PrevHash = ""
	} else {
		e.PrevHash = l.Entries[len(l.Entries)-1].Hash
	}
	e.Hash = hashOf(e)
	l.Entries = append(l.Entries, e)
	return e, nil
}

func (l *Ledger) validate(e Entry, now time.Time) error {
	if e.CAPA == "" {
		return fmt.Errorf("an entry has to say which corrective action it belongs to")
	}
	if len(e.CAPA) > 80 {
		return fmt.Errorf("that corrective-action reference is too long")
	}
	if _, err := ParseEntryKind(string(e.Kind)); err != nil {
		return err
	}
	if _, err := ParseSeverity(string(e.Severity)); err != nil {
		return err
	}
	for _, field := range []struct {
		name  string
		value string
		max   int
	}{
		{"author", e.Author, 120},
		{"owner", e.Owner, 120},
		{"title", e.Title, 200},
		{"finding reference", e.Finding, 120},
		{"text", e.Text, maxTextBytes},
	} {
		if len(field.value) > field.max {
			return fmt.Errorf("the %s is longer than this ledger will store (%d characters)", field.name, field.max)
		}
	}

	// An asserted date may be in the past — that is the point of having it —
	// but it may not be in the future, and the recording clock is not a field
	// anybody can set.
	today := NewDate(now.Year(), now.Month(), now.Day())
	if !e.AssertedOn.Zero() && e.AssertedOn.After(today) {
		return fmt.Errorf("the date you are asserting, %s, is in the future; this ledger records what has happened", e.AssertedOn)
	}

	first := l.firstEntryFor(e.CAPA) == nil
	switch e.Kind {
	case EntryRaised:
		if !first {
			return fmt.Errorf("corrective action %q has already been raised; add a note, a correction or a closure instead", e.CAPA)
		}
		if e.Title == "" {
			return fmt.Errorf("say in one line what has to be put right")
		}
	default:
		if first {
			return fmt.Errorf("corrective action %q has not been raised yet, so there is nothing to add to", e.CAPA)
		}
	}

	if e.Kind == EntryCorrection {
		if e.Supersedes < 0 || e.Supersedes >= len(l.Entries) {
			return fmt.Errorf("a correction has to name the entry it supersedes; %d is not an entry in this ledger", e.Supersedes)
		}
		if l.Entries[e.Supersedes].CAPA != e.CAPA {
			return fmt.Errorf("entry %d belongs to a different corrective action", e.Supersedes)
		}
		target := l.Entries[e.Supersedes]
		switch target.Kind {
		case EntryRaised:
			// A correction replaces the entry in full, so it has to carry
			// everything the original had to carry.
			if e.Title == "" {
				return fmt.Errorf("a correction replaces the entry it supersedes in full: carry over the title as well as the value you are putting right, or the action loses it")
			}
		case EntryNote:
			// Nothing further: a note carries only its text.
		default:
			return fmt.Errorf("entry %d is a %s and cannot be corrected; to withdraw a closure, reopen the action", e.Supersedes, target.Kind)
		}
		if e.Text == "" {
			return fmt.Errorf("a correction has to say what was wrong and what is right")
		}
	} else if e.Supersedes >= 0 {
		return fmt.Errorf("only a correction supersedes an earlier entry")
	}

	if e.Kind == EntryNote && e.Text == "" {
		return fmt.Errorf("a note with no text says nothing")
	}
	if e.Kind == EntryEvidence && len(e.EvidenceKeys) == 0 {
		return fmt.Errorf("attach at least one vault reference, or add a note instead")
	}
	if e.Kind == EntryReopened && e.Text == "" {
		return fmt.Errorf("say why the action is being reopened")
	}
	return nil
}

func (l *Ledger) firstEntryFor(capa string) *Entry {
	for i := range l.Entries {
		if l.Entries[i].CAPA == capa && l.Entries[i].Kind == EntryRaised {
			return &l.Entries[i]
		}
	}
	return nil
}

// cleanKeys trims, drops empties and de-duplicates evidence references.
func cleanKeys(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, k := range in {
		k = strings.TrimSpace(k)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	return out
}

// VerifyResult is what a walk of the chain found.
type VerifyResult struct {
	OK      bool `json:"ok"`
	Entries int  `json:"entries"`
	Checked int  `json:"checked"`
	// BrokenAt is the index of the first entry that does not hash to what it
	// says it hashes to, or -1 when the chain is whole.
	BrokenAt int    `json:"brokenAt"`
	Reason   string `json:"reason"`
	// Head is the hash of the last entry, which is the one value a factory can
	// write down or send to itself to pin the whole trail.
	Head string `json:"head"`
}

// Verify re-walks the chain and names the index where it breaks.
//
// It proves one thing and says only that one thing: every entry still hashes
// to the value stored beside it, and each entry still points at its
// predecessor. It cannot tell you the data file was not replaced wholesale by
// a file built from scratch — for that, the factory keeps its own note of the
// head hash.
func (l *Ledger) Verify() VerifyResult {
	out := VerifyResult{OK: true, Entries: len(l.Entries), BrokenAt: -1, Reason: "every entry hashes to its stored value and points at the one before it"}
	if len(l.Entries) == 0 {
		out.Reason = "the ledger is empty; nothing has been raised yet"
		return out
	}
	prev := ""
	for i, e := range l.Entries {
		out.Checked++
		if e.Index != i {
			return VerifyResult{Entries: len(l.Entries), Checked: out.Checked, BrokenAt: i,
				Reason: fmt.Sprintf("entry at position %d says it is entry %d; an entry has been removed or reordered", i, e.Index)}
		}
		if e.PrevHash != prev {
			return VerifyResult{Entries: len(l.Entries), Checked: out.Checked, BrokenAt: i,
				Reason: fmt.Sprintf("entry %d does not point at entry %d; the chain is cut here", i, i-1)}
		}
		if got := hashOf(e); got != e.Hash {
			return VerifyResult{Entries: len(l.Entries), Checked: out.Checked, BrokenAt: i,
				Reason: fmt.Sprintf("entry %d has been changed since it was recorded: it hashes to %s but carries %s", i, short(got), short(e.Hash))}
		}
		prev = e.Hash
	}
	out.Head = l.Entries[len(l.Entries)-1].Hash
	return out
}

func short(hash string) string {
	if len(hash) <= 12 {
		return hash
	}
	return hash[:12] + "…"
}

// CAPAState is the state of one corrective action, DERIVED by replaying its
// entries. It is never stored, so it cannot drift from the trail.
//
// The three states are three different claims, and collapsing the last two is
// the single most common way a CAPA tracker misleads its own managers: an
// action somebody ticked off with nothing behind it is not a closed action.
type CAPAState string

const (
	CAPAOpen                  CAPAState = "open"
	CAPAClosedWithEvidence    CAPAState = "closedWithEvidence"
	CAPAClosedWithoutEvidence CAPAState = "closedWithoutEvidence"
)

// CAPA is the replayed view of one corrective action.
type CAPA struct {
	ID       string   `json:"id"`
	Finding  string   `json:"finding"`
	Title    string   `json:"title"`
	Owner    string   `json:"owner"`
	Severity Severity `json:"severity"`
	DueOn    Date     `json:"dueOn"`

	State  CAPAState `json:"state"`
	Label  string    `json:"label"`
	Colour string    `json:"colour"`
	// Basis names what the state rests on, in words.
	Basis string `json:"basis"`
	// Confirmed is whether an auditor has confirmed the closure. It is false
	// on every CAPA this tool will ever produce.
	Confirmed bool `json:"confirmed"`
	// VerifiedInternally is whether somebody inside the factory says they
	// checked it. A different and much weaker claim, kept separate on purpose.
	VerifiedInternally bool `json:"verifiedInternally"`

	// ClaimedClosedOn is the date the factory asserts the action was closed,
	// and RecordedClosedAt is when this tool was told. They are separate.
	ClaimedClosedOn  Date   `json:"claimedClosedOn"`
	RecordedClosedAt string `json:"recordedClosedAt"`

	EvidenceKeys []string `json:"evidenceKeys"`
	Overdue      bool     `json:"overdue"`
	DaysOverdue  int      `json:"daysOverdue"`
	DaysLeft     int      `json:"daysLeft"`
	Reopens      int      `json:"reopens"`

	// Trail is every entry carrying this id, in order, superseded ones
	// included and marked.
	Trail []TrailEntry `json:"trail"`
}

// TrailEntry is one line of the trail with the one derived fact the interface
// needs: whether a later correction has superseded it.
type TrailEntry struct {
	Entry        Entry `json:"entry"`
	Superseded   bool  `json:"superseded"`
	SupersededBy int   `json:"supersededBy"`
}

// Replay derives every corrective action from the ledger. Nothing about a CAPA
// is stored: owner, due date, severity and state all come from walking the
// entries in order, with superseded entries skipped.
func (l *Ledger) Replay(asOf Date) []CAPA {
	superseded := map[int]int{}
	for _, e := range l.Entries {
		if e.Kind == EntryCorrection && e.Supersedes >= 0 {
			superseded[e.Supersedes] = e.Index
		}
	}

	index := map[string]*CAPA{}
	var order []string
	for _, e := range l.Entries {
		c, ok := index[e.CAPA]
		if !ok {
			c = &CAPA{ID: e.CAPA, State: CAPAOpen, EvidenceKeys: []string{}, Trail: []TrailEntry{}}
			index[e.CAPA] = c
			order = append(order, e.CAPA)
		}
		by, isSuperseded := superseded[e.Index]
		c.Trail = append(c.Trail, TrailEntry{Entry: e, Superseded: isSuperseded, SupersededBy: by})
		if isSuperseded {
			continue
		}
		applyEntry(c, e)
	}

	out := make([]CAPA, 0, len(order))
	for _, id := range order {
		c := index[id]
		finish(c, asOf)
		out = append(out, *c)
	}
	return out
}

// applyEntry folds one entry into the action's state.
func applyEntry(c *CAPA, e Entry) {
	switch e.Kind {
	case EntryRaised, EntryCorrection:
		// A correction carries the whole corrected record — see
		// EntryCorrection — and the entry it supersedes has already been
		// skipped, so an empty field here means the field is genuinely empty
		// rather than unmentioned. The guards below exist only so that a
		// correction against a NOTE, which carries nothing but text, does not
		// wipe the action it belongs to.
		if e.Title != "" {
			c.Title = e.Title
		}
		if e.Finding != "" {
			c.Finding = e.Finding
		}
		if e.Owner != "" {
			c.Owner = e.Owner
		}
		if e.Severity != SeverityNone {
			c.Severity = e.Severity
		}
		if !e.DueOn.Zero() {
			c.DueOn = e.DueOn
		}
		c.EvidenceKeys = cleanKeys(append(c.EvidenceKeys, e.EvidenceKeys...))
	case EntryEvidence:
		c.EvidenceKeys = cleanKeys(append(c.EvidenceKeys, e.EvidenceKeys...))
	case EntryClosureClaimed:
		c.ClaimedClosedOn = e.AssertedOn
		c.RecordedClosedAt = e.RecordedAt
		c.EvidenceKeys = cleanKeys(append(c.EvidenceKeys, e.EvidenceKeys...))
		c.State = CAPAClosedWithoutEvidence // settled in finish once evidence is known
	case EntryVerifiedInternally:
		c.VerifiedInternally = true
	case EntryReopened:
		c.Reopens++
		c.State = CAPAOpen
		c.ClaimedClosedOn = Date{}
		c.RecordedClosedAt = ""
		c.VerifiedInternally = false
	}
}

// finish settles the derived state and writes the labels. The closure/evidence
// question is answered here, after every entry has been folded in, because an
// evidence reference attached after a closure claim still counts.
func finish(c *CAPA, asOf Date) {
	closed := c.RecordedClosedAt != ""
	switch {
	case closed && len(c.EvidenceKeys) > 0:
		c.State = CAPAClosedWithEvidence
		c.Colour = "green"
		c.Label = "closed, with evidence recorded"
		c.Basis = fmt.Sprintf("you claimed closure on %s and referenced %s in the vault; recorded by this tool at %s",
			assertedOrUnstated(c.ClaimedClosedOn), plural(len(c.EvidenceKeys), "document", "documents"), c.RecordedClosedAt)
	case closed:
		c.State = CAPAClosedWithoutEvidence
		c.Colour = "amber"
		c.Label = "closed, with NO evidence recorded"
		c.Basis = fmt.Sprintf("you claimed closure on %s and attached no vault reference; an auditor asking to see the fix has nothing to look at",
			assertedOrUnstated(c.ClaimedClosedOn))
	default:
		c.State = CAPAOpen
		c.Colour = "red"
		c.Label = "open"
		c.Basis = "no closure has been claimed against this action"
		if c.Reopens > 0 {
			c.Label = fmt.Sprintf("open again, reopened %s", plural(c.Reopens, "time", "times"))
		}
	}

	if c.State == CAPAOpen && !c.DueOn.Zero() {
		left := DaysBetween(asOf, c.DueOn)
		c.DaysLeft = left
		if left < 0 {
			c.Overdue = true
			c.DaysOverdue = -left
			c.Label = fmt.Sprintf("open — %s past its due date", plural(c.DaysOverdue, "day", "days"))
			c.Basis = fmt.Sprintf("due %s, no closure claimed; %s have passed", c.DueOn, plural(c.DaysOverdue, "day", "days"))
		}
	}
	if c.VerifiedInternally && c.State != CAPAOpen {
		c.Basis += "; somebody inside this factory has recorded that they checked it, which is not an auditor's verification"
	}
	c.Confirmed = false
	if len(c.Trail) > 0 {
		c.Basis += ". This is your own record of your own work, confirmed by nobody outside this factory."
	}
}

func assertedOrUnstated(d Date) string {
	if d.Zero() {
		return "a date you did not state"
	}
	return d.String()
}

// CAPATally counts the corrective actions. The three closure states are three
// fields; there is no "closed" total that hides the ones with nothing behind
// them.
type CAPATally struct {
	Total                 int `json:"total"`
	Open                  int `json:"open"`
	OpenOverdue           int `json:"openOverdue"`
	ClosedWithEvidence    int `json:"closedWithEvidence"`
	ClosedWithoutEvidence int `json:"closedWithoutEvidence"`
	OpenCritical          int `json:"openCritical"`
	OpenMajor             int `json:"openMajor"`
}

// TallyCAPAs counts a replayed list.
func TallyCAPAs(capas []CAPA) CAPATally {
	var t CAPATally
	for _, c := range capas {
		t.Total++
		switch c.State {
		case CAPAClosedWithEvidence:
			t.ClosedWithEvidence++
		case CAPAClosedWithoutEvidence:
			t.ClosedWithoutEvidence++
		default:
			t.Open++
			if c.Overdue {
				t.OpenOverdue++
			}
			switch c.Severity {
			case SeverityCritical:
				t.OpenCritical++
			case SeverityMajor:
				t.OpenMajor++
			}
		}
	}
	return t
}

// SortCAPAs orders the tracker worst first: overdue, then open by severity,
// then closed-without-evidence — which sits ABOVE closed-with-evidence,
// because it is the one still owing somebody something.
func SortCAPAs(capas []CAPA) {
	rank := func(c CAPA) int {
		switch c.State {
		case CAPAOpen:
			if c.Overdue {
				return 0
			}
			return 1
		case CAPAClosedWithoutEvidence:
			return 2
		case CAPAClosedWithEvidence:
			return 3
		}
		return 4
	}
	sort.SliceStable(capas, func(i, j int) bool {
		if a, b := rank(capas[i]), rank(capas[j]); a != b {
			return a < b
		}
		if a, b := capas[i].Severity.rank(), capas[j].Severity.rank(); a != b {
			return a < b
		}
		di, dj := capas[i].DueOn, capas[j].DueOn
		if !di.Zero() && !dj.Zero() && di != dj {
			return di.Before(dj)
		}
		return capas[i].ID < capas[j].ID
	})
}
