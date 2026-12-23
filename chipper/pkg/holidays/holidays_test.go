package holidays

import (
	"strings"
	"testing"
	"time"
)

func d(y int, m time.Month, day int) time.Time {
	return time.Date(y, m, day, 0, 0, 0, 0, time.UTC)
}

func TestEasterAndGoodFriday(t *testing.T) {
	// Known Easter Sunday dates (Gregorian computus must match exactly).
	cases := []struct {
		year              int
		easter, goodFridy string
	}{
		{2024, "2024-03-31", "2024-03-29"},
		{2025, "2025-04-20", "2025-04-18"},
		{2026, "2026-04-05", "2026-04-03"},
		{2027, "2027-03-28", "2027-03-26"},
	}
	for _, c := range cases {
		if got := easter(c.year).Format("2006-01-02"); got != c.easter {
			t.Errorf("easter(%d) = %s, want %s", c.year, got, c.easter)
		}
		gf := easter(c.year).AddDate(0, 0, -2).Format("2006-01-02")
		if gf != c.goodFridy {
			t.Errorf("good friday(%d) = %s, want %s", c.year, gf, c.goodFridy)
		}
	}
}

func TestNthAndLastWeekday(t *testing.T) {
	// 4th Thursday of November 2026 = Nov 26
	if got := nthWeekday(2026, time.November, time.Thursday, 4).Format("2006-01-02"); got != "2026-11-26" {
		t.Errorf("nthWeekday thanksgiving 2026 = %s", got)
	}
	// last Monday of August 2026 = Aug 31
	if got := lastWeekday(2026, time.August, time.Monday).Format("2006-01-02"); got != "2026-08-31" {
		t.Errorf("lastWeekday heroes day 2026 = %s", got)
	}
	// 1st Monday of September 2026 = Sep 7 (Labour/Labor Day)
	if got := nthWeekday(2026, time.September, time.Monday, 1).Format("2006-01-02"); got != "2026-09-07" {
		t.Errorf("nthWeekday labor day 2026 = %s", got)
	}
}

func TestUSHolidays2026(t *testing.T) {
	hs, err := YearHolidays("usa", 2026)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Holiday{}
	for _, h := range hs {
		byName[h.Name] = h
	}
	want := map[string]string{
		"New Year's Day":   "2026-01-01",
		"Memorial Day":     "2026-05-25",
		"Independence Day": "2026-07-04",
		"Labor Day":        "2026-09-07",
		"Thanksgiving Day": "2026-11-26",
		"Christmas Day":    "2026-12-25",
	}
	for name, date := range want {
		h, ok := byName[name]
		if !ok {
			t.Errorf("missing holiday %q", name)
			continue
		}
		if got := h.Date.Format("2006-01-02"); got != date {
			t.Errorf("%s 2026 = %s, want %s", name, got, date)
		}
	}
	if len(hs) != 11 {
		t.Errorf("expected 11 US federal holidays in 2026, got %d", len(hs))
	}
}

func TestUSWeekendObservance(t *testing.T) {
	// July 4, 2026 is a Saturday -> observed Friday July 3.
	h, ok := HolidayOn("US", d(2026, time.July, 3))
	if !ok || h.Name != "Independence Day" {
		t.Errorf("July 3 2026 should be Independence Day observance, got %+v (ok=%v)", h, ok)
	}
	// July 4, 2027 is a Sunday -> observed Monday July 5.
	h, ok = HolidayOn("US", d(2027, time.July, 5))
	if !ok || h.Name != "Independence Day" {
		t.Errorf("July 5 2027 should be Independence Day observance, got %+v (ok=%v)", h, ok)
	}
	// Christmas 2027 is a Saturday -> observed Friday Dec 24.
	h, ok = HolidayOn("US", d(2027, time.December, 24))
	if !ok || h.Name != "Christmas Day" {
		t.Errorf("Dec 24 2027 should be Christmas observance, got %+v (ok=%v)", h, ok)
	}
	// Cross-year observance: Jan 1, 2022 was a Saturday, so the New Year's
	// Day observance fell on Friday Dec 31, 2021.
	h, ok = HolidayOn("US", d(2021, time.December, 31))
	if !ok || h.Name != "New Year's Day" {
		t.Errorf("Dec 31 2021 should be New Year's Day observance, got %+v (ok=%v)", h, ok)
	}
}

func TestCanadaHolidays2026(t *testing.T) {
	hs, err := YearHolidays("canada", 2026)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Holiday{}
	for _, h := range hs {
		byName[h.Name] = h
	}
	want := map[string]string{
		"Good Friday":     "2026-04-03",
		"Victoria Day":    "2026-05-18",
		"Canada Day":      "2026-07-01",
		"Thanksgiving":    "2026-10-12",
		"Remembrance Day": "2026-11-11",
		"Christmas Day":   "2026-12-25",
		"Boxing Day":      "2026-12-26",
	}
	for name, date := range want {
		h, ok := byName[name]
		if !ok {
			t.Errorf("missing holiday %q", name)
			continue
		}
		if got := h.Date.Format("2006-01-02"); got != date {
			t.Errorf("%s 2026 = %s, want %s", name, got, date)
		}
	}
}

func TestCanadaBoxingDayWeekendShift(t *testing.T) {
	// Dec 26, 2026 is a Saturday -> Boxing Day observed Monday Dec 28.
	h, ok := HolidayOn("CA", d(2026, time.December, 28))
	if !ok || h.Name != "Boxing Day" {
		t.Errorf("Dec 28 2026 should be Boxing Day observance, got %+v (ok=%v)", h, ok)
	}
}

func TestPhilippinesHolidays2026(t *testing.T) {
	hs, err := YearHolidays("philippines", 2026)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Holiday{}
	for _, h := range hs {
		byName[h.Name] = h
	}
	want := map[string]string{
		"Maundy Thursday":                     "2026-04-02",
		"Good Friday":                         "2026-04-03",
		"Day of Valor":                        "2026-04-09",
		"Labor Day":                           "2026-05-01",
		"Araw ng Kalayaan (Independence Day)": "2026-06-12",
		"National Heroes Day":                 "2026-08-31",
		"Bonifacio Day":                       "2026-11-30",
		"Rizal Day":                           "2026-12-30",
		"Christmas Day":                       "2026-12-25",
	}
	for name, date := range want {
		h, ok := byName[name]
		if !ok {
			t.Errorf("missing holiday %q", name)
			continue
		}
		if got := h.Date.Format("2006-01-02"); got != date {
			t.Errorf("%s 2026 = %s, want %s", name, got, date)
		}
	}
}

func TestNextHoliday(t *testing.T) {
	// From Wed Dec 23, 2026 the next US holiday is Christmas Day.
	h, err := NextHoliday("US", d(2026, time.December, 23))
	if err != nil {
		t.Fatal(err)
	}
	if h.Name != "Christmas Day" || h.Date.Format("2006-01-02") != "2026-12-25" {
		t.Errorf("next US holiday from 2026-12-23 = %+v", h)
	}
	// From Dec 26, 2026 it rolls into next year: New Year's Day 2027.
	h, err = NextHoliday("US", d(2026, time.December, 26))
	if err != nil {
		t.Fatal(err)
	}
	if h.Name != "New Year's Day" || h.Date.Format("2006-01-02") != "2027-01-01" {
		t.Errorf("next US holiday from 2026-12-26 = %+v", h)
	}
}

func TestHolidayByName(t *testing.T) {
	h, err := HolidayByName("CA", "thanksgiving", d(2026, time.December, 23))
	if err != nil {
		t.Fatal(err)
	}
	if h.Date.Format("2006-01-02") != "2027-10-11" { // 2nd Monday of Oct 2027
		t.Errorf("next Canadian Thanksgiving = %s, want 2027-10-11", h.Date.Format("2006-01-02"))
	}
	if _, err := HolidayByName("US", "krampus", d(2026, time.January, 1)); err == nil {
		t.Error("expected error for nonexistent holiday")
	}
}

func TestDaysUntil(t *testing.T) {
	if got := DaysUntil(d(2026, time.December, 23), d(2026, time.December, 25)); got != 2 {
		t.Errorf("DaysUntil = %d, want 2", got)
	}
	if got := DaysUntil(d(2026, time.December, 25), d(2026, time.December, 23)); got != -2 {
		t.Errorf("DaysUntil negative = %d, want -2", got)
	}
	// time-of-day must not affect the result
	a := time.Date(2026, time.December, 23, 23, 59, 0, 0, time.UTC)
	b := time.Date(2026, time.December, 24, 0, 1, 0, 0, time.UTC)
	if got := DaysUntil(a, b); got != 1 {
		t.Errorf("DaysUntil across midnight = %d, want 1", got)
	}
}

func TestWeekdayName(t *testing.T) {
	if got := WeekdayName(d(2026, time.December, 23)); got != "Wednesday" {
		t.Errorf("WeekdayName = %q, want Wednesday", got)
	}
}

func TestNormalizeCountry(t *testing.T) {
	cases := map[string]string{
		"canada": CountryCanada, "CA": CountryCanada,
		"usa": CountryUS, "United States": CountryUS, "us": CountryUS,
		"philippines": CountryPH, "PH": CountryPH,
	}
	for in, want := range cases {
		got, err := NormalizeCountry(in)
		if err != nil || got != want {
			t.Errorf("NormalizeCountry(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := NormalizeCountry("mars"); err == nil {
		t.Error("expected error for unknown country")
	}
}

func TestYearHolidaysSorted(t *testing.T) {
	hs, err := YearHolidays("PH", 2026)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(hs); i++ {
		if hs[i].Date.Before(hs[i-1].Date) {
			t.Fatalf("holidays not sorted at index %d: %s after %s", i, hs[i].Name, hs[i-1].Name)
		}
	}
}

// TestEasterBounds1900to2100 property-checks the computus across two full
// centuries: Easter Sunday must always fall between March 22 and April 25,
// and Good Friday exactly two days earlier. Catches arithmetic overflow or
// off-by-one regressions in years not covered by fixed golden values.
func TestEasterBounds1900to2100(t *testing.T) {
	for y := 1900; y <= 2100; y++ {
		e := easter(y)
		valid := (e.Month() == time.March && e.Day() >= 22) ||
			(e.Month() == time.April && e.Day() <= 25)
		if !valid {
			t.Fatalf("easter(%d) = %s outside March 22 - April 25", y, e.Format("2006-01-02"))
		}
		gf := e.AddDate(0, 0, -2)
		if gf.Sub(e) != -48*time.Hour {
			t.Fatalf("good friday(%d) is not exactly 2 days before easter", y)
		}
	}
}

// TestUSHolidayCountByEra verifies the Juneteenth gate: 10 federal
// holidays before 2021, 11 from 2021 onward, across several decades.
func TestUSHolidayCountByEra(t *testing.T) {
	for _, y := range []int{1990, 2000, 2019, 2020} {
		hs, err := YearHolidays("US", y)
		if err != nil {
			t.Fatal(err)
		}
		if len(hs) != 10 {
			t.Errorf("US %d: expected 10 holidays (pre-Juneteenth), got %d", y, len(hs))
		}
		for _, h := range hs {
			if h.Date.Year() != y {
				t.Errorf("US %d: holiday %s escaped its year (%s)", y, h.Name, h.Date.Format("2006-01-02"))
			}
		}
	}
	for _, y := range []int{2021, 2030, 2050, 2099} {
		hs, err := YearHolidays("US", y)
		if err != nil {
			t.Fatal(err)
		}
		if len(hs) != 11 {
			t.Errorf("US %d: expected 11 holidays (with Juneteenth), got %d", y, len(hs))
		}
	}
}

// TestAllCountriesAllDatesInYear checks every country/year combination the
// library supports keeps each holiday inside its requested year (catches
// AddDate wrap-around bugs at month/year boundaries).
func TestAllCountriesAllDatesInYear(t *testing.T) {
	for _, country := range []string{"CA", "US", "PH"} {
		for y := 1995; y <= 2035; y++ {
			hs, err := YearHolidays(country, y)
			if err != nil {
				t.Fatal(err)
			}
			if len(hs) == 0 {
				t.Errorf("%s %d: no holidays", country, y)
			}
			for _, h := range hs {
				if h.Date.Year() != y || h.Observance.Year() < y-1 || h.Observance.Year() > y+1 {
					t.Errorf("%s %d: %s date/observance out of range (%s / %s)",
						country, y, h.Name, h.Date.Format("2006-01-02"), h.Observance.Format("2006-01-02"))
				}
			}
		}
	}
}

// ---- province/territory region tests (Canadian holiday list) ----

func findHoliday(t *testing.T, hs []Holiday, name string) (Holiday, bool) {
	t.Helper()
	for _, h := range hs {
		if h.Name == name {
			return h, true
		}
	}
	return Holiday{}, false
}

func TestCanadaRegionFebruaryMonday(t *testing.T) {
	// Third Monday in February 2026 = Feb 16 (Feb 1 is a Sunday).
	cases := []struct{ region, name string }{
		{"ON", "Family Day"}, {"BC", "Family Day"}, {"AB", "Family Day"},
		{"SK", "Family Day"}, {"NB", "Family Day"},
		{"PE", "Islander Day"},
		{"NS", "Heritage Day"},
		{"MB", "Louis Riel Day"},
	}
	for _, c := range cases {
		hs, err := YearHolidays("CA", 2026, c.region)
		if err != nil {
			t.Fatal(err)
		}
		h, ok := findHoliday(t, hs, c.name)
		if !ok {
			t.Errorf("%s 2026: missing %s", c.region, c.name)
			continue
		}
		if got := h.Date.Format("2006-01-02"); got != "2026-02-16" {
			t.Errorf("%s %s = %s, want 2026-02-16", c.region, c.name, got)
		}
	}
	// Cross-exclusions: Family Day is not in QC/MB/NL/NS/NT; Louis Riel Day
	// is only in MB.
	hs, _ := YearHolidays("CA", 2026, "QC")
	if _, ok := findHoliday(t, hs, "Family Day"); ok {
		t.Error("QC should not have Family Day")
	}
	hs, _ = YearHolidays("CA", 2026, "MB")
	if _, ok := findHoliday(t, hs, "Family Day"); ok {
		t.Error("MB should not have Family Day")
	}
	hs, _ = YearHolidays("CA", 2026, "ON")
	if _, ok := findHoliday(t, hs, "Louis Riel Day"); ok {
		t.Error("ON should not have Louis Riel Day")
	}
}

func TestCanadaHolyWeekRegions(t *testing.T) {
	// Easter 2026: Sunday Apr 5 -> Good Friday Apr 3, Easter Monday Apr 6.
	hs, _ := YearHolidays("CA", 2026, "ON")
	h, ok := findHoliday(t, hs, "Good Friday")
	if !ok || h.Date.Format("2006-01-02") != "2026-04-03" {
		t.Errorf("ON Good Friday 2026 = %+v", h)
	}
	hs, _ = YearHolidays("CA", 2026, "QC")
	if _, ok := findHoliday(t, hs, "Good Friday"); ok {
		t.Error("QC should not have Good Friday")
	}
	h, ok = findHoliday(t, hs, "Easter Monday")
	if !ok || h.Date.Format("2006-01-02") != "2026-04-06" {
		t.Errorf("QC Easter Monday 2026 = %+v", h)
	}
	hs, _ = YearHolidays("CA", 2026, "ON")
	if _, ok := findHoliday(t, hs, "Easter Monday"); ok {
		t.Error("ON should not have Easter Monday")
	}
}

func TestCanadaVictoriaDayPatriotes(t *testing.T) {
	// Monday preceding May 25, 2026 = May 18 (May 24 is a Sunday).
	hs, _ := YearHolidays("CA", 2026, "ON")
	h, ok := findHoliday(t, hs, "Victoria Day")
	if !ok || h.Date.Format("2006-01-02") != "2026-05-18" {
		t.Errorf("ON Victoria Day 2026 = %+v", h)
	}
	// Renamed in Quebec.
	hs, _ = YearHolidays("CA", 2026, "QC")
	h, ok = findHoliday(t, hs, "National Patriotes Day")
	if !ok || h.Date.Format("2006-01-02") != "2026-05-18" {
		t.Errorf("QC National Patriotes Day 2026 = %+v", h)
	}
	if _, ok := findHoliday(t, hs, "Victoria Day"); ok {
		t.Error("QC should show Patriotes name, not Victoria Day")
	}
	// Not observed in NB, NS, PE, NL.
	for _, r := range []string{"NB", "NS", "PE", "NL"} {
		hs, _ := YearHolidays("CA", 2026, r)
		if _, ok := findHoliday(t, hs, "Victoria Day"); ok {
			t.Errorf("%s should not have Victoria Day", r)
		}
		if _, ok := findHoliday(t, hs, "National Patriotes Day"); ok {
			t.Errorf("%s should not have National Patriotes Day", r)
		}
	}
}

func TestCanadaJuneHolidays(t *testing.T) {
	// Indigenous Peoples Day: NT and YT only.
	for _, r := range []string{"NT", "YT", "yk"} {
		hs, err := YearHolidays("CA", 2026, r)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := findHoliday(t, hs, "National Indigenous Peoples Day"); !ok {
			t.Errorf("%s should have National Indigenous Peoples Day", r)
		}
	}
	hs, _ := YearHolidays("CA", 2026, "ON")
	if _, ok := findHoliday(t, hs, "National Indigenous Peoples Day"); ok {
		t.Error("ON should not have National Indigenous Peoples Day")
	}
	// June 24: St. Jean Baptiste Day in QC, Discovery Day in NL.
	hs, _ = YearHolidays("CA", 2026, "QC")
	h, ok := findHoliday(t, hs, "St. Jean Baptiste Day")
	if !ok || h.Date.Format("2006-01-02") != "2026-06-24" {
		t.Errorf("QC St. Jean Baptiste Day 2026 = %+v", h)
	}
	hs, _ = YearHolidays("CA", 2026, "NL")
	h, ok = findHoliday(t, hs, "Discovery Day")
	if !ok || h.Date.Format("2006-01-02") != "2026-06-24" {
		t.Errorf("NL Discovery Day 2026 = %+v", h)
	}
}

func TestCanadaJulyHolidays(t *testing.T) {
	// Canada Day July 1 everywhere; called Memorial Day (Canada Day) in NL.
	hs, _ := YearHolidays("CA", 2026, "NL")
	h, ok := findHoliday(t, hs, "Memorial Day (Canada Day)")
	if !ok || h.Date.Format("2006-01-02") != "2026-07-01" {
		t.Errorf("NL July 1 = %+v", h)
	}
	hs, _ = YearHolidays("CA", 2026, "ON")
	if _, ok := findHoliday(t, hs, "Canada Day"); !ok {
		t.Error("ON should have Canada Day")
	}
	// Nunavut Day July 9 in NU only.
	hs, _ = YearHolidays("CA", 2026, "NU")
	h, ok = findHoliday(t, hs, "Nunavut Day")
	if !ok || h.Date.Format("2006-01-02") != "2026-07-09" {
		t.Errorf("NU Nunavut Day 2026 = %+v", h)
	}
	hs, _ = YearHolidays("CA", 2026, "ON")
	if _, ok := findHoliday(t, hs, "Nunavut Day"); ok {
		t.Error("ON should not have Nunavut Day")
	}
}

func TestCanadaCivicHoliday(t *testing.T) {
	// First Monday in August 2026 = Aug 3 (Aug 1 is a Saturday).
	for _, r := range []string{"AB", "BC", "SK", "ON", "NB", "NU"} {
		hs, _ := YearHolidays("CA", 2026, r)
		h, ok := findHoliday(t, hs, "Civic Holiday")
		if !ok || h.Date.Format("2006-01-02") != "2026-08-03" {
			t.Errorf("%s Civic Holiday 2026 = %+v (ok=%v)", r, h, ok)
		}
	}
	for _, r := range []string{"QC", "MB", "NL", "NS", "PE", "NT", "YT"} {
		hs, _ := YearHolidays("CA", 2026, r)
		if _, ok := findHoliday(t, hs, "Civic Holiday"); ok {
			t.Errorf("%s should not have Civic Holiday", r)
		}
	}
}

func TestCanadaFallWinterRegions(t *testing.T) {
	// Truth and Reconciliation Day Sep 30 nationwide, from 2021 only.
	hs, _ := YearHolidays("CA", 2026, "ON")
	h, ok := findHoliday(t, hs, "National Day for Truth and Reconciliation")
	if !ok || h.Date.Format("2006-01-02") != "2026-09-30" {
		t.Errorf("ON Truth and Reconciliation 2026 = %+v", h)
	}
	hs, _ = YearHolidays("CA", 2020, "ON")
	if _, ok := findHoliday(t, hs, "National Day for Truth and Reconciliation"); ok {
		t.Error("2020 predates the holiday (created 2021)")
	}
	// Thanksgiving Oct 12 in ON; absent in Atlantic provinces.
	hs, _ = YearHolidays("CA", 2026, "ON")
	h, ok = findHoliday(t, hs, "Thanksgiving")
	if !ok || h.Date.Format("2006-01-02") != "2026-10-12" {
		t.Errorf("ON Thanksgiving 2026 = %+v", h)
	}
	for _, r := range []string{"NB", "NS", "PE", "NL"} {
		hs, _ := YearHolidays("CA", 2026, r)
		if _, ok := findHoliday(t, hs, "Thanksgiving"); ok {
			t.Errorf("%s should not have Thanksgiving", r)
		}
	}
	// Remembrance Day Nov 11: everywhere except ON, QC, NS, NL.
	for _, r := range []string{"BC", "AB", "MB", "SK", "NT", "NU", "YT"} {
		hs, _ := YearHolidays("CA", 2026, r)
		if _, ok := findHoliday(t, hs, "Remembrance Day"); !ok {
			t.Errorf("%s should have Remembrance Day", r)
		}
	}
	for _, r := range []string{"ON", "QC", "NS", "NL"} {
		hs, _ := YearHolidays("CA", 2026, r)
		if _, ok := findHoliday(t, hs, "Remembrance Day"); ok {
			t.Errorf("%s should not have Remembrance Day", r)
		}
	}
	// Boxing Day Dec 26 (observed Mon Dec 28, since Dec 26 2026 is Saturday)
	// in ON only.
	hs, _ = YearHolidays("CA", 2026, "ON")
	h, ok = findHoliday(t, hs, "Boxing Day")
	if !ok || h.Date.Format("2006-01-02") != "2026-12-26" || h.Observance.Format("2006-01-02") != "2026-12-28" {
		t.Errorf("ON Boxing Day 2026 = %+v", h)
	}
	hs, _ = YearHolidays("CA", 2026, "BC")
	if _, ok := findHoliday(t, hs, "Boxing Day"); ok {
		t.Error("per the maintained list, Boxing Day is ON-only")
	}
}

func TestCanadaNLExtraHolidays(t *testing.T) {
	// St. Patrick's Day Mar 17 and St. George's Day Apr 23 in NL only.
	hs, _ := YearHolidays("CA", 2026, "NL")
	if h, ok := findHoliday(t, hs, "St. Patrick's Day"); !ok || h.Date.Format("2006-01-02") != "2026-03-17" {
		t.Errorf("NL St. Patrick's Day = %+v", h)
	}
	if h, ok := findHoliday(t, hs, "St. George's Day"); !ok || h.Date.Format("2006-01-02") != "2026-04-23" {
		t.Errorf("NL St. George's Day = %+v", h)
	}
	hs, _ = YearHolidays("CA", 2026, "ON")
	if _, ok := findHoliday(t, hs, "St. Patrick's Day"); ok {
		t.Error("ON should not have St. Patrick's Day")
	}
}

func TestRegionNormalization(t *testing.T) {
	cases := []struct{ in, want string }{
		{"ontario", "ON"}, {"ON", "ON"}, {"quebec", "QC"}, {"qc", "QC"},
		{"newfoundland and labrador", "NL"}, {"nfld", "NL"},
		{"prince edward island", "PE"}, {"pei", "PE"},
		{"yukon", "YT"}, {"yk", "YT"}, {"yt", "YT"},
		{"nunavut", "NU"}, {"nu", "NU"},
		{"northwest territories", "NT"},
	}
	for _, c := range cases {
		got, err := NormalizeRegion("CA", c.in)
		if err != nil || got != c.want {
			t.Errorf("NormalizeRegion(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	if _, err := NormalizeRegion("CA", "atlantis"); err == nil {
		t.Error("expected error for unknown region")
	}
	// US/PH have no regions.
	got, err := NormalizeRegion("US", "anything")
	if err != nil || got != "" {
		t.Errorf("US region should be empty, got %q %v", got, err)
	}
	if len(Regions("CA")) != 13 {
		t.Errorf("expected 13 Canadian regions, got %d", len(Regions("CA")))
	}
	if Regions("US") != nil {
		t.Error("US should have no regions")
	}
}

func TestRegionFilteredQueries(t *testing.T) {
	// IsHoliday / HolidayOn / NextHoliday honor region.
	on := d(2026, time.December, 28) // Boxing Day observance
	if !IsHoliday("CA", on, "ON") {
		t.Error("Dec 28 2026 should be a holiday (Boxing Day observance) in ON")
	}
	if IsHoliday("CA", on, "BC") {
		t.Error("Dec 28 2026 should not be a holiday in BC")
	}
	// Unknown region yields no match rather than a panic.
	if IsHoliday("CA", on, "atlantis") {
		t.Error("unknown region should yield no match")
	}
	// NextHoliday with region: from Dec 23 2026 in BC, next is Christmas.
	h, err := NextHoliday("CA", d(2026, time.December, 23), "BC")
	if err != nil || h.Name != "Christmas Day" {
		t.Errorf("next CA holiday in BC from 2026-12-23 = %+v, %v", h, err)
	}
	// HolidayByName with region: Thanksgiving in ON.
	h, err = HolidayByName("CA", "thanksgiving", d(2026, time.December, 23), "ON")
	if err != nil || h.Date.Format("2006-01-02") != "2027-10-11" {
		t.Errorf("next ON Thanksgiving = %+v, %v", h, err)
	}
	// YearHolidays rejects unknown regions with an error.
	if _, err := YearHolidays("CA", 2026, "atlantis"); err == nil {
		t.Error("expected error for unknown region")
	}
}

func TestScopeField(t *testing.T) {
	hs, _ := YearHolidays("CA", 2026, "ON")
	h, ok := findHoliday(t, hs, "Family Day")
	if !ok {
		t.Fatal("missing Family Day")
	}
	if h.Scope != "BC, AB, SK, ON, NB" {
		t.Errorf("Family Day scope = %q", h.Scope)
	}
	hs, _ = YearHolidays("CA", 2026, "ON")
	h, _ = findHoliday(t, hs, "Christmas Day")
	if h.Scope != "Nationwide" {
		t.Errorf("Christmas scope = %q, want Nationwide", h.Scope)
	}
	hs, _ = YearHolidays("CA", 2026, "BC")
	h, _ = findHoliday(t, hs, "Remembrance Day")
	if h.Scope != "Nationwide except ON, QC, NS, NL" {
		t.Errorf("Remembrance Day scope = %q", h.Scope)
	}
}

// TestPHIndependenceDayHistory verifies the R.A. 4166 date change: July 4
// was observed 1947-1964; June 12 before and after.
func TestPHIndependenceDayHistory(t *testing.T) {
	findByName := func(year int, substr string) (string, bool) {
		hs, err := YearHolidays("PH", year)
		if err != nil {
			t.Fatal(err)
		}
		for _, h := range hs {
			if strings.Contains(h.Name, substr) {
				return h.Date.Format("2006-01-02"), true
			}
		}
		return "", false
	}
	cases := []struct {
		year int
		want string
	}{
		{1940, "06-12"}, // original date era
		{1950, "07-04"}, // July 4 era per the maintained list
		{1964, "07-04"}, // last year of July 4
		{1965, "06-12"}, // R.A. 4166 effective
		{2026, "06-12"},
	}
	for _, c := range cases {
		got, ok := findByName(c.year, "Independence Day")
		if !ok {
			t.Errorf("%d: no Independence Day found", c.year)
			continue
		}
		if !strings.HasSuffix(got, c.want) {
			t.Errorf("%d: Independence Day = %s, want suffix %s", c.year, got, c.want)
		}
	}
}

// TestPHRegularRuleCount pins the set of rule-computable REGULAR holidays to
// the maintained list (10).
func TestPHRegularRuleCount(t *testing.T) {
	hs, err := YearHolidays("PH", 2026)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, h := range hs {
		if h.Source == "rule" && h.Type == TypeRegular {
			n++
		}
	}
	if n != 10 {
		t.Errorf("expected 10 rule-computed regular PH holidays, got %d", n)
	}
	// Special/additional-special days must NOT be present (out of scope).
	for _, h := range hs {
		switch h.Name {
		case "Ninoy Aquino Day", "All Saints' Day", "Feast of the Immaculate Conception",
			"Christmas Eve", "Black Saturday", "Chinese New Year":
			t.Errorf("%q should be excluded (regular non-working only)", h.Name)
		}
	}
}

// TestHolidayByNameAlias verifies regional renames stay searchable under
// the base name (Victoria Day -> National Patriotes Day in Quebec).
func TestHolidayByNameAlias(t *testing.T) {
	from := d(2026, time.December, 23)
	h, err := HolidayByName("CA", "victoria day", from, "QC")
	if err != nil {
		t.Fatal(err)
	}
	if h.Name != "National Patriotes Day" {
		t.Errorf("alias lookup returned %q, want National Patriotes Day", h.Name)
	}
	if h.Date.Format("2006-01-02") != "2027-05-24" {
		t.Errorf("QC Patriotes Day = %s, want 2027-05-24", h.Date.Format("2006-01-02"))
	}
	// The regional name also matches directly.
	h, err = HolidayByName("CA", "patriotes", from, "QC")
	if err != nil || h.Name != "National Patriotes Day" {
		t.Errorf("patriotes lookup = %+v, %v", h, err)
	}
}
