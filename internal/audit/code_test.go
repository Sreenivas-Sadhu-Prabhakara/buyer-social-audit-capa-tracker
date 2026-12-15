package audit

import (
	"strings"
	"testing"
)

func TestSchemesAreNamedAndNothingElseIsShipped(t *testing.T) {
	names := AllSchemes()
	if len(names) < 4 {
		t.Fatalf("%d schemes, want at least the four the catalog names", len(names))
	}
	for _, s := range names {
		if s.Label == "" || s.Owner == "" {
			t.Errorf("%q has no label or no owner named", s.Code)
		}
	}
	// A scheme carries a name and an owner and nothing that could be its
	// content: no sections, no clauses, no questions. If somebody adds a
	// Sections or Questions field to SchemeInfo, this is where the argument
	// has to be had, because that content is not ours to ship.
	if got, err := ParseScheme("SMETA"); err != nil || got != SchemeSMETA {
		t.Errorf("ParseScheme(SMETA) = %q, %v", got, err)
	}
	if _, err := ParseScheme("made-up"); err == nil {
		t.Error("an unknown scheme should be refused")
	}
	if SchemeSMETA.Label() != "SMETA / Sedex" {
		t.Errorf("label %q", SchemeSMETA.Label())
	}
}

func req(mutate func(*Requirement)) Requirement {
	q := Requirement{ID: "req-1", Ref: "4.2", Section: "Health and safety",
		Text: "machine guarding on cutting equipment", Answer: AnswerNotAssessed}
	if mutate != nil {
		mutate(&q)
	}
	return q
}

// The line that matters most on the self-assessment side: an unanswered
// requirement is an absence, not a pass.
func TestNotAssessedIsNeverAPass(t *testing.T) {
	f := Assess(req(nil), false)
	if f.Status != AnswerNotAssessed {
		t.Fatalf("status %q", f.Status)
	}
	if f.Colour == "green" {
		t.Error("not assessed is not green")
	}
	for _, bad := range []string{"met", "conform", "compliant", "pass", "ok"} {
		if strings.Contains(strings.ToLower(f.Label), bad) {
			t.Errorf("label %q reads as a pass", f.Label)
		}
	}
	if !strings.Contains(f.Basis, "absence, not a pass") {
		t.Errorf("basis %q must say what it is", f.Basis)
	}
	if f.Confirmed {
		t.Error("nothing here is ever confirmed")
	}
}

func TestAnEmptyAnswerBecomesNotAssessed(t *testing.T) {
	f := Assess(req(func(q *Requirement) { q.Answer = "" }), false)
	if f.Status != AnswerNotAssessed {
		t.Fatalf("an unset answer came out as %q", f.Status)
	}
}

func TestConformsIsTheFactorysOwnViewAndSaysSo(t *testing.T) {
	f := Assess(req(func(q *Requirement) { q.Answer = AnswerConforms }), false)
	if f.Status != AnswerConforms || f.Colour != "green" {
		t.Fatalf("got %q / %q", f.Status, f.Colour)
	}
	if f.Confirmed {
		t.Fatal("a self-assessment is confirmed by nobody")
	}
	if !strings.Contains(f.Basis, "not verified by anyone outside this factory") {
		t.Errorf("basis %q must say nobody outside confirmed it", f.Basis)
	}
}

func TestNonConformanceWithoutACorrectiveActionIsFlagged(t *testing.T) {
	q := req(func(q *Requirement) { q.Answer = AnswerNonConformance; q.Severity = SeverityMajor })
	if f := Assess(q, false); !f.NeedsCAPA {
		t.Error("a non-conformance with nothing raised against it has to be flagged")
	}
	if f := Assess(q, true); f.NeedsCAPA {
		t.Error("a non-conformance with an action raised is not flagged")
	}
}

func TestNotApplicableNeedsAReason(t *testing.T) {
	bare := Assess(req(func(q *Requirement) { q.Answer = AnswerNotApplicable }), false)
	if !bare.MissingWhy {
		t.Fatal("not applicable with no reason has to be flagged")
	}
	if bare.Colour != "amber" {
		t.Errorf("colour %q — an unexplained exclusion is not settled", bare.Colour)
	}
	withReason := Assess(req(func(q *Requirement) {
		q.Answer = AnswerNotApplicable
		q.Why = "no dormitory on this site"
	}), false)
	if withReason.MissingWhy {
		t.Error("a reason was given")
	}
	if !strings.Contains(withReason.Basis, "no dormitory on this site") {
		t.Errorf("basis %q should quote the factory's own reason", withReason.Basis)
	}
	if !strings.Contains(withReason.Basis, "auditor may disagree") {
		t.Errorf("basis %q should say an auditor may disagree", withReason.Basis)
	}
}

func TestEveryFindingCarriesABasis(t *testing.T) {
	for _, a := range []Answer{AnswerNotAssessed, AnswerConforms, AnswerObservation, AnswerNonConformance, AnswerNotApplicable} {
		q := req(func(q *Requirement) {
			q.Answer = a
			if a == AnswerNonConformance {
				q.Severity = SeverityMinor
			}
			if a == AnswerNotApplicable {
				q.Why = "because"
			}
		})
		f := Assess(q, true)
		if strings.TrimSpace(f.Basis) == "" {
			t.Errorf("%s: no basis", a)
		}
		if strings.TrimSpace(f.Label) == "" {
			t.Errorf("%s: no label", a)
		}
		if f.Confirmed {
			t.Errorf("%s: confirmed is true; this tool never confirms anything", a)
		}
	}
}

func TestRequirementValidation(t *testing.T) {
	cases := []struct {
		name string
		req  Requirement
		want string
	}{
		{"empty", Requirement{}, "clause reference or a line of text"},
		{"bad answer", req(func(q *Requirement) { q.Answer = "fine" }), "not an answer"},
		{"severity on a pass", req(func(q *Requirement) { q.Answer = AnswerConforms; q.Severity = SeverityMajor }), "belongs only on a non-conformance"},
		{"ungraded non-conformance", req(func(q *Requirement) { q.Answer = AnswerNonConformance }), "minor, major or critical"},
		{"future assessment", req(func(q *Requirement) { q.AssessedOn = AddDays(Today(), 1) }), "in the future"},
		{"pasted clause", req(func(q *Requirement) { q.Text = strings.Repeat("x", maxTextBytes+1) }), "summarise it in your own words"},
	}
	for _, c := range cases {
		err := c.req.Validate()
		if err == nil {
			t.Errorf("%s: expected an error", c.name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %q does not mention %q", c.name, err, c.want)
		}
	}
	if err := req(func(q *Requirement) { q.Answer = AnswerNonConformance; q.Severity = SeverityCritical }).Validate(); err != nil {
		t.Errorf("a graded non-conformance was rejected: %v", err)
	}
}

// Not-assessed is a column of its own in the section roll-up and is never
// folded into anything that reads as a pass.
func TestSectionTallyKeepsNotAssessedApart(t *testing.T) {
	findings := []Finding{
		Assess(req(func(q *Requirement) { q.ID = "a"; q.Answer = AnswerConforms }), false),
		Assess(req(func(q *Requirement) { q.ID = "b" }), false), // not assessed
		Assess(req(func(q *Requirement) { q.ID = "c" }), false), // not assessed
		Assess(req(func(q *Requirement) {
			q.ID = "d"
			q.Answer = AnswerNonConformance
			q.Severity = SeverityCritical
		}), false),
		Assess(req(func(q *Requirement) {
			q.ID = "e"
			q.Section = "Wages"
			q.Answer = AnswerNotApplicable
			q.Why = "no piece rate here"
		}), false),
	}
	tallies := TallySections(findings)
	if len(tallies) != 2 {
		t.Fatalf("%d sections, want 2", len(tallies))
	}
	var hs SectionTally
	for _, tl := range tallies {
		if tl.Section == "Health and safety" {
			hs = tl
		}
	}
	if hs.Total != 4 {
		t.Fatalf("Health and safety total %d, want 4", hs.Total)
	}
	if hs.NotAssessed != 2 {
		t.Errorf("not assessed %d, want 2", hs.NotAssessed)
	}
	if hs.Conforms != 1 {
		t.Errorf("conforms %d, want 1 — the unanswered ones must not land here", hs.Conforms)
	}
	if hs.NonConformance != 1 || hs.OpenCritical != 1 || hs.WithoutCAPA != 1 {
		t.Errorf("non-conformance %d / critical %d / without CAPA %d, want 1 / 1 / 1",
			hs.NonConformance, hs.OpenCritical, hs.WithoutCAPA)
	}
	sum := hs.Conforms + hs.Observation + hs.NonConformance + hs.NotApplicable + hs.NotAssessed
	if sum != hs.Total {
		t.Errorf("the answer columns add to %d but the total is %d", sum, hs.Total)
	}
}

func TestSortPutsCriticalFirstAndUnassessedAboveAnswered(t *testing.T) {
	findings := []Finding{
		Assess(req(func(q *Requirement) { q.ID = "pass"; q.Ref = "1"; q.Answer = AnswerConforms }), false),
		Assess(req(func(q *Requirement) { q.ID = "unseen"; q.Ref = "2" }), false),
		Assess(req(func(q *Requirement) {
			q.ID = "minor"
			q.Ref = "3"
			q.Answer = AnswerNonConformance
			q.Severity = SeverityMinor
		}), true),
		Assess(req(func(q *Requirement) {
			q.ID = "crit"
			q.Ref = "4"
			q.Answer = AnswerNonConformance
			q.Severity = SeverityCritical
		}), true),
	}
	SortFindings(findings)
	want := []string{"crit", "minor", "unseen", "pass"}
	for i, id := range want {
		if findings[i].Requirement.ID != id {
			t.Errorf("position %d is %q, want %q", i, findings[i].Requirement.ID, id)
		}
	}
}
