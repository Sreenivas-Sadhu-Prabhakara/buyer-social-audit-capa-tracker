package audit

import (
	"strings"
	"testing"
)

// The whole point of this tool is that "nothing recorded" and "recorded and in
// date" are opposite claims. These tests exist to keep them opposite.

func doc(label string, mutate func(*Document)) Document {
	d := Document{Key: "doc-1", Label: label, Category: "Fire and building safety", Required: true}
	if mutate != nil {
		mutate(&d)
	}
	return d
}

func TestMissingIsNeverCompliant(t *testing.T) {
	asOf := MustParseDate("2026-12-15")
	r := Read(doc("Fire safety NOC", nil), asOf, Window{}, 60)

	if r.Status != StatusMissing {
		t.Fatalf("a row with nothing recorded is %q, want %q", r.Status, StatusMissing)
	}
	if !r.Blocking {
		t.Error("a required document with nothing recorded has to be blocking")
	}
	if r.Colour != "red" {
		t.Errorf("colour %q, want red", r.Colour)
	}
	if !r.EffectiveExpiry.Zero() {
		t.Errorf("a missing document cannot have an effective expiry, got %s", r.EffectiveExpiry)
	}
	// The label and basis must not be readable as good news.
	for _, bad := range []string{"valid", "compliant", "ok", "in date"} {
		if strings.Contains(strings.ToLower(r.Label), bad) {
			t.Errorf("the label for a missing document says %q, which reads as a pass: %q", bad, r.Label)
		}
	}
	if !strings.Contains(r.Basis, "absence") {
		t.Errorf("the basis for a missing document must say it is an absence, got %q", r.Basis)
	}
}

func TestMissingButNotRequiredIsNotBlocking(t *testing.T) {
	d := doc("Potable water test report", func(d *Document) { d.Required = false })
	r := Read(d, MustParseDate("2026-12-15"), Window{}, 60)
	if r.Status != StatusMissing {
		t.Fatalf("status %q, want missing — not required is still not recorded", r.Status)
	}
	if r.Blocking {
		t.Error("a row the factory has not marked required is not blocking")
	}
}

// An already-expired document reports the days it has been expired. It must
// never report "0 days left", which is what a naive countdown prints and is
// the single most dangerous label this tool could produce.
func TestExpiredReportsDaysElapsedNeverZeroDaysLeft(t *testing.T) {
	d := doc("Fire extinguisher refill record", func(d *Document) {
		d.Locator = "Maintenance cabinet"
		d.ExpiresOn = MustParseDate("2026-09-30")
		d.Confirmed = true
	})
	asOf := MustParseDate("2026-12-15")
	r := Read(d, asOf, Window{}, 60)

	if r.Status != StatusExpired {
		t.Fatalf("status %q, want expired", r.Status)
	}
	if r.DaysElapsed != 76 {
		t.Errorf("days elapsed %d, want 76 (30 Sep to 15 Dec 2026)", r.DaysElapsed)
	}
	if r.DaysLeft >= 0 {
		t.Errorf("days left on an expired document is %d; it must be negative so no caller can print it as a countdown", r.DaysLeft)
	}
	if r.Label != "expired 76 days ago" {
		t.Errorf("label %q, want \"expired 76 days ago\"", r.Label)
	}
	if strings.Contains(r.Label, "left") {
		t.Errorf("an expired document must not say anything is left: %q", r.Label)
	}
	if !r.Blocking {
		t.Error("a required document that has expired is blocking")
	}
}

func TestExpiredYesterdayReadsOneDay(t *testing.T) {
	d := doc("Factory licence", func(d *Document) {
		d.Locator = "HR cabinet 1"
		d.ExpiresOn = MustParseDate("2026-12-14")
	})
	r := Read(d, MustParseDate("2026-12-15"), Window{}, 60)
	if r.Status != StatusExpired || r.DaysElapsed != 1 {
		t.Fatalf("got %q / %d days, want expired / 1", r.Status, r.DaysElapsed)
	}
	if r.Label != "expired 1 day ago" {
		t.Errorf("label %q, want singular \"expired 1 day ago\"", r.Label)
	}
}

// A document is valid through the whole of its expiry date. The expiry day
// itself is nought days left and NOT expired; the day after, it is.
func TestExpiryDayItselfIsStillInDate(t *testing.T) {
	d := doc("Trade licence", func(d *Document) {
		d.Locator = "Office file"
		d.ExpiresOn = MustParseDate("2026-12-15")
	})
	r := Read(d, MustParseDate("2026-12-15"), Window{}, 60)
	if r.Status == StatusExpired {
		t.Fatal("a document is valid through the whole of its expiry date")
	}
	if r.DaysLeft != 0 {
		t.Errorf("days left %d, want 0 on the expiry day", r.DaysLeft)
	}
	if !strings.Contains(r.Label, "today") {
		t.Errorf("label %q should say it expires today", r.Label)
	}
}

// The case that catches factories out: in date today, not in date by the time
// the auditor arrives.
func TestExpiresMidAuditWindow(t *testing.T) {
	d := doc("Fire drill record", func(d *Document) {
		d.Locator = "Safety office, drill log"
		d.ExpiresOn = MustParseDate("2027-02-10")
		d.Confirmed = true
	})
	asOf := MustParseDate("2026-12-15")
	window := Window{From: MustParseDate("2027-02-01"), To: MustParseDate("2027-02-28")}

	// With a short lead this document is comfortably in date today...
	plain := Read(d, asOf, Window{}, 7)
	if plain.Status != StatusRecorded {
		t.Fatalf("without a window the status is %q, want recorded", plain.Status)
	}

	// ...and still expires in the middle of the audit.
	r := Read(d, asOf, window, 7)
	if r.Status != StatusExpiringSoon {
		t.Fatalf("status %q, want expiringSoon — it expires inside the audit window", r.Status)
	}
	if !strings.Contains(r.Label, "audit window") {
		t.Errorf("label %q should name the audit window", r.Label)
	}
	if !strings.Contains(r.Basis, "2027-02-28") {
		t.Errorf("basis %q should name the end of the window it was measured against", r.Basis)
	}
	if r.DaysLeft != 57 {
		t.Errorf("days left %d, want 57", r.DaysLeft)
	}
}

func TestExpiresInsideReminderLead(t *testing.T) {
	d := doc("ESI challan", func(d *Document) {
		d.Locator = "Accounts, challan folder"
		d.ExpiresOn = MustParseDate("2027-01-20")
	})
	r := Read(d, MustParseDate("2026-12-15"), Window{}, 60)
	if r.Status != StatusExpiringSoon {
		t.Fatalf("status %q, want expiringSoon", r.Status)
	}
	if !strings.Contains(r.Basis, "60 days reminder lead") {
		t.Errorf("basis %q should name the lead it was measured against", r.Basis)
	}
}

// A document type with no expiry configured reads "no expiry set". It must
// never read as valid, because nobody can call a date they never typed in
// current.
func TestNoExpiryConfiguredIsNotValid(t *testing.T) {
	d := doc("Recruitment and age-verification procedure", func(d *Document) {
		d.Locator = "HR policy binder"
		d.ValidityMonths = 0
	})
	r := Read(d, MustParseDate("2026-12-15"), Window{}, 60)

	if r.Status != StatusNoExpirySet {
		t.Fatalf("status %q, want %q", r.Status, StatusNoExpirySet)
	}
	if r.Label != "no expiry set" {
		t.Errorf("label %q, want \"no expiry set\"", r.Label)
	}
	for _, bad := range []string{"valid", "in date", "current", "compliant"} {
		if strings.Contains(strings.ToLower(r.Label), bad) {
			t.Errorf("label %q reads as a pass", r.Label)
		}
	}
	if !strings.Contains(r.Basis, "cannot say") {
		t.Errorf("basis %q must say the tool cannot say whether it is current", r.Basis)
	}
	if r.Colour == "green" {
		t.Error("no expiry set is not green")
	}
}

func TestIssuedPlusValidityDerivesExpiryAndNamesIt(t *testing.T) {
	d := doc("Pollution control consent", func(d *Document) {
		d.Locator = "Compliance cabinet"
		d.IssuedOn = MustParseDate("2026-01-01")
		d.ValidityMonths = 12
	})
	r := Read(d, MustParseDate("2026-12-15"), Window{}, 7)
	if got := r.EffectiveExpiry.String(); got != "2026-12-31" {
		t.Fatalf("effective expiry %q, want 2026-12-31", got)
	}
	if !strings.Contains(r.Basis, "issued 2026-01-01") || !strings.Contains(r.Basis, "12 months") {
		t.Errorf("basis %q must name the issue date and the validity period it derived from", r.Basis)
	}
}

func TestPrintedExpiryBeatsDerivedOne(t *testing.T) {
	d := doc("Factory licence", func(d *Document) {
		d.Locator = "Office file"
		d.IssuedOn = MustParseDate("2026-01-01")
		d.ValidityMonths = 12
		d.ExpiresOn = MustParseDate("2027-03-31")
	})
	if got := d.EffectiveExpiry().String(); got != "2027-03-31" {
		t.Fatalf("effective expiry %q, want the printed date 2027-03-31", got)
	}
}

// Every status names its basis and whether it has been confirmed.
func TestEveryStatusCarriesABasis(t *testing.T) {
	asOf := MustParseDate("2026-12-15")
	window := Window{From: MustParseDate("2027-02-01"), To: MustParseDate("2027-02-28")}
	cases := map[DocStatus]Document{
		StatusMissing:       doc("missing", nil),
		StatusNotApplicable: doc("na", func(d *Document) { d.Required = false; d.NotApplicable = true; d.Why = "no boiler on site" }),
		StatusNoExpirySet:   doc("noexp", func(d *Document) { d.Locator = "x" }),
		StatusExpired:       doc("expired", func(d *Document) { d.Locator = "x"; d.ExpiresOn = MustParseDate("2026-01-01") }),
		StatusExpiringSoon:  doc("soon", func(d *Document) { d.Locator = "x"; d.ExpiresOn = MustParseDate("2027-02-15") }),
		StatusRecorded:      doc("fine", func(d *Document) { d.Locator = "x"; d.ExpiresOn = MustParseDate("2030-01-01") }),
	}
	for want, d := range cases {
		r := Read(d, asOf, window, 7)
		if r.Status != want {
			t.Errorf("%s: status came out as %q", want, r.Status)
		}
		if strings.TrimSpace(r.Basis) == "" {
			t.Errorf("%s: no basis given", want)
		}
		if strings.TrimSpace(r.Label) == "" {
			t.Errorf("%s: no label given", want)
		}
		if r.Confirmed != d.Confirmed {
			t.Errorf("%s: confirmed flag not surfaced", want)
		}
	}
}

func TestUnconfirmedDatesSaySo(t *testing.T) {
	d := doc("Fire NOC", func(d *Document) {
		d.Locator = "x"
		d.ExpiresOn = MustParseDate("2030-01-01")
		d.Confirmed = false
	})
	r := Read(d, MustParseDate("2026-12-15"), Window{}, 7)
	if !strings.Contains(r.Basis, "nobody has confirmed") {
		t.Errorf("an unconfirmed row must say so in its basis, got %q", r.Basis)
	}
	d.Confirmed = true
	if strings.Contains(Read(d, MustParseDate("2026-12-15"), Window{}, 7).Basis, "nobody has confirmed") {
		t.Error("a confirmed row should not carry the unconfirmed note")
	}
}

func TestNotApplicableWithoutAReasonIsFlagged(t *testing.T) {
	d := doc("Creche facility", func(d *Document) { d.Required = false; d.NotApplicable = true })
	r := Read(d, MustParseDate("2026-12-15"), Window{}, 7)
	if r.Status != StatusNotApplicable {
		t.Fatalf("status %q, want notApplicable", r.Status)
	}
	if r.Colour != "amber" {
		t.Errorf("colour %q — not applicable with no reason is not a settled row", r.Colour)
	}
	if !strings.Contains(r.Label, "no reason") {
		t.Errorf("label %q should say the reason is missing", r.Label)
	}
}

// "missing" must be its own column in every roll-up, with the required subset
// counted separately so the headline can name what is blocking.
func TestTallyKeepsMissingAsItsOwnCategory(t *testing.T) {
	asOf := MustParseDate("2026-12-15")
	docs := []Document{
		doc("a", nil), // required, nothing recorded
		doc("b", func(d *Document) { d.Required = false }), // not required, nothing recorded
		doc("c", func(d *Document) { d.Locator = "x"; d.ExpiresOn = MustParseDate("2026-01-01") }),
		doc("d", func(d *Document) { d.Locator = "x"; d.ExpiresOn = MustParseDate("2030-01-01"); d.Confirmed = true }),
		doc("e", func(d *Document) { d.Locator = "x" }),
		doc("f", func(d *Document) { d.Required = false; d.NotApplicable = true; d.Why = "not a wet process" }),
	}
	readings := make([]DocReading, 0, len(docs))
	for _, d := range docs {
		readings = append(readings, Read(d, asOf, Window{}, 7))
	}
	t2 := TallyAll(readings)

	if t2.Total != 6 {
		t.Fatalf("total %d, want 6", t2.Total)
	}
	if t2.Missing != 2 {
		t.Errorf("missing %d, want 2", t2.Missing)
	}
	if t2.RequiredMissing != 1 {
		t.Errorf("required and missing %d, want 1", t2.RequiredMissing)
	}
	if t2.Expired != 1 || t2.RequiredExpired != 1 {
		t.Errorf("expired %d / required expired %d, want 1 / 1", t2.Expired, t2.RequiredExpired)
	}
	if t2.Recorded != 1 {
		t.Errorf("recorded %d, want 1 — only one row is recorded and in date", t2.Recorded)
	}
	if t2.NoExpirySet != 1 {
		t.Errorf("no expiry set %d, want 1", t2.NoExpirySet)
	}
	if t2.NotApplicable != 1 {
		t.Errorf("not applicable %d, want 1", t2.NotApplicable)
	}
	// Every row is accounted for in exactly one status column: nothing is
	// quietly absorbed.
	sum := t2.Recorded + t2.ExpiringSoon + t2.NoExpirySet + t2.Expired + t2.Missing + t2.NotApplicable
	if sum != t2.Total {
		t.Errorf("the status columns add to %d but the total is %d; a row is being double-counted or lost", sum, t2.Total)
	}
	if t2.Unconfirmed != 2 {
		t.Errorf("unconfirmed %d, want 2 (the expired row and the no-expiry row)", t2.Unconfirmed)
	}
}

func TestTallyByCategoryAlsoKeepsMissing(t *testing.T) {
	asOf := MustParseDate("2026-12-15")
	readings := []DocReading{
		Read(doc("a", func(d *Document) { d.Category = "Fire" }), asOf, Window{}, 7),
		Read(doc("b", func(d *Document) { d.Category = "Wages"; d.Locator = "x"; d.ExpiresOn = MustParseDate("2030-01-01") }), asOf, Window{}, 7),
	}
	tallies := TallyDocuments(readings)
	if len(tallies) != 2 {
		t.Fatalf("%d categories, want 2", len(tallies))
	}
	for _, tl := range tallies {
		switch tl.Category {
		case "Fire":
			if tl.Missing != 1 || tl.RequiredMissing != 1 {
				t.Errorf("Fire: missing %d / required missing %d, want 1 / 1", tl.Missing, tl.RequiredMissing)
			}
		case "Wages":
			if tl.Recorded != 1 || tl.Missing != 0 {
				t.Errorf("Wages: recorded %d / missing %d, want 1 / 0", tl.Recorded, tl.Missing)
			}
		default:
			t.Errorf("unexpected category %q", tl.Category)
		}
	}
}

func TestSortPutsExpiredAndMissingFirst(t *testing.T) {
	asOf := MustParseDate("2026-12-15")
	readings := []DocReading{
		Read(doc("fine", func(d *Document) { d.Locator = "x"; d.ExpiresOn = MustParseDate("2030-01-01") }), asOf, Window{}, 7),
		Read(doc("gone", func(d *Document) { d.Required = false; d.NotApplicable = true; d.Why = "n/a" }), asOf, Window{}, 7),
		Read(doc("missing", nil), asOf, Window{}, 7),
		Read(doc("expired", func(d *Document) { d.Locator = "x"; d.ExpiresOn = MustParseDate("2026-01-01") }), asOf, Window{}, 7),
	}
	SortReadings(readings)
	want := []DocStatus{StatusExpired, StatusMissing, StatusRecorded, StatusNotApplicable}
	for i, w := range want {
		if readings[i].Status != w {
			t.Errorf("position %d is %q, want %q", i, readings[i].Status, w)
		}
	}
}

func TestDocumentValidation(t *testing.T) {
	cases := []struct {
		name string
		doc  Document
		want string
	}{
		{"no label", Document{}, "label"},
		{"expiry before issue", doc("x", func(d *Document) {
			d.IssuedOn = MustParseDate("2026-06-01")
			d.ExpiresOn = MustParseDate("2026-01-01")
		}), "before it was issued"},
		{"required and not applicable", doc("x", func(d *Document) { d.NotApplicable = true }), "both"},
		{"bad hash", doc("x", func(d *Document) { d.ContentSHA256 = "nothex" }), "SHA-256"},
		{"silly validity", doc("x", func(d *Document) { d.ValidityMonths = -3 }), "validity period"},
	}
	for _, c := range cases {
		err := c.doc.Validate()
		if err == nil {
			t.Errorf("%s: expected an error", c.name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %q does not mention %q", c.name, err, c.want)
		}
	}
	good := doc("x", func(d *Document) {
		d.ContentSHA256 = strings.Repeat("ab", 32)
		d.ValidityMonths = 12
		d.IssuedOn = MustParseDate("2026-01-01")
	})
	if err := good.Validate(); err != nil {
		t.Errorf("a good row was rejected: %v", err)
	}
}

func TestStarterRowsCarryNoDates(t *testing.T) {
	rows := StarterRows()
	if len(rows) == 0 {
		t.Fatal("there should be some starting labels")
	}
	for _, d := range rows {
		if !d.IssuedOn.Zero() || !d.ExpiresOn.Zero() || d.ValidityMonths != 0 {
			t.Errorf("%q ships with a date or a validity period; this tool seeds none", d.Label)
		}
		if d.Required {
			t.Errorf("%q ships marked required; only the factory's own loaded code says what is required", d.Label)
		}
		if d.Recorded() {
			t.Errorf("%q reads as recorded before anybody filled it in", d.Label)
		}
		if Read(d, Today(), Window{}, 60).Status != StatusMissing {
			t.Errorf("%q does not read as missing out of the box", d.Label)
		}
	}
}

func TestWindowValidation(t *testing.T) {
	if err := (Window{From: MustParseDate("2027-03-01"), To: MustParseDate("2027-02-01")}).Validate(); err == nil {
		t.Error("a window that ends before it starts should be rejected")
	}
	if err := (Window{From: MustParseDate("2027-02-01")}).Validate(); err == nil {
		t.Error("half a window should be rejected")
	}
	if err := (Window{}).Validate(); err != nil {
		t.Errorf("no window at all is fine: %v", err)
	}
}
