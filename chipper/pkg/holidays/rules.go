package holidays

import (
	"strings"
	"time"
)

// nthWeekday returns the nth (1-based) given weekday of a month, e.g.
// nthWeekday(2026, time.November, time.Thursday, 4) is the 4th Thursday of
// November 2026. Returns the zero time if the month has no such weekday
// (only possible for n=5 on short months).
func nthWeekday(year int, m time.Month, wd time.Weekday, n int) time.Time {
	first := time.Date(year, m, 1, 0, 0, 0, 0, time.UTC)
	offset := (int(wd) - int(first.Weekday()) + 7) % 7
	day := 1 + offset + 7*(n-1)
	if time.Date(year, m, day, 0, 0, 0, 0, time.UTC).Month() != m {
		return time.Time{}
	}
	return time.Date(year, m, day, 0, 0, 0, 0, time.UTC)
}

// lastWeekday returns the last given weekday of a month, e.g. the last
// Monday of August.
func lastWeekday(year int, m time.Month, wd time.Weekday) time.Time {
	last := time.Date(year, m+1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1) // last day of m
	back := (int(last.Weekday()) - int(wd) + 7) % 7
	return last.AddDate(0, 0, -back)
}

// weekdayOnOrBefore returns the given weekday (0=Sunday..6=Saturday) on or
// before day `doy` of month m — used for Canada's Victoria Day (the Monday
// preceding May 25).
func weekdayOnOrBefore(year int, m time.Month, doy int, wd time.Weekday) time.Time {
	candidate := time.Date(year, m, doy, 0, 0, 0, 0, time.UTC)
	back := (int(candidate.Weekday()) - int(wd) + 7) % 7
	return candidate.AddDate(0, 0, -back)
}

// easter returns Easter Sunday for a Gregorian year using the anonymous
// Gregorian computus. It is exact for all years in the Gregorian calendar.
func easter(year int) time.Time {
	a := year % 19
	b := year / 100
	c := year % 100
	d := b / 4
	e := b % 4
	f := (b + 8) / 25
	g := (b - f + 1) / 3
	h := (19*a + b - d - g + 15) % 30
	i := c / 4
	k := c % 4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	month := time.Month((h + l - 7*m + 114) / 31) // 3=March, 4=April
	day := ((h + l - 7*m + 114) % 31) + 1
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// computedHoliday is one rule-derived observance.
type computedHoliday struct {
	name string
	typ  Type
	// shift optionally overrides the country default observance rule;
	// "boxing" implements the Canadian Boxing Day weekend convention.
	shift string
	// regions restricts the holiday to these province/territory codes
	// (empty = applicable everywhere). except excludes specific regions.
	regions []string
	except  []string
	// regionalNames renames the holiday per region, e.g. Victoria Day is
	// National Patriotes Day in Quebec.
	regionalNames map[string]string
	date          func(year int) time.Time
}

// scopeString renders a human-readable applicability line for Holiday.Scope.
func scopeString(regions, except []string) string {
	switch {
	case len(regions) > 0:
		return strings.Join(regions, ", ")
	case len(except) > 0:
		return "Nationwide except " + strings.Join(except, ", ")
	default:
		return "Nationwide"
	}
}

// appliesTo reports whether the holiday is observed in the given region.
// An empty region means "no regional filtering" (all holidays included).
func (r computedHoliday) appliesTo(region string) bool {
	if region == "" {
		return true
	}
	if len(r.regions) > 0 && !containsStr(r.regions, region) {
		return false
	}
	if containsStr(r.except, region) {
		return false
	}
	return true
}

func containsStr(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// computedHolidays returns all rule-derived holidays for a country/year,
// filtered to the given region ("" = no filtering).
func computedHolidays(country, region string, year int) []Holiday {
	var rules []computedHoliday
	switch country {
	case CountryUS:
		rules = usRules
	case CountryCanada:
		rules = caRules
	case CountryPH:
		rules = phRules
	}
	out := make([]Holiday, 0, len(rules))
	for _, r := range rules {
		if !r.appliesTo(region) {
			continue
		}
		d := r.date(year)
		if d.IsZero() {
			continue
		}
		typ := r.typ
		if typ == "" {
			typ = TypeRegular
		}
		name := r.name
		var aliases []string
		if alt, ok := r.regionalNames[region]; ok && alt != "" {
			name = alt
			aliases = []string{r.name} // keep the base name searchable
		}
		obs := observanceFor(country, typ, d)
		if r.shift == "boxing" && (d.Weekday() == time.Saturday || d.Weekday() == time.Sunday) {
			// observed the following Monday; Date stays December 26
			for obs.Weekday() != time.Monday {
				obs = obs.AddDate(0, 0, 1)
			}
		}
		out = append(out, Holiday{
			Country:    country,
			Name:       name,
			Aliases:    aliases,
			Date:       d,
			Observance: obs,
			Type:       typ,
			Scope:      scopeString(r.regions, r.except),
			Source:     "rule",
		})
	}
	return out
}
