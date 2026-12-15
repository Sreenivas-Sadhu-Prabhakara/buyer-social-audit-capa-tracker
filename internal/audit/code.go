package audit

import (
	"fmt"
	"sort"
	"strings"
)

// This file is the ONLY place the shape of an audit code lives in this tool:
// the scheme names, the section/question structure a self-assessment is kept
// in, and the arithmetic that turns answers into a finding. There is no second
// copy of the layout anywhere, so a change here is a change everywhere.
//
// WHAT IS NOT IN THIS FILE, AND WILL NEVER BE
//
// SMETA (Sedex Members Ethical Trade Audit), amfori BSCI, WRAP and SA8000 are
// real schemes, and their audit codes, pillars, clause text and question sets
// are the copyrighted property of Sedex, amfori, Worldwide Responsible
// Accredited Production and Social Accountability International respectively.
// None of that content is reproduced here, in any form, paraphrased or
// otherwise. It is not shipped, not seeded, not hinted at by a placeholder.
//
// Two reasons, and the second is the one that would hurt you. The first is
// licensing: it is not ours to copy. The second is accuracy: these documents
// are revised, and a factory working from a stale copy baked into a tool would
// be preparing for an audit that no longer exists. The code you are audited
// against is the one your customer sent you, at the version they sent it. You
// load YOUR copy, from YOUR buyer, and this tool holds your answers against it.

// Scheme is one of the named audit programmes a buyer may ask for. The tool
// knows the names — they are facts, and the factory has to be able to say
// which audit it is preparing for — and knows nothing else about them.
type Scheme string

const (
	SchemeSMETA  Scheme = "smeta"
	SchemeBSCI   Scheme = "bsci"
	SchemeWRAP   Scheme = "wrap"
	SchemeSA8000 Scheme = "sa8000"
	// SchemeOther covers a brand's own code of conduct, which is what a great
	// many factories are actually audited against.
	SchemeOther Scheme = "other"
)

// SchemeInfo is a name and its owner. Nothing about its content.
type SchemeInfo struct {
	Code  Scheme `json:"code"`
	Label string `json:"label"`
	Owner string `json:"owner"`
}

// AllSchemes lists the names, for a dropdown and for nothing else.
func AllSchemes() []SchemeInfo {
	return []SchemeInfo{
		{SchemeSMETA, "SMETA / Sedex", "Sedex Information Exchange Ltd"},
		{SchemeBSCI, "amfori BSCI", "amfori"},
		{SchemeWRAP, "WRAP", "Worldwide Responsible Accredited Production"},
		{SchemeSA8000, "SA8000", "Social Accountability International"},
		{SchemeOther, "A buyer's own code of conduct", "your customer"},
	}
}

// ParseScheme reads a scheme name from a form or a data file.
func ParseScheme(raw string) (Scheme, error) {
	key := Scheme(strings.ToLower(strings.TrimSpace(raw)))
	for _, s := range AllSchemes() {
		if s.Code == key {
			return key, nil
		}
	}
	return "", fmt.Errorf("%q is not one of the audit schemes this tool knows the name of", raw)
}

// Label is the printable name of a scheme.
func (s Scheme) Label() string {
	for _, info := range AllSchemes() {
		if info.Code == s {
			return info.Label
		}
	}
	return string(s)
}

// Answer is where the factory has got to on one requirement of its own loaded
// code. The five states are deliberately not four: "not yet assessed" is its
// own answer and never rolls up with "we conform".
type Answer string

const (
	// AnswerNotAssessed is the state every requirement starts in. Nobody has
	// looked at it. On a readiness board this is not good news and not bad
	// news — it is an absence, and it is counted as one.
	AnswerNotAssessed Answer = "notAssessed"
	// AnswerConforms is the factory's own view that it meets the requirement.
	// It is the factory's view and nobody else's; see Finding.Confirmed.
	AnswerConforms Answer = "conforms"
	// AnswerObservation is met, with something worth noting — the state most
	// audit programmes have for a practice that is not yet a breach.
	AnswerObservation Answer = "observation"
	// AnswerNonConformance is not met. This is the answer the tool exists to
	// make visible rather than tidy away.
	AnswerNonConformance Answer = "nonConformance"
	// AnswerNotApplicable is a requirement the factory says does not apply to
	// it, which is only an answer when it carries a reason.
	AnswerNotApplicable Answer = "notApplicable"
)

// ParseAnswer reads an answer from a form or a data file.
func ParseAnswer(raw string) (Answer, error) {
	switch Answer(strings.TrimSpace(raw)) {
	case AnswerNotAssessed, "":
		return AnswerNotAssessed, nil
	case AnswerConforms:
		return AnswerConforms, nil
	case AnswerObservation:
		return AnswerObservation, nil
	case AnswerNonConformance:
		return AnswerNonConformance, nil
	case AnswerNotApplicable:
		return AnswerNotApplicable, nil
	}
	return "", fmt.Errorf("%q is not an answer: use notAssessed, conforms, observation, nonConformance or notApplicable", raw)
}

// Severity grades a non-conformance. The words are the factory's own working
// grades, not any scheme's grading scale, and the tool says so.
type Severity string

const (
	SeverityNone     Severity = ""
	SeverityMinor    Severity = "minor"
	SeverityMajor    Severity = "major"
	SeverityCritical Severity = "critical"
)

// ParseSeverity reads a severity from a form or a data file.
func ParseSeverity(raw string) (Severity, error) {
	switch Severity(strings.ToLower(strings.TrimSpace(raw))) {
	case SeverityNone:
		return SeverityNone, nil
	case SeverityMinor:
		return SeverityMinor, nil
	case SeverityMajor:
		return SeverityMajor, nil
	case SeverityCritical:
		return SeverityCritical, nil
	}
	return "", fmt.Errorf("%q is not a severity: use minor, major or critical", raw)
}

func (s Severity) rank() int {
	switch s {
	case SeverityCritical:
		return 0
	case SeverityMajor:
		return 1
	case SeverityMinor:
		return 2
	default:
		return 3
	}
}

// Requirement is ONE line of the code the factory loaded, in the factory's own
// words, plus where it has got to on it.
//
// Ref and Text are typed in or imported by the factory from the document its
// customer sent. They are the factory's transcription of its customer's
// document and this repository ships none of them.
type Requirement struct {
	// ID is this tool's own handle for the row, stable across edits.
	ID string `json:"id"`
	// Ref is the clause or question number as it appears in the factory's own
	// copy of the code — "2.3", "A.4", "Q17". The factory's string, not ours.
	Ref string `json:"ref"`
	// Text is the requirement in the factory's own words. The interface asks
	// for a short summary rather than a transcription, because a tool full of
	// somebody else's copyrighted clause text is a tool that cannot be shared.
	Text string `json:"text"`
	// Section groups requirements for the roll-up — the factory's own grouping
	// ("Child labour", "Wages", "Health and safety"), whatever its code uses.
	Section string `json:"section"`
	// Answer is where the factory has got to. Starts at notAssessed.
	Answer Answer `json:"answer"`
	// Severity grades a non-conformance, and is empty for anything else.
	Severity Severity `json:"severity"`
	// Why is the reason, which not-applicable requires and the others invite.
	Why string `json:"why"`
	// EvidenceKeys name documents in the vault that bear on this requirement.
	EvidenceKeys []string `json:"evidenceKeys"`
	// AssessedOn is the day the factory says it looked at this. It is the
	// factory's assertion, never a system clock, and it is labelled as one.
	AssessedOn Date `json:"assessedOn"`
}

// Finding is the tool's reading of one requirement as of one day: the answer,
// the basis it rests on, and — the field that matters most — whether anybody
// outside this factory has confirmed it. Nobody ever has.
type Finding struct {
	Requirement Requirement `json:"requirement"`
	// Status is the answer, restated so the interface has one field to colour.
	Status Answer `json:"status"`
	Label  string `json:"label"`
	Colour string `json:"colour"`
	// Basis names what the status rests on, in words, every time.
	Basis string `json:"basis"`
	// Confirmed is whether an auditor has confirmed this. It is false on every
	// finding this tool will ever produce, because a self-assessment is the
	// factory's own record and confirms nothing. It is a field rather than a
	// constant so that the interface has to print it.
	Confirmed bool `json:"confirmed"`
	// NeedsCAPA is true where an open non-conformance has no corrective action
	// recorded against it — the gap this tool was built to stop.
	NeedsCAPA bool `json:"needsCAPA"`
	// MissingWhy is true where the answer requires a reason and has none.
	MissingWhy bool `json:"missingWhy"`
}

// Assess reads one requirement. It takes no view of its own on whether the
// factory complies: it reports the factory's answer, names it as the factory's
// answer, and refuses to let an unanswered requirement read as a good one.
func Assess(r Requirement, hasCAPA bool) Finding {
	f := Finding{
		Requirement: r,
		Status:      r.Answer,
		Confirmed:   false,
	}
	scheme := "your own copy of the code you loaded"
	switch r.Answer {
	case AnswerConforms:
		f.Label = "you have recorded this as met"
		f.Colour = "green"
		f.Basis = "your own assessment against " + scheme + ", not verified by anyone outside this factory"
	case AnswerObservation:
		f.Label = "met, with an observation recorded"
		f.Colour = "amber"
		f.Basis = "your own assessment against " + scheme + "; you noted something worth watching"
	case AnswerNonConformance:
		f.Label = "non-conformance you have recorded"
		f.Colour = "red"
		f.Basis = "your own assessment against " + scheme + "; a corrective action belongs against this"
		f.NeedsCAPA = !hasCAPA
	case AnswerNotApplicable:
		f.Label = "you have recorded this as not applicable"
		f.Colour = "grey"
		f.MissingWhy = strings.TrimSpace(r.Why) == ""
		f.Basis = "your own view that this requirement does not apply here — an auditor may disagree"
		if !f.MissingWhy {
			f.Basis = "your own reason: " + strings.TrimSpace(r.Why) + " — an auditor may disagree"
		}
	default:
		f.Status = AnswerNotAssessed
		f.Label = "not yet assessed"
		f.Colour = "slate"
		f.Basis = "nobody has looked at this requirement yet — this is an absence, not a pass"
	}
	if f.Status == AnswerNotApplicable && f.MissingWhy {
		f.Label = "not applicable, with no reason recorded"
		f.Colour = "amber"
		f.Basis = "a requirement marked not applicable with no reason behind it is the first thing an auditor pulls on"
	}
	return f
}

// Validate checks one requirement before it is saved.
func (r Requirement) Validate() error {
	if strings.TrimSpace(r.Ref) == "" && strings.TrimSpace(r.Text) == "" {
		return fmt.Errorf("a requirement needs at least a clause reference or a line of text")
	}
	if len(r.Text) > maxTextBytes {
		return fmt.Errorf("that requirement text is longer than this tool will store (%d characters); summarise it in your own words rather than pasting the clause", maxTextBytes)
	}
	if len(r.Why) > maxTextBytes {
		return fmt.Errorf("that reason is longer than this tool will store (%d characters)", maxTextBytes)
	}
	if _, err := ParseAnswer(string(r.Answer)); err != nil {
		return err
	}
	if _, err := ParseSeverity(string(r.Severity)); err != nil {
		return err
	}
	if r.Answer != AnswerNonConformance && r.Severity != SeverityNone {
		return fmt.Errorf("a severity belongs only on a non-conformance; this requirement is recorded as %q", r.Answer)
	}
	if r.Answer == AnswerNonConformance && r.Severity == SeverityNone {
		return fmt.Errorf("grade the non-conformance minor, major or critical so it can be ordered")
	}
	if !r.AssessedOn.Zero() && r.AssessedOn.After(Today()) {
		return fmt.Errorf("the assessment date %s is in the future", r.AssessedOn)
	}
	return nil
}

// maxTextBytes keeps a requirement a summary rather than a transcription. It
// is a licensing guard as much as a storage one: the factory is asked for its
// own short description, not for its customer's clause text.
const maxTextBytes = 600

// SectionTally counts one section of the loaded code. NotAssessed is a field
// of its own and is never folded into anything else.
type SectionTally struct {
	Section        string `json:"section"`
	Total          int    `json:"total"`
	Conforms       int    `json:"conforms"`
	Observation    int    `json:"observation"`
	NonConformance int    `json:"nonConformance"`
	NotApplicable  int    `json:"notApplicable"`
	NotAssessed    int    `json:"notAssessed"`
	// OpenCritical and OpenMajor count graded non-conformances in the section.
	OpenCritical int `json:"openCritical"`
	OpenMajor    int `json:"openMajor"`
	// WithoutCAPA counts non-conformances with no corrective action recorded.
	WithoutCAPA int `json:"withoutCAPA"`
}

// TallySections groups findings by the factory's own section names.
func TallySections(findings []Finding) []SectionTally {
	index := map[string]*SectionTally{}
	var order []string
	for _, f := range findings {
		section := strings.TrimSpace(f.Requirement.Section)
		if section == "" {
			section = "(no section)"
		}
		t, ok := index[section]
		if !ok {
			t = &SectionTally{Section: section}
			index[section] = t
			order = append(order, section)
		}
		t.Total++
		switch f.Status {
		case AnswerConforms:
			t.Conforms++
		case AnswerObservation:
			t.Observation++
		case AnswerNonConformance:
			t.NonConformance++
			switch f.Requirement.Severity {
			case SeverityCritical:
				t.OpenCritical++
			case SeverityMajor:
				t.OpenMajor++
			}
			if f.NeedsCAPA {
				t.WithoutCAPA++
			}
		case AnswerNotApplicable:
			t.NotApplicable++
		default:
			t.NotAssessed++
		}
	}
	sort.Strings(order)
	out := make([]SectionTally, 0, len(order))
	for _, section := range order {
		out = append(out, *index[section])
	}
	return out
}

// SortFindings orders a self-assessment worst first: critical non-conformances,
// then major, then minor, then the ones nobody has assessed — which sit above
// everything that has been answered, because an unanswered requirement is the
// thing most likely to surprise the factory on the day.
func SortFindings(findings []Finding) {
	rank := func(f Finding) int {
		switch f.Status {
		case AnswerNonConformance:
			return f.Requirement.Severity.rank() // 0, 1, 2
		case AnswerNotAssessed:
			return 3
		case AnswerObservation:
			return 4
		case AnswerNotApplicable:
			if f.MissingWhy {
				return 4
			}
			return 6
		case AnswerConforms:
			return 5
		}
		return 7
	}
	sort.SliceStable(findings, func(i, j int) bool {
		if a, b := rank(findings[i]), rank(findings[j]); a != b {
			return a < b
		}
		if findings[i].Requirement.Section != findings[j].Requirement.Section {
			return findings[i].Requirement.Section < findings[j].Requirement.Section
		}
		return findings[i].Requirement.Ref < findings[j].Requirement.Ref
	})
}
