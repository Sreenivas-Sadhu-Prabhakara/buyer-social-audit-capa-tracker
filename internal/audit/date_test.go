package audit

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseDateRejectsImpossibleDays(t *testing.T) {
	for _, bad := range []string{"2026-02-30", "2027-02-29", "2026-13-01", "15/12/2026", "2026-12"} {
		if _, err := ParseDate(bad); err == nil {
			t.Errorf("%q was accepted as a date", bad)
		}
	}
	if d, err := ParseDate("2028-02-29"); err != nil || d.String() != "2028-02-29" {
		t.Errorf("a leap day should parse: %v %v", d, err)
	}
	// An empty string is "no date recorded", which is a real answer from a
	// form and not an error — the vault depends on it.
	if d, err := ParseDate("   "); err != nil || !d.Zero() {
		t.Errorf("an empty date should parse to the zero date: %v %v", d, err)
	}
}

func TestZeroDateRoundTripsAsAnEmptyString(t *testing.T) {
	raw, err := json.Marshal(struct {
		D Date `json:"d"`
	}{})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"d":""}` {
		t.Errorf("zero date marshalled as %s, want an empty string a date input will accept", raw)
	}
	var back struct {
		D Date `json:"d"`
	}
	if err := json.Unmarshal([]byte(`{"d":""}`), &back); err != nil || !back.D.Zero() {
		t.Errorf("round trip: %v %v", back.D, err)
	}
	// The object form an older data file may hold still loads.
	if err := json.Unmarshal([]byte(`{"d":{"year":2026,"month":12,"day":15}}`), &back); err != nil || back.D.String() != "2026-12-15" {
		t.Errorf("object form: %v %v", back.D, err)
	}
}

func TestDaysBetweenCrossesFebruaryExactly(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"2026-12-15", "2026-12-15", 0},
		{"2026-12-15", "2026-12-16", 1},
		{"2026-12-16", "2026-12-15", -1},
		{"2028-02-28", "2028-03-01", 2}, // leap year
		{"2027-02-28", "2027-03-01", 1},
		{"2026-09-30", "2026-12-15", 76},
	}
	for _, c := range cases {
		if got := DaysBetween(MustParseDate(c.a), MustParseDate(c.b)); got != c.want {
			t.Errorf("DaysBetween(%s, %s) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
	if got := DaysBetween(Date{}, MustParseDate("2026-12-15")); got != 0 {
		t.Errorf("a zero date gives %d, want 0", got)
	}
}

func TestAddMonthsClampsInsteadOfOverflowing(t *testing.T) {
	cases := []struct {
		from   string
		months int
		want   string
	}{
		{"2026-01-31", 1, "2026-02-28"},
		{"2028-01-31", 1, "2028-02-29"},
		{"2026-01-31", 12, "2027-01-31"},
		{"2026-03-31", -1, "2026-02-28"},
		{"2026-12-31", 1, "2027-01-31"},
		{"2026-01-15", -13, "2024-12-15"},
	}
	for _, c := range cases {
		if got := AddMonths(MustParseDate(c.from), c.months).String(); got != c.want {
			t.Errorf("AddMonths(%s, %d) = %s, want %s", c.from, c.months, got, c.want)
		}
	}
}

// A certificate is covered through the whole of its last day, so a twelve-month
// validity from 1 January runs to 31 December, not to 1 January.
func TestExpiryFrom(t *testing.T) {
	cases := []struct {
		issued string
		months int
		want   string
	}{
		{"2026-01-01", 12, "2026-12-31"},
		{"2026-06-15", 6, "2026-12-14"},
		{"2026-01-31", 1, "2026-02-28"}, // clamped; taking a day off would short the holder
		{"2028-01-31", 1, "2028-02-29"},
		{"2026-03-01", 36, "2029-02-28"},
	}
	for _, c := range cases {
		if got := ExpiryFrom(MustParseDate(c.issued), c.months).String(); got != c.want {
			t.Errorf("ExpiryFrom(%s, %d) = %s, want %s", c.issued, c.months, got, c.want)
		}
	}
	if !ExpiryFrom(Date{}, 12).Zero() {
		t.Error("no issue date gives no expiry")
	}
	if !ExpiryFrom(MustParseDate("2026-01-01"), 0).Zero() {
		t.Error("no validity period gives no expiry — and that is the 'no expiry set' state, not 'valid'")
	}
}

func TestTodayUsesTheLocalDay(t *testing.T) {
	now := time.Now()
	today := Today()
	if today.Year != now.Year() || today.Month != now.Month() || today.Day != now.Day() {
		t.Errorf("Today() = %s, want this machine's own day %s", today, now.Format(ISO))
	}
}
