// Package holidays computes Canadian, United States, and Filipino public
// holidays for any year.
//
// The design is hybrid:
//
//  1. Rule-based computation (rules.go, rules_*.go) derives every holiday
//     whose date follows a fixed rule — fixed dates, "nth weekday of month",
//     "last weekday of month", and movable feasts computed from Easter
//     (Good Friday, Maundy Thursday). These work for ANY year with no data.
//
//  2. Declared holidays that cannot be computed from rules (e.g.
//     proclamation-based special non-working days, lunar-calendar events)
//     live in data/<country>.json, compiled into the binary via go:embed. No
//     database is required: the data is small, read-only, and versioned with
//     the code.
//
// Canadian holidays carry province/territory scope (per the maintained
// holiday list): pass a region such as "ON" or "ontario" to restrict results
// to that region. US holidays are federal-only; Philippine holidays are
// nationwide.
//
// All dates are calendar dates (time is ignored); values are constructed in
// UTC to keep comparisons exact.
package holidays

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

//go:embed data/*.json
var dataFS embed.FS

// Country codes returned by NormalizeCountry and used in Holiday.Country.
const (
	CountryCanada = "CA"
	CountryUS     = "US"
	CountryPH     = "PH"
)

// Type classifies a holiday.
type Type string

const (
	// TypeRegular is a public/general holiday.
	TypeRegular Type = "regular"
	// TypeSpecial is a special (non-working) day.
	TypeSpecial Type = "special"
)

// Holiday is a single observance.
type Holiday struct {
	Country    string    `json:"country"`
	Name       string    `json:"name"`
	Aliases    []string  `json:"aliases,omitempty"` // alternate names (e.g. pre-regional-rename)
	Date       time.Time `json:"date"`              // calendar date of the holiday itself
	Observance time.Time `json:"observance"`        // day actually taken off (weekend shift applied)
	Type       Type      `json:"type"`
	Scope      string    `json:"scope"`  // human-readable applicability: "Nationwide", "ON", "Nationwide except QC", ...
	Source     string    `json:"source"` // "rule" or "data"
}

// declaredJSON is the schema of data/<country>.json.
type declaredJSON struct {
	Country  string `json:"country"`
	Holidays []struct {
		Name string `json:"name"`
		Date string `json:"date"` // YYYY-MM-DD
		Type string `json:"type"` // "regular" or "special"; defaults to regular
	} `json:"holidays"`
}

// NormalizeCountry maps common spellings to a country code.
func NormalizeCountry(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "ca", "canada":
		return CountryCanada, nil
	case "us", "usa", "u.s.", "united states", "united states of america":
		return CountryUS, nil
	case "ph", "philippines", "filipinas":
		return CountryPH, nil
	default:
		return "", fmt.Errorf("holidays: unknown country %q (want CA, US, or PH)", s)
	}
}

// Canadian province/territory codes used in Scope and region queries.
// NU (Nunavut) and YT (Yukon) follow common informal usage; note that some
// source lists write Yukon as "YK" — NormalizeRegion accepts both.
var caRegions = []string{"AB", "BC", "MB", "NB", "NL", "NS", "NT", "NU", "ON", "PE", "QC", "SK", "YT"}

var caRegionAliases = map[string]string{
	"alberta": "AB", "ab": "AB",
	"bc": "BC", "british columbia": "BC",
	"manitoba": "MB", "mb": "MB",
	"new brunswick": "NB", "nb": "NB",
	"newfoundland": "NL", "newfoundland and labrador": "NL", "nfld": "NL", "nl": "NL",
	"nova scotia": "NS", "ns": "NS",
	"northwest territories": "NT", "nt": "NT",
	"nunavut": "NU", "nu": "NU",
	"ontario": "ON", "on": "ON",
	"prince edward island": "PE", "pei": "PE", "pe": "PE",
	"quebec": "QC", "qc": "QC",
	"saskatchewan": "SK", "sk": "SK",
	"yukon": "YT", "yt": "YT", "yk": "YT",
}

// NormalizeRegion maps a province/territory spelling or postal code to its
// two-letter code (e.g. "ontario", "ON", "yk" -> "ON"/"YT"). Only Canada has
// regions; for other countries it always returns "".
func NormalizeRegion(country, s string) (string, error) {
	code, err := NormalizeCountry(country)
	if err != nil {
		return "", err
	}
	if code != CountryCanada {
		return "", nil // US federal-only and PH nationwide have no regions
	}
	key := strings.ToLower(strings.TrimSpace(s))
	if key == "" {
		return "", nil
	}
	if r, ok := caRegionAliases[key]; ok {
		return r, nil
	}
	return "", fmt.Errorf("holidays: unknown Canadian region %q (want one of %s)", s, strings.Join(caRegions, ", "))
}

// Regions lists the province/territory codes a country supports.
func Regions(country string) []string {
	code, err := NormalizeCountry(country)
	if err != nil || code != CountryCanada {
		return nil
	}
	out := make([]string, len(caRegions))
	copy(out, caRegions)
	return out
}

// YearHolidays returns every holiday for the given country and year —
// rule-computed plus declared from embedded data — sorted by date, then name.
// An optional region (Canadian province/territory, e.g. "ON" or "ontario")
// restricts results to holidays observed there; without it, all holidays are
// returned regardless of region.
func YearHolidays(country string, year int, region ...string) ([]Holiday, error) {
	code, reg, err := resolveRegion(country, region)
	if err != nil {
		return nil, err
	}
	out := computedHolidays(code, reg, year)

	var dj declaredJSON
	path := "data/" + strings.ToLower(code) + ".json"
	raw, err := dataFS.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(raw, &dj); err != nil {
			return nil, fmt.Errorf("holidays: parsing %s: %w", path, err)
		}
		for _, h := range dj.Holidays {
			d, err := time.Parse("2006-01-02", h.Date)
			if err != nil || d.Year() != year {
				continue
			}
			typ := TypeRegular
			if strings.EqualFold(h.Type, string(TypeSpecial)) {
				typ = TypeSpecial
			}
			out = append(out, Holiday{
				Country:    code,
				Name:       h.Name,
				Date:       d,
				Observance: observanceFor(code, typ, d),
				Type:       typ,
				Scope:      "Nationwide",
				Source:     "data",
			})
		}
	}

	// dedupe (same name and date) and sort deterministically
	seen := make(map[string]bool)
	uniq := out[:0]
	for _, h := range out {
		key := h.Name + "|" + h.Date.Format("2006-01-02")
		if seen[key] {
			continue
		}
		seen[key] = true
		uniq = append(uniq, h)
	}
	sort.Slice(uniq, func(i, j int) bool {
		if !uniq[i].Date.Equal(uniq[j].Date) {
			return uniq[i].Date.Before(uniq[j].Date)
		}
		return uniq[i].Name < uniq[j].Name
	})
	return uniq, nil
}

// HolidayOn returns the holiday observed on t (checking observance dates
// first, then calendar dates). Regular holidays take precedence over
// special ones on the same day. An optional region restricts to holidays
// observed there; an unknown region yields no match.
func HolidayOn(country string, t time.Time, region ...string) (Holiday, bool) {
	code, reg, err := resolveRegion(country, region)
	if err != nil {
		return Holiday{}, false
	}
	// Include the following year so weekend-shifted observances that cross
	// a year boundary are found (e.g. Jan 1, 2022 was a Saturday, observed
	// Fri Dec 31, 2021).
	hs, err := YearHolidays(code, t.Year(), regionOpt(reg)...)
	if err != nil {
		return Holiday{}, false
	}
	next, err := YearHolidays(code, t.Year()+1, regionOpt(reg)...)
	if err == nil {
		hs = append(hs, next...)
	}
	day := dateOnly(t)
	var best Holiday
	found := false
	for _, h := range hs {
		match := dateOnly(h.Observance).Equal(day) || dateOnly(h.Date).Equal(day)
		if !match {
			continue
		}
		if !found || (best.Type == TypeSpecial && h.Type == TypeRegular) {
			best = h
			found = true
		}
	}
	return best, found
}

// IsHoliday reports whether t is a holiday (or observance) in the country.
// An optional region restricts to holidays observed there.
func IsHoliday(country string, t time.Time, region ...string) bool {
	_, ok := HolidayOn(country, t, region...)
	return ok
}

// NextHoliday returns the next holiday in the country on or after `from`
// (searching this year and, if needed, the following one). An optional
// region restricts to holidays observed there.
func NextHoliday(country string, from time.Time, region ...string) (Holiday, error) {
	code, reg, err := resolveRegion(country, region)
	if err != nil {
		return Holiday{}, err
	}
	day := dateOnly(from)
	for _, y := range []int{from.Year(), from.Year() + 1} {
		hs, err := YearHolidays(code, y, regionOpt(reg)...)
		if err != nil {
			return Holiday{}, err
		}
		for _, h := range hs {
			if !dateOnly(h.Observance).Before(day) {
				return h, nil
			}
		}
	}
	return Holiday{}, fmt.Errorf("holidays: no %s holiday found on or after %s", code, from.Format("2006-01-02"))
}

// HolidayByName finds the next holiday whose name contains query
// (case-insensitive), e.g. HolidayByName("US", "thanksgiving", now).
// An optional region restricts to holidays observed there.
func HolidayByName(country, query string, from time.Time, region ...string) (Holiday, error) {
	code, reg, err := resolveRegion(country, region)
	if err != nil {
		return Holiday{}, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	day := dateOnly(from)
	for _, y := range []int{from.Year(), from.Year() + 1} {
		hs, err := YearHolidays(code, y, regionOpt(reg)...)
		if err != nil {
			return Holiday{}, err
		}
		for _, h := range hs {
			if holidayMatchesName(h, q) && !dateOnly(h.Observance).Before(day) {
				return h, nil
			}
		}
	}
	return Holiday{}, fmt.Errorf("holidays: no %s holiday matching %q on or after %s", code, query, from.Format("2006-01-02"))
}

// holidayMatchesName reports whether a holiday matches a case-insensitive
// substring query, checking its name and aliases.
func holidayMatchesName(h Holiday, q string) bool {
	if strings.Contains(strings.ToLower(h.Name), q) {
		return true
	}
	for _, a := range h.Aliases {
		if strings.Contains(strings.ToLower(a), q) {
			return true
		}
	}
	return false
}

// DaysUntil returns the number of calendar days from a to b (negative if b
// is before a). Time-of-day is ignored.
func DaysUntil(a, b time.Time) int {
	return int(dateOnly(b).Sub(dateOnly(a)).Hours() / 24)
}

// WeekdayName returns the full English name of t's weekday, e.g. "Wednesday".
var weekDayNames = [7]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}

func WeekdayName(t time.Time) string {
	return weekDayNames[t.Weekday()]
}

// resolveRegion normalizes a country and an optional region argument.
func resolveRegion(country string, region []string) (string, string, error) {
	code, err := NormalizeCountry(country)
	if err != nil {
		return "", "", err
	}
	reg := ""
	if len(region) > 0 && strings.TrimSpace(region[0]) != "" {
		reg, err = NormalizeRegion(code, region[0])
		if err != nil {
			return "", "", err
		}
	}
	return code, reg, nil
}

// regionOpt converts a resolved region code back to an optional argument.
func regionOpt(reg string) []string {
	if reg == "" {
		return nil
	}
	return []string{reg}
}

// dateOnly truncates t to midnight UTC for exact calendar-date comparison.
func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// observanceFor applies the country's weekend-shift convention:
//
//	US: Saturday holidays are observed the Friday before, Sunday ones the
//	    Monday after (US federal rule).
//	CA: Sunday holidays are observed the Monday after. Boxing Day falling on
//	    a weekend is observed the following Monday.
//	PH: no shift — holidays keep their calendar date.
func observanceFor(country string, typ Type, d time.Time) time.Time {
	if typ == TypeSpecial {
		return d // special days are never shifted
	}
	switch country {
	case CountryUS:
		switch d.Weekday() {
		case time.Saturday:
			return d.AddDate(0, 0, -1)
		case time.Sunday:
			return d.AddDate(0, 0, 1)
		}
	case CountryCanada:
		if d.Weekday() == time.Sunday {
			return d.AddDate(0, 0, 1)
		}
	}
	return d
}
