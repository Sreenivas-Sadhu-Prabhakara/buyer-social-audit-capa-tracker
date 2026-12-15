package audit

import (
	"fmt"
	"strconv"
	"strings"
)

// Register is everything this tool holds for one factory: who it is, which
// audit code it loaded and from where, the audit window it is preparing for,
// the evidence vault, the self-assessment, and the append-only corrective
// action ledger.
//
// Nothing derived is stored. Every status, every tally and every corrective
// action state on the board is computed from these fields when it is asked
// for, so there is no running total anywhere that can drift from the entries
// behind it.
type Register struct {
	Factory  Factory       `json:"factory"`
	Code     LoadedCode    `json:"code"`
	Window   Window        `json:"window"`
	LeadDays int           `json:"leadDays"`
	Docs     []Document    `json:"documents"`
	Reqs     []Requirement `json:"requirements"`
	Ledger   Ledger        `json:"ledger"`
}

// Factory is the few facts the board needs in its header. There is deliberately
// nothing here about any individual worker.
type Factory struct {
	Name   string `json:"name"`
	Unit   string `json:"unit"`
	Market string `json:"market"`
	// Workers is a headcount, used only to print "42 workers" on a sheet.
	Workers int `json:"workers"`
	// Buyer is the customer asking for the audit, in the factory's words.
	Buyer string `json:"buyer"`
}

// LoadedCode records WHICH code the self-assessment is against and where the
// factory got it. The tool ships none of the content, so this is how the
// factory's own record stays attributable to a document and a version.
type LoadedCode struct {
	Scheme Scheme `json:"scheme"`
	// Title, Version and ReceivedOn are the factory's transcription of the
	// document its customer sent — "SMETA Measurement Criteria, 6.1, received
	// 12 March 2026". The tool asserts none of them.
	Title      string `json:"title"`
	Version    string `json:"version"`
	ReceivedOn Date   `json:"receivedOn"`
	// Source is where the document came from: an email, a buyer portal, a
	// consultant.
	Source string `json:"source"`
	// Confirmed is whether somebody has checked that the requirements typed
	// into this tool match the document, at this version. Until they have,
	// every roll-up says so.
	Confirmed bool `json:"confirmed"`
}

// DefaultLeadDays is this tool's own reminder lead, not anybody's requirement:
// far enough out to renew a certificate that needs an inspection. It is
// editable and labelled as a convention.
const DefaultLeadDays = 60

// New starts an empty register. Empty is the correct starting state: this tool
// ships no audit code and no dates.
func New() *Register {
	return &Register{
		LeadDays: DefaultLeadDays,
		Code:     LoadedCode{Scheme: SchemeOther},
		Docs:     []Document{},
		Reqs:     []Requirement{},
	}
}

// Normalise fills in anything a hand-edited or older data file left out, and
// is run after every load and every write.
func (r *Register) Normalise() {
	if r.Docs == nil {
		r.Docs = []Document{}
	}
	if r.Reqs == nil {
		r.Reqs = []Requirement{}
	}
	if r.Ledger.Entries == nil {
		r.Ledger.Entries = []Entry{}
	}
	if r.LeadDays < 0 {
		r.LeadDays = 0
	}
	if r.LeadDays > 730 {
		r.LeadDays = 730
	}
	if r.Code.Scheme == "" {
		r.Code.Scheme = SchemeOther
	}
	for i := range r.Docs {
		if strings.TrimSpace(r.Docs[i].Key) == "" {
			r.Docs[i].Key = r.nextKey("doc")
		}
	}
	for i := range r.Reqs {
		if strings.TrimSpace(r.Reqs[i].ID) == "" {
			r.Reqs[i].ID = r.nextKey("req")
		}
		if r.Reqs[i].Answer == "" {
			r.Reqs[i].Answer = AnswerNotAssessed
		}
		r.Reqs[i].EvidenceKeys = cleanKeys(r.Reqs[i].EvidenceKeys)
	}
}

// nextKey makes a handle that is not already in use.
func (r *Register) nextKey(prefix string) string {
	used := map[string]bool{}
	for _, d := range r.Docs {
		used[d.Key] = true
	}
	for _, q := range r.Reqs {
		used[q.ID] = true
	}
	for i := 1; ; i++ {
		candidate := prefix + "-" + strconv.Itoa(i)
		if !used[candidate] {
			return candidate
		}
	}
}

// ---------- the evidence vault ----------

// PutDocument adds or replaces one vault row. A vault row is a working index
// of where paper is kept, so it is editable — unlike the corrective-action
// ledger, which is not. RecordedAt is stamped here and never taken from the
// request.
func (r *Register) PutDocument(in Document, recordedAt string) (Document, error) {
	in.Label = strings.TrimSpace(in.Label)
	in.Category = strings.TrimSpace(in.Category)
	in.Locator = strings.TrimSpace(in.Locator)
	in.Coverage = strings.TrimSpace(in.Coverage)
	in.Why = strings.TrimSpace(in.Why)
	in.ContentSHA256 = strings.ToLower(strings.TrimSpace(in.ContentSHA256))
	if err := in.Validate(); err != nil {
		return Document{}, err
	}
	in.RecordedAt = recordedAt
	key := strings.TrimSpace(in.Key)
	if key == "" {
		in.Key = r.nextKey("doc")
		r.Docs = append(r.Docs, in)
		return in, nil
	}
	for i := range r.Docs {
		if r.Docs[i].Key == key {
			in.Key = key
			r.Docs[i] = in
			return in, nil
		}
	}
	in.Key = key
	r.Docs = append(r.Docs, in)
	return in, nil
}

// RemoveDocument drops a vault row. Corrective actions that referenced it keep
// the reference in their trail — the ledger cannot be edited — and the board
// reports the reference as one this tool can no longer resolve rather than
// quietly dropping it.
func (r *Register) RemoveDocument(key string) bool {
	for i := range r.Docs {
		if r.Docs[i].Key == key {
			r.Docs = append(r.Docs[:i], r.Docs[i+1:]...)
			return true
		}
	}
	return false
}

// AddStarterRows appends the empty labelled slots, skipping any label already
// in the vault so pressing the button twice does not double the list.
func (r *Register) AddStarterRows(recordedAt string) []Document {
	have := map[string]bool{}
	for _, d := range r.Docs {
		have[strings.ToLower(d.Label)] = true
	}
	added := []Document{}
	for _, row := range StarterRows() {
		if have[strings.ToLower(row.Label)] {
			continue
		}
		saved, err := r.PutDocument(row, recordedAt)
		if err != nil {
			continue
		}
		added = append(added, saved)
	}
	return added
}

// Readings is the vault read as of a day, worst first.
func (r *Register) Readings(asOf Date) []DocReading {
	out := make([]DocReading, 0, len(r.Docs))
	for _, d := range r.Docs {
		out = append(out, Read(d, asOf, r.Window, r.LeadDays))
	}
	SortReadings(out)
	return out
}

// ---------- the self-assessment ----------

// PutRequirement adds or replaces one line of the factory's loaded code.
func (r *Register) PutRequirement(in Requirement) (Requirement, error) {
	in.Ref = strings.TrimSpace(in.Ref)
	in.Text = strings.TrimSpace(in.Text)
	in.Section = strings.TrimSpace(in.Section)
	in.Why = strings.TrimSpace(in.Why)
	in.EvidenceKeys = cleanKeys(in.EvidenceKeys)
	if in.Answer == "" {
		in.Answer = AnswerNotAssessed
	}
	if err := in.Validate(); err != nil {
		return Requirement{}, err
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		in.ID = r.nextKey("req")
		r.Reqs = append(r.Reqs, in)
		return in, nil
	}
	for i := range r.Reqs {
		if r.Reqs[i].ID == id {
			in.ID = id
			r.Reqs[i] = in
			return in, nil
		}
	}
	in.ID = id
	r.Reqs = append(r.Reqs, in)
	return in, nil
}

// RemoveRequirement drops one line of the loaded code.
func (r *Register) RemoveRequirement(id string) bool {
	for i := range r.Reqs {
		if r.Reqs[i].ID == id {
			r.Reqs = append(r.Reqs[:i], r.Reqs[i+1:]...)
			return true
		}
	}
	return false
}

// Findings reads the self-assessment as of a day, worst first, with each
// non-conformance told whether a corrective action exists against it.
func (r *Register) Findings(asOf Date) []Finding {
	covered := map[string]bool{}
	for _, c := range r.Ledger.Replay(asOf) {
		if key := strings.ToLower(strings.TrimSpace(c.Finding)); key != "" {
			covered[key] = true
		}
	}
	out := make([]Finding, 0, len(r.Reqs))
	for _, q := range r.Reqs {
		hasCAPA := covered[strings.ToLower(q.ID)] || covered[strings.ToLower(strings.TrimSpace(q.Ref))]
		out = append(out, Assess(q, hasCAPA))
	}
	SortFindings(out)
	return out
}

// ---------- corrective actions ----------

// CAPAs is every corrective action, derived from the ledger, worst first.
func (r *Register) CAPAs(asOf Date) []CAPA {
	out := r.Ledger.Replay(asOf)
	SortCAPAs(out)
	return out
}

// UnresolvedEvidence lists evidence references held by corrective actions that
// no longer match a vault row. A dangling reference is reported loudly rather
// than dropped: it means either the row was deleted or the reference was typed
// wrongly, and both are things somebody has to look at.
func (r *Register) UnresolvedEvidence(asOf Date) []string {
	known := map[string]bool{}
	for _, d := range r.Docs {
		known[d.Key] = true
	}
	seen := map[string]bool{}
	out := []string{}
	for _, c := range r.Ledger.Replay(asOf) {
		for _, key := range c.EvidenceKeys {
			if !known[key] && !seen[key] {
				seen[key] = true
				out = append(out, key)
			}
		}
	}
	for _, q := range r.Reqs {
		for _, key := range q.EvidenceKeys {
			if !known[key] && !seen[key] {
				seen[key] = true
				out = append(out, key)
			}
		}
	}
	return out
}

// ---------- the board ----------

// Board is the one screen this tool exists for. It is deliberately not a
// score: there is no percentage here and there never will be, because a
// percentage is exactly how "eleven documents missing" turns into "89 per cent
// ready" on somebody's slide.
type Board struct {
	AsOf   Date       `json:"asOf"`
	Window Window     `json:"window"`
	Code   LoadedCode `json:"code"`

	Docs     []DocReading `json:"docs"`
	DocTotal DocTally     `json:"docTotal"`
	ByDocCat []DocTally   `json:"byCategory"`

	Findings   []Finding      `json:"findings"`
	BySection  []SectionTally `json:"bySection"`
	ReqTotal   SectionTally   `json:"reqTotal"`
	CAPAs      []CAPA         `json:"capas"`
	CAPACounts CAPATally      `json:"capaCounts"`

	// Blocking is every line a manager has to deal with before the factory's
	// own file is complete, in words, worst first.
	Blocking []string `json:"blocking"`
	// Unresolved names evidence references that no longer match a vault row.
	Unresolved []string `json:"unresolved"`
	// Headline is the honest one-paragraph summary. It never says the factory
	// is compliant, ready or passing, because this tool cannot know that.
	Headline string `json:"headline"`
	// Caveat is printed with every roll-up, everywhere, without exception.
	Caveat string `json:"caveat"`
}

// TheCaveat is the sentence that goes out with every roll-up this tool
// produces, in the interface and in every export.
const TheCaveat = "This is the factory's own self-assessment and its own record of its own evidence. " +
	"It establishes nothing, certifies nothing and proves nothing to an auditor. " +
	"Where a requirement reads as met, that is this factory's view, confirmed by nobody outside it."

// Readiness builds the board.
func (r *Register) Readiness(asOf Date) Board {
	b := Board{
		AsOf:       asOf,
		Window:     r.Window,
		Code:       r.Code,
		Docs:       r.Readings(asOf),
		Findings:   r.Findings(asOf),
		CAPAs:      r.CAPAs(asOf),
		Blocking:   []string{},
		Unresolved: r.UnresolvedEvidence(asOf),
		Caveat:     TheCaveat,
	}
	b.DocTotal = TallyAll(b.Docs)
	b.ByDocCat = TallyDocuments(b.Docs)
	b.BySection = TallySections(b.Findings)
	b.CAPACounts = TallyCAPAs(b.CAPAs)

	b.ReqTotal = SectionTally{Section: "all"}
	for _, t := range b.BySection {
		b.ReqTotal.Total += t.Total
		b.ReqTotal.Conforms += t.Conforms
		b.ReqTotal.Observation += t.Observation
		b.ReqTotal.NonConformance += t.NonConformance
		b.ReqTotal.NotApplicable += t.NotApplicable
		b.ReqTotal.NotAssessed += t.NotAssessed
		b.ReqTotal.OpenCritical += t.OpenCritical
		b.ReqTotal.OpenMajor += t.OpenMajor
		b.ReqTotal.WithoutCAPA += t.WithoutCAPA
	}

	// The blocking list, worst first. Each line says what it is and what it
	// rests on; none of them is a verdict about compliance.
	add := func(format string, args ...any) {
		b.Blocking = append(b.Blocking, fmt.Sprintf(format, args...))
	}
	if r.Code.Title == "" && len(r.Reqs) == 0 {
		add("No audit code has been loaded. This tool ships none: type in, from the document your customer sent you, the requirements you are being assessed against.")
	}
	if !r.Code.Confirmed && len(r.Reqs) > 0 {
		add("The loaded code is marked unconfirmed — nobody has checked that the %s typed in here match the document at the version you were sent.", plural(len(r.Reqs), "requirement", "requirements"))
	}
	if b.DocTotal.RequiredMissing > 0 {
		add("%s required by the code have NOTHING recorded in the vault. Nothing recorded is not the same as compliant.", plural(b.DocTotal.RequiredMissing, "document", "documents"))
	}
	if b.DocTotal.RequiredExpired > 0 {
		add("%s required by the code %s expired.", plural(b.DocTotal.RequiredExpired, "document", "documents"), was(b.DocTotal.RequiredExpired))
	}
	if b.CAPACounts.OpenOverdue > 0 {
		add("%s %s past the due date with no closure claimed.", plural(b.CAPACounts.OpenOverdue, "corrective action", "corrective actions"), is(b.CAPACounts.OpenOverdue))
	}
	if b.CAPACounts.ClosedWithoutEvidence > 0 {
		add("%s %s been claimed closed with NO evidence recorded. An auditor asking to see the fix has nothing to look at.", plural(b.CAPACounts.ClosedWithoutEvidence, "corrective action", "corrective actions"), has(b.CAPACounts.ClosedWithoutEvidence))
	}
	if b.ReqTotal.WithoutCAPA > 0 {
		add("%s you recorded as non-conformances have no corrective action raised against them.", plural(b.ReqTotal.WithoutCAPA, "requirement", "requirements"))
	}
	if b.ReqTotal.NotAssessed > 0 {
		add("%s of the loaded code %s not been assessed at all. This is an absence, not a pass.", plural(b.ReqTotal.NotAssessed, "requirement", "requirements"), has(b.ReqTotal.NotAssessed))
	}
	if b.DocTotal.ExpiringSoon > 0 && r.Window.Set() {
		add("%s in the vault %s before or during your audit window, which closes on %s.", plural(b.DocTotal.ExpiringSoon, "document", "documents"), expire(b.DocTotal.ExpiringSoon), r.Window.To)
	}
	if b.DocTotal.NoExpirySet > 0 {
		add("%s in the vault %s a reference recorded and no expiry date or validity period, so this tool cannot say whether %s current.", plural(b.DocTotal.NoExpirySet, "document", "documents"), has(b.DocTotal.NoExpirySet), they(b.DocTotal.NoExpirySet))
	}
	if b.DocTotal.Unconfirmed > 0 {
		add("The dates on %s in the vault have not been checked against the paper itself.", plural(b.DocTotal.Unconfirmed, "document", "documents"))
	}
	if len(b.Unresolved) > 0 {
		add("%s referenced by a corrective action no longer %s a vault row: %s. Either the row was deleted or the reference is wrong, and both need looking at.", plural(len(b.Unresolved), "evidence reference", "evidence references"), match(len(b.Unresolved)), strings.Join(b.Unresolved, ", "))
	}

	switch {
	case len(r.Reqs) == 0 && len(r.Docs) == 0:
		b.Headline = "Nothing has been loaded yet. This tool ships no audit code and no dates: start by typing in the requirements from the document your customer sent you, and by listing where your own paperwork is kept."
	case len(b.Blocking) == 0:
		b.Headline = fmt.Sprintf("Every requirement you loaded has been answered, every required document has something recorded against it and is in date, and every corrective action is closed with evidence. That is your own file in order, as of %s. It is not a pass: an auditor will form their own view, and may disagree with any answer here.", asOf)
	default:
		b.Headline = fmt.Sprintf("As of %s this factory's own file has %s needing attention before a follow-up audit, listed worst first below. Nothing here says the factory is or is not compliant.", asOf, plural(len(b.Blocking), "item", "items"))
	}
	return b
}

// Small helpers so the blocking lines read like English rather than like a
// log. They exist because a line a manager skims past is a line that did not
// do its job.
func was(n int) string {
	if n == 1 {
		return "has"
	}
	return "have"
}
func is(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}
func has(n int) string {
	if n == 1 {
		return "has"
	}
	return "have"
}
func they(n int) string {
	if n == 1 {
		return "it is"
	}
	return "they are"
}
func expire(n int) string {
	if n == 1 {
		return "expires"
	}
	return "expire"
}
func match(n int) string {
	if n == 1 {
		return "matches"
	}
	return "match"
}

// Validate checks the settings before they are saved.
func (r *Register) ValidateSettings() error {
	if err := r.Window.Validate(); err != nil {
		return err
	}
	if _, err := ParseScheme(string(r.Code.Scheme)); err != nil {
		return err
	}
	if r.Factory.Workers < 0 || r.Factory.Workers > 1000000 {
		return fmt.Errorf("a headcount of %d is not one this tool will store", r.Factory.Workers)
	}
	for _, field := range []struct {
		name  string
		value string
	}{
		{"factory name", r.Factory.Name},
		{"unit", r.Factory.Unit},
		{"buyer", r.Factory.Buyer},
		{"code title", r.Code.Title},
		{"code version", r.Code.Version},
		{"code source", r.Code.Source},
	} {
		if len(field.value) > 200 {
			return fmt.Errorf("the %s is longer than this tool will store", field.name)
		}
	}
	if !r.Code.ReceivedOn.Zero() && r.Code.ReceivedOn.After(Today()) {
		return fmt.Errorf("the code was received on %s, which is in the future", r.Code.ReceivedOn)
	}
	return nil
}
