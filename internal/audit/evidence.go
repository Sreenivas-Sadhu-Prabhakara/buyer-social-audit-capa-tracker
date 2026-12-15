package audit

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// The evidence vault.
//
// It holds no documents. Every row is a REFERENCE to a document kept
// somewhere else — a cabinet, a folder, a shelf — plus the dates on it and,
// if the factory chose to compute one, a hash of its own scan. That is a
// deliberate limit and not a missing feature: see the README. Age proofs and
// wage registers are the most sensitive paper in a garment factory, and a tool
// that held copies of them would be a tool that could leak them.
//
// Nothing in a vault row may name a worker. The interface says so on the
// field, the README says so, and the export filenames are fixed strings that
// carry nothing from the data.

// DocStatus is the state of one vault row. There are six, and the distance
// between the first two is the whole point of this tool: nothing recorded is
// NOT the same claim as recorded and in date, and an audit-readiness board
// that blurs them is worse than no board at all.
type DocStatus string

const (
	// StatusMissing is a row with nothing recorded against it. Not a pass, not
	// a fail — an absence, counted as its own category everywhere it appears.
	StatusMissing DocStatus = "missing"
	// StatusNotApplicable is a document the factory says it does not need,
	// which is only an answer when it carries a reason.
	StatusNotApplicable DocStatus = "notApplicable"
	// StatusNoExpirySet is recorded, with no validity period or expiry date
	// configured. It reads "no expiry set" and never "valid", because nobody
	// can call a date they never typed in current.
	StatusNoExpirySet DocStatus = "noExpirySet"
	// StatusExpired is past its expiry date, reported with the days elapsed.
	StatusExpired DocStatus = "expired"
	// StatusExpiringSoon is in date today and will not be by the time the
	// audit window closes, or is inside the reminder lead.
	StatusExpiringSoon DocStatus = "expiringSoon"
	// StatusRecorded is recorded, dated, and in date for the whole window.
	StatusRecorded DocStatus = "recorded"
)

// AllDocStatuses is every status, in board order, so a roll-up can be printed
// without a hand-written list that forgets one.
func AllDocStatuses() []DocStatus {
	return []DocStatus{StatusExpired, StatusMissing, StatusExpiringSoon, StatusNoExpirySet, StatusRecorded, StatusNotApplicable}
}

// Document is one slot in the vault: what the document is, where it is kept,
// the dates on it, and whether the factory has confirmed those dates against
// the paper itself.
//
// One slot is one document. A register that is filed monthly — PF or ESI
// challans, a wage sheet — is kept as one slot per period, named by the
// period, so that a gap in the run is visible as a missing slot rather than
// hidden inside a single row that says "challans: yes".
type Document struct {
	// Key is this tool's own handle, stable across edits.
	Key string `json:"key"`
	// Label is what the document is called, in the factory's words.
	Label string `json:"label"`
	// Category groups the vault for the roll-up.
	Category string `json:"category"`
	// Sensitive marks a row holding or pointing at personal data — age proofs,
	// wage registers, medical records. The interface warns on these and the
	// README names them.
	Sensitive bool `json:"sensitive"`
	// Required is whether the code the factory loaded calls for this document.
	// A required row with nothing recorded is the board's loudest line.
	Required bool `json:"required"`
	// NotApplicable, with a reason, takes the row out of the required count.
	NotApplicable bool   `json:"notApplicable"`
	Why           string `json:"why"`
	// Locator is where the paper is kept, in the factory's own words:
	// "HR cabinet 2, folder A". NEVER a worker's name or ID number.
	Locator string `json:"locator"`
	// Coverage is the factory's own note on how complete the file is — "42 of
	// 42 production workers on file". A count, never a list of people.
	Coverage string `json:"coverage"`
	// IssuedOn is the date on the document.
	IssuedOn Date `json:"issuedOn"`
	// ValidityMonths is the period the factory has configured for this
	// document type. Zero means NO EXPIRY HAS BEEN CONFIGURED, which is a
	// state of its own and is never read as "valid".
	ValidityMonths int `json:"validityMonths"`
	// ExpiresOn, when set, is the date printed on the document and wins over
	// anything derived from the validity period.
	ExpiresOn Date `json:"expiresOn"`
	// ContentSHA256 is a hash of the factory's own scan, computed by the
	// factory with its own tools. The tool stores the hex string and never the
	// file. It lets the factory show later that the scan it produces at the
	// audit is the one it recorded now.
	ContentSHA256 string `json:"contentSha256"`
	// Confirmed is whether a person has checked these dates against the paper.
	// Until they have, every status built from them says so.
	Confirmed bool `json:"confirmed"`
	// RecordedAt is this tool's clock when the row was last written. It is not
	// settable from a request; see Register.PutDocument.
	RecordedAt string `json:"recordedAt"`
}

// Window is the stretch of days the factory is preparing for: the audit visit
// itself, or the whole period a buyer said the audit would fall in. A document
// that is in date today and expires before the window closes is the one that
// catches factories out, so the window is a first-class input to every status.
type Window struct {
	From Date `json:"from"`
	To   Date `json:"to"`
}

// Set reports whether a window has been given.
func (w Window) Set() bool { return !w.From.Zero() && !w.To.Zero() }

// Validate rejects a window that runs backwards.
func (w Window) Validate() error {
	if w.From.Zero() != w.To.Zero() {
		return fmt.Errorf("an audit window needs both a start and an end date")
	}
	if w.Set() && w.To.Before(w.From) {
		return fmt.Errorf("the audit window ends on %s, before it starts on %s", w.To, w.From)
	}
	return nil
}

// DocReading is the tool's reading of one vault row on one day: the status,
// the days behind it, the basis it rests on in words, and whether a person has
// confirmed the dates.
type DocReading struct {
	Document Document  `json:"document"`
	Status   DocStatus `json:"status"`
	Label    string    `json:"label"`
	Colour   string    `json:"colour"`
	// Basis names what the status rests on. Every status has one.
	Basis string `json:"basis"`
	// Confirmed is the row's own confirmed flag, surfaced so the interface
	// cannot print a status without printing whether it was checked.
	Confirmed bool `json:"confirmed"`
	// EffectiveExpiry is the date the status was computed against, derived
	// from the printed expiry or from issue plus validity. Zero where none.
	EffectiveExpiry Date `json:"effectiveExpiry"`
	// DaysLeft is whole days from the day being asked about to the expiry:
	// zero on the expiry day itself, which is still in date. It is meaningless
	// for an expired document and the interface uses DaysElapsed there.
	DaysLeft int `json:"daysLeft"`
	// DaysElapsed is how long a document has been expired, zero otherwise. An
	// expired document NEVER reports "0 days left"; it reports days elapsed.
	DaysElapsed int `json:"daysElapsed"`
	// Blocking is a required document that is missing or expired — the two
	// states that have to be fixed before the factory can say the file is
	// complete, and the only two the headline counts as blocking.
	Blocking bool `json:"blocking"`
}

// Read is the whole expiry rule, and the only place it is written.
//
// Precedence, and the order matters:
//  1. not applicable, because the factory took it out of scope;
//  2. nothing recorded — MISSING, which outranks every date question, because
//     there is no date to ask about;
//  3. no expiry configured — "no expiry set", never "valid";
//  4. past its expiry — EXPIRED, with days elapsed;
//  5. expires inside the audit window or the reminder lead — EXPIRING SOON;
//  6. otherwise recorded and in date.
func Read(d Document, asOf Date, window Window, leadDays int) DocReading {
	r := DocReading{Document: d, Confirmed: d.Confirmed}

	unconfirmed := ""
	if !d.Confirmed {
		unconfirmed = "; nobody has confirmed these dates against the document itself"
	}

	switch {
	case d.NotApplicable:
		r.Status = StatusNotApplicable
		r.Colour = "grey"
		if strings.TrimSpace(d.Why) == "" {
			r.Label = "not applicable, with no reason recorded"
			r.Colour = "amber"
			r.Basis = "you marked this out of scope and gave no reason; an auditor will ask for one"
			return r
		}
		r.Label = "not applicable here"
		r.Basis = "your own reason: " + strings.TrimSpace(d.Why)
		return r

	case !d.Recorded():
		r.Status = StatusMissing
		r.Colour = "red"
		r.Label = "nothing recorded"
		r.Blocking = d.Required
		if d.Required {
			r.Basis = "the code you loaded calls for this document and the vault holds nothing against it — this is not a pass, it is an absence"
			return r
		}
		r.Colour = "slate"
		r.Basis = "nothing has been recorded against this row; you have not marked it required, so it is not counted as blocking"
		return r
	}

	r.EffectiveExpiry = d.EffectiveExpiry()
	if r.EffectiveExpiry.Zero() {
		r.Status = StatusNoExpirySet
		r.Colour = "amber"
		r.Label = "no expiry set"
		r.Basis = "a reference is recorded but no expiry date and no validity period were given for it, so this tool cannot say whether it is current" + unconfirmed
		return r
	}

	left := DaysBetween(asOf, r.EffectiveExpiry)
	var basis string
	if d.ExpiresOn.Zero() && !d.IssuedOn.Zero() && d.ValidityMonths > 0 {
		basis = fmt.Sprintf("issued %s plus the %s validity you configured, giving expiry %s",
			d.IssuedOn, plural(d.ValidityMonths, "month", "months"), r.EffectiveExpiry)
	} else {
		basis = "expiry date you recorded: " + r.EffectiveExpiry.String()
	}

	switch {
	case left < 0:
		r.Status = StatusExpired
		r.DaysElapsed = -left
		r.DaysLeft = left
		r.Colour = "red"
		r.Label = "expired " + plural(r.DaysElapsed, "day", "days") + " ago"
		r.Basis = basis + unconfirmed
		r.Blocking = d.Required
		return r

	case window.Set() && !r.EffectiveExpiry.After(window.To):
		r.Status = StatusExpiringSoon
		r.DaysLeft = left
		r.Colour = "amber"
		if left == 0 {
			r.Label = "expires today, inside the audit window"
		} else {
			r.Label = plural(left, "day", "days") + " left — expires inside the audit window"
		}
		r.Basis = fmt.Sprintf("%s, which falls on or before %s, the end of the audit window you set%s",
			basis, window.To, unconfirmed)
		return r

	case leadDays > 0 && left <= leadDays:
		r.Status = StatusExpiringSoon
		r.DaysLeft = left
		r.Colour = "amber"
		if left == 0 {
			r.Label = "expires today"
		} else {
			r.Label = plural(left, "day", "days") + " left"
		}
		r.Basis = fmt.Sprintf("%s, inside the %s reminder lead you set%s",
			basis, plural(leadDays, "day", "days"), unconfirmed)
		return r

	default:
		r.Status = StatusRecorded
		r.DaysLeft = left
		r.Colour = "green"
		r.Label = plural(left, "day", "days") + " left"
		r.Basis = basis + unconfirmed
		return r
	}
}

// Recorded reports whether anything at all has been put against the row. A row
// with no reference, no issue date and no expiry date is MISSING, whatever
// label it carries.
func (d Document) Recorded() bool {
	return strings.TrimSpace(d.Locator) != "" || !d.IssuedOn.Zero() || !d.ExpiresOn.Zero() ||
		strings.TrimSpace(d.ContentSHA256) != ""
}

// EffectiveExpiry is the date the status is computed against: the printed
// expiry if the factory typed one, otherwise issue plus the configured
// validity, otherwise none at all.
func (d Document) EffectiveExpiry() Date {
	if !d.ExpiresOn.Zero() {
		return d.ExpiresOn
	}
	if !d.IssuedOn.Zero() && d.ValidityMonths > 0 {
		return ExpiryFrom(d.IssuedOn, d.ValidityMonths)
	}
	return Date{}
}

// sha256Hex matches a lowercase or uppercase 64-character hex digest.
var sha256Hex = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

// Validate checks one vault row before it is saved.
func (d Document) Validate() error {
	if strings.TrimSpace(d.Label) == "" {
		return fmt.Errorf("a vault row needs a label saying what the document is")
	}
	if len(d.Label) > 200 || len(d.Category) > 120 || len(d.Locator) > 300 || len(d.Coverage) > 300 {
		return fmt.Errorf("one of the text fields on %q is longer than this tool will store", d.Label)
	}
	if len(d.Why) > maxTextBytes {
		return fmt.Errorf("that reason is longer than this tool will store (%d characters)", maxTextBytes)
	}
	if d.ValidityMonths < 0 || d.ValidityMonths > 600 {
		return fmt.Errorf("a validity period of %d months is not one this tool will store; leave it at nought if the document does not expire or you do not know the period", d.ValidityMonths)
	}
	if s := strings.TrimSpace(d.ContentSHA256); s != "" && !sha256Hex.MatchString(s) {
		return fmt.Errorf("the content hash on %q is not a 64-character SHA-256 hex digest", d.Label)
	}
	if !d.IssuedOn.Zero() && !d.ExpiresOn.Zero() && d.ExpiresOn.Before(d.IssuedOn) {
		return fmt.Errorf("%q expires on %s, before it was issued on %s", d.Label, d.ExpiresOn, d.IssuedOn)
	}
	if d.NotApplicable && d.Required {
		return fmt.Errorf("%q cannot be both required by the code and not applicable here", d.Label)
	}
	return nil
}

// DocTally counts one category of the vault. Every status has its own field;
// there is no "other" bucket and no total that quietly absorbs the absences.
type DocTally struct {
	Category      string `json:"category"`
	Total         int    `json:"total"`
	Recorded      int    `json:"recorded"`
	ExpiringSoon  int    `json:"expiringSoon"`
	NoExpirySet   int    `json:"noExpirySet"`
	Expired       int    `json:"expired"`
	Missing       int    `json:"missing"`
	NotApplicable int    `json:"notApplicable"`
	// RequiredMissing and RequiredExpired are the blocking subsets: a document
	// the loaded code calls for, with nothing recorded or with a date gone by.
	RequiredMissing int `json:"requiredMissing"`
	RequiredExpired int `json:"requiredExpired"`
	// Unconfirmed counts rows whose dates nobody has checked against the paper.
	Unconfirmed int `json:"unconfirmed"`
	// Sensitive counts rows holding references to personal data.
	Sensitive int `json:"sensitive"`
}

// TallyDocuments groups readings by the factory's own category names.
func TallyDocuments(readings []DocReading) []DocTally {
	index := map[string]*DocTally{}
	var order []string
	for _, r := range readings {
		category := strings.TrimSpace(r.Document.Category)
		if category == "" {
			category = "(no category)"
		}
		t, ok := index[category]
		if !ok {
			t = &DocTally{Category: category}
			index[category] = t
			order = append(order, category)
		}
		t.Total++
		addDocStatus(t, r)
	}
	sort.Strings(order)
	out := make([]DocTally, 0, len(order))
	for _, category := range order {
		out = append(out, *index[category])
	}
	return out
}

// TallyAll counts every reading into one tally, for the headline strip.
func TallyAll(readings []DocReading) DocTally {
	t := DocTally{Category: "all"}
	for _, r := range readings {
		t.Total++
		addDocStatus(&t, r)
	}
	return t
}

func addDocStatus(t *DocTally, r DocReading) {
	switch r.Status {
	case StatusRecorded:
		t.Recorded++
	case StatusExpiringSoon:
		t.ExpiringSoon++
	case StatusNoExpirySet:
		t.NoExpirySet++
	case StatusExpired:
		t.Expired++
		if r.Document.Required {
			t.RequiredExpired++
		}
	case StatusMissing:
		t.Missing++
		if r.Document.Required {
			t.RequiredMissing++
		}
	case StatusNotApplicable:
		t.NotApplicable++
	}
	if r.Status != StatusMissing && r.Status != StatusNotApplicable && !r.Document.Confirmed {
		t.Unconfirmed++
	}
	if r.Document.Sensitive {
		t.Sensitive++
	}
}

// SortReadings orders the vault worst first: expired, then missing-and-
// required, then the rest of the absences, then what is merely expiring.
func SortReadings(readings []DocReading) {
	rank := func(r DocReading) int {
		switch r.Status {
		case StatusExpired:
			return 0
		case StatusMissing:
			if r.Document.Required {
				return 1
			}
			return 4
		case StatusExpiringSoon:
			return 2
		case StatusNoExpirySet:
			return 3
		case StatusRecorded:
			return 5
		case StatusNotApplicable:
			return 6
		}
		return 7
	}
	sort.SliceStable(readings, func(i, j int) bool {
		if a, b := rank(readings[i]), rank(readings[j]); a != b {
			return a < b
		}
		ei, ej := readings[i].EffectiveExpiry, readings[j].EffectiveExpiry
		if !ei.Zero() && !ej.Zero() && ei != ej {
			return ei.Before(ej)
		}
		return readings[i].Document.Label < readings[j].Document.Label
	})
}

// StarterRows are empty vault slots with a label and a category and NOTHING
// ELSE — no dates, no validity periods, no legal assertion of any kind. They
// exist so a factory does not start at a blank page; every one of them reads
// "nothing recorded" until somebody fills it in, and the periods are left at
// nought deliberately, because the validity of a fire NOC or a licence depends
// on the authority that issued it and no national figure exists to seed.
//
// Delete the ones that do not apply to you and add your own. The labels are
// generic document names, not any audit scheme's content.
func StarterRows() []Document {
	type row struct {
		label     string
		category  string
		sensitive bool
	}
	rows := []row{
		{"Fire safety NOC / fire safety certificate", "Fire and building safety", false},
		{"Fire extinguisher refill or service record", "Fire and building safety", false},
		{"Fire drill record — most recent", "Fire and building safety", false},
		{"Building stability / structural safety certificate", "Fire and building safety", false},
		{"Factory licence or registration", "Licences and registrations", false},
		{"Trade licence / business permit", "Licences and registrations", false},
		{"Pollution control consent to operate", "Licences and registrations", false},
		{"Provident fund (PF) challan — most recent month", "Wages and social security", true},
		{"ESI contribution challan — most recent month", "Wages and social security", true},
		{"Wage register / wage sheet — most recent month", "Wages and social security", true},
		{"Overtime register — most recent month", "Working hours", true},
		{"Overtime consent records", "Working hours", true},
		{"Attendance / time records — most recent month", "Working hours", true},
		{"Age proof file for young workers", "Child labour and young workers", true},
		{"Recruitment and age-verification procedure", "Child labour and young workers", false},
		{"Worker grievance register", "Management systems", false},
		{"Health and safety committee minutes", "Management systems", false},
		{"First aid / medical facility records", "Health and safety", true},
		{"Personal protective equipment issue record", "Health and safety", false},
		{"Potable water test report", "Health and safety", false},
	}
	out := make([]Document, 0, len(rows))
	for _, r := range rows {
		out = append(out, Document{
			Label:     r.label,
			Category:  r.category,
			Sensitive: r.sensitive,
		})
	}
	return out
}
