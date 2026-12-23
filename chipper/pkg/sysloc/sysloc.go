// Package sysloc infers the host machine's location from its OS timezone.
//
// Detection order (first success wins):
//
//  1. WIREPOD_LOCATION env var — explicit override, format "CA:ON" or "PH"
//     (country code with optional ":region"). Use this when automatic
//     detection is wrong or ambiguous.
//  2. TZ env var — an IANA name such as "America/Toronto" (Go's time.Local
//     honors it too, so clock answers stay consistent).
//  3. /etc/localtime symlink target (Linux/macOS) — e.g.
//     /usr/share/zoneinfo/America/Toronto -> America/Toronto.
//  4. /etc/timezone (Debian-style files).
//  5. Best-effort heuristics from the local zone abbreviation and UTC
//     offsets: Newfoundland (NST/NDT) and the Philippines (UTC+8, no DST)
//     are unambiguous. US-vs-Canada cannot be distinguished from a generic
//     North American offset (EST..PST cover both countries), so Country is
//     left empty there — callers should fall back gracefully or set
//     WIREPOD_LOCATION.
//
// The zone->country/region mapping covers the IANA zones of Canada's
// provinces/territories, US time zones, and Asia/Manila.
package sysloc

import (
	"os"
	"strings"
	"sync"
	"time"
)

// Info describes an inferred (or overridden) location.
type Info struct {
	Zone    string // IANA timezone name when known, e.g. "America/Toronto"
	Country string // "CA", "US", "PH" when inferable; "" when unknown/ambiguous
	Region  string // Canadian province/territory code for holidays, e.g. "ON"
	Label   string // human-readable best effort, e.g. "Toronto"
}

// Place is a spoken-location override ("what time is it in manila").
type Place struct {
	Country string
	Region  string
	Zone    string // IANA zone; empty when a place maps to no single zone
}

var (
	mu       sync.Mutex
	override *Info
)

// SetOverride forces Detect to return the given info (used by tests and by
// callers that know better). Pass nil to clear.
func SetOverride(info *Info) {
	mu.Lock()
	defer mu.Unlock()
	override = info
}

// Detect returns the host location, cached after the first real detection.
func Detect() Info {
	mu.Lock()
	if override != nil {
		o := *override
		mu.Unlock()
		return o
	}
	mu.Unlock()

	onceDo(func() {
		cached = detect(os.Getenv("WIREPOD_LOCATION"), os.Getenv("TZ"),
			os.Readlink, os.ReadFile, localZoneFacts)
	})
	mu.Lock()
	out := cached
	mu.Unlock()
	return out
}

var (
	once   sync.Once
	cached Info
)

func onceDo(f func()) { once.Do(f) }

// localZoneFacts reports the current zone abbreviation and the UTC offsets
// (seconds east of UTC) observed in January and July locally. Comparing the
// two reveals whether DST is in effect.
func localZoneFacts() (abbr string, janOff, julOff int) {
	now := time.Now()
	jan := time.Date(now.Year(), time.January, 1, 12, 0, 0, 0, time.Local)
	jul := time.Date(now.Year(), time.July, 1, 12, 0, 0, 0, time.Local)
	abbr, janOff = jan.Zone()
	_, julOff = jul.Zone()
	return abbr, janOff, julOff
}

// detect is the testable core: every external fact is injected.
func detect(wirepodLocation, tzEnv string,
	readlink func(string) (string, error),
	readFile func(string) ([]byte, error),
	zoneFacts func() (string, int, int),
) Info {
	// 1. explicit override
	if s := strings.TrimSpace(wirepodLocation); s != "" {
		if info, ok := parseLocationSpec(s); ok {
			return info
		}
	}
	// 2. TZ env var (IANA name)
	if tz := strings.TrimSpace(tzEnv); tz != "" {
		if _, err := time.LoadLocation(tz); err == nil {
			return infoForZone(tz)
		}
	}
	// 3. /etc/localtime symlink
	if readlink != nil {
		if target, err := readlink("/etc/localtime"); err == nil && target != "" {
			if i := strings.LastIndex(target, "zoneinfo/"); i >= 0 {
				if zone := target[i+len("zoneinfo/"):]; zone != "" {
					return infoForZone(zone)
				}
			}
		}
	}
	// 4. /etc/timezone and friends
	if readFile != nil {
		for _, p := range []string{"/etc/timezone", "/etc/conf.d/clock"} {
			if b, err := readFile(p); err == nil {
				if zone := cleanZoneFile(string(b)); zone != "" {
					return infoForZone(zone)
				}
			}
		}
	}
	// 5. heuristics from abbreviation/offsets
	abbr, janOff, julOff := zoneFacts()
	return heuristicInfo(abbr, janOff, julOff)
}

func cleanZoneFile(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndex(s, "zoneinfo/"); i >= 0 { // Gentoo style: TIMEZONE="America/Toronto"
		s = s[i+len("zoneinfo/"):]
	} else if i := strings.Index(s, "="); i >= 0 { // KEY="value" or KEY=value
		s = s[i+1:]
	}
	s = strings.Trim(strings.TrimSpace(s), "\"'")
	if _, err := time.LoadLocation(s); err != nil {
		return ""
	}
	return s
}

// parseLocationSpec handles "CA", "CA:ON", "PH" (case-insensitive).
func parseLocationSpec(s string) (Info, bool) {
	parts := strings.SplitN(strings.ToUpper(s), ":", 2)
	country := parts[0]
	switch country {
	case "CA", "US", "PH":
	default:
		return Info{}, false
	}
	info := Info{Country: country, Label: country}
	if len(parts) == 2 {
		info.Region = strings.TrimSpace(parts[1])
		if info.Region == "" || !validRegion(info.Region) {
			return Info{}, false
		}
	}
	return info, true
}

func validRegion(r string) bool {
	for _, v := range []string{"AB", "BC", "MB", "NB", "NL", "NS", "NT", "NU", "ON", "PE", "QC", "SK", "YT"} {
		if r == v {
			return true
		}
	}
	return false
}

// zoneCountryRegion maps IANA zones to (country, Canadian region).
var zoneCountryRegion = map[string][2]string{
	// Canada — each zone maps to exactly one province/territory.
	"America/Toronto":     {"CA", "ON"},
	"America/Montreal":    {"CA", "QC"},
	"America/Vancouver":   {"CA", "BC"},
	"America/Winnipeg":    {"CA", "MB"},
	"America/Regina":      {"CA", "SK"},
	"America/Edmonton":    {"CA", "AB"},
	"America/Halifax":     {"CA", "NS"},
	"America/St_Johns":    {"CA", "NL"},
	"America/Yellowknife": {"CA", "NT"},
	"America/Whitehorse":  {"CA", "YT"},
	"America/Iqaluit":     {"CA", "NU"},
	// Philippines.
	"Asia/Manila": {"PH", ""},
	// United States (federal holidays only; no region).
	"America/New_York":             {"US", ""},
	"America/Detroit":              {"US", ""},
	"America/Indiana/Indianapolis": {"US", ""},
	"America/Chicago":              {"US", ""},
	"America/Menominee":            {"US", ""},
	"America/Denver":               {"US", ""},
	"America/Phoenix":              {"US", ""},
	"America/Los_Angeles":          {"US", ""},
	"America/Anchorage":            {"US", ""},
	"America/Juneau":               {"US", ""},
	"Pacific/Honolulu":             {"US", ""},
}

func infoForZone(zone string) Info {
	info := Info{Zone: zone}
	if i := strings.LastIndex(zone, "/"); i >= 0 && i+1 < len(zone) {
		info.Label = zone[i+1:]
	} else {
		info.Label = zone
	}
	if cr, ok := zoneCountryRegion[zone]; ok {
		info.Country, info.Region = cr[0], cr[1]
	}
	return info
}

// heuristicInfo is the last resort: only unambiguous cases yield a country.
func heuristicInfo(abbr string, janOff, julOff int) Info {
	info := Info{Label: abbr}
	switch abbr {
	case "NST", "NDT": // Newfoundland — unambiguously Canada
		info.Country, info.Region = "CA", "NL"
		return info
	}
	// Philippines: UTC+8 year-round (no DST). Among CA/US/PH this offset
	// pattern is unique to the Philippines.
	if janOff == 8*3600 && julOff == 8*3600 {
		info.Country = "PH"
		return info
	}
	// North American offsets span both the US and Canada; do not guess.
	return info
}

// places maps spoken location names to overrides for "in <place>" phrasings.
var places = map[string]Place{
	"manila":                {Country: "PH", Zone: "Asia/Manila"},
	"metro manila":          {Country: "PH", Zone: "Asia/Manila"},
	"philippines":           {Country: "PH", Zone: "Asia/Manila"},
	"toronto":               {Country: "CA", Region: "ON", Zone: "America/Toronto"},
	"ontario":               {Country: "CA", Region: "ON"},
	"on":                    {Country: "CA", Region: "ON"},
	"vancouver":             {Country: "CA", Region: "BC", Zone: "America/Vancouver"},
	"british columbia":      {Country: "CA", Region: "BC"},
	"bc":                    {Country: "CA", Region: "BC"},
	"montreal":              {Country: "CA", Region: "QC", Zone: "America/Montreal"},
	"quebec":                {Country: "CA", Region: "QC"},
	"qc":                    {Country: "CA", Region: "QC"},
	"calgary":               {Country: "CA", Region: "AB", Zone: "America/Edmonton"},
	"edmonton":              {Country: "CA", Region: "AB", Zone: "America/Edmonton"},
	"alberta":               {Country: "CA", Region: "AB"},
	"ab":                    {Country: "CA", Region: "AB"},
	"winnipeg":              {Country: "CA", Region: "MB", Zone: "America/Winnipeg"},
	"manitoba":              {Country: "CA", Region: "MB"},
	"mb":                    {Country: "CA", Region: "MB"},
	"halifax":               {Country: "CA", Region: "NS", Zone: "America/Halifax"},
	"nova scotia":           {Country: "CA", Region: "NS"},
	"ns":                    {Country: "CA", Region: "NS"},
	"regina":                {Country: "CA", Region: "SK", Zone: "America/Regina"},
	"saskatoon":             {Country: "CA", Region: "SK", Zone: "America/Regina"},
	"saskatchewan":          {Country: "CA", Region: "SK"},
	"sk":                    {Country: "CA", Region: "SK"},
	"st johns":              {Country: "CA", Region: "NL", Zone: "America/St_Johns"},
	"newfoundland":          {Country: "CA", Region: "NL", Zone: "America/St_Johns"},
	"nl":                    {Country: "CA", Region: "NL"},
	"yellowknife":           {Country: "CA", Region: "NT", Zone: "America/Yellowknife"},
	"northwest territories": {Country: "CA", Region: "NT"},
	"whitehorse":            {Country: "CA", Region: "YT", Zone: "America/Whitehorse"},
	"yukon":                 {Country: "CA", Region: "YT"},
	"yt":                    {Country: "CA", Region: "YT"},
	"iqaluit":               {Country: "CA", Region: "NU", Zone: "America/Iqaluit"},
	"nunavut":               {Country: "CA", Region: "NU"},
	"nu":                    {Country: "CA", Region: "NU"},
	"canada":                {Country: "CA"},
	"new york":              {Country: "US", Zone: "America/New_York"},
	"nyc":                   {Country: "US", Zone: "America/New_York"},
	"chicago":               {Country: "US", Zone: "America/Chicago"},
	"los angeles":           {Country: "US", Zone: "America/Los_Angeles"},
	"seattle":               {Country: "US", Zone: "America/Los_Angeles"},
	"denver":                {Country: "US", Zone: "America/Denver"},
	"phoenix":               {Country: "US", Zone: "America/Phoenix"},
	"honolulu":              {Country: "US", Zone: "Pacific/Honolulu"},
	"usa":                   {Country: "US"},
	"us":                    {Country: "US"},
	"united states":         {Country: "US"},
}

// LookupPlace resolves a spoken location name (case-insensitive, e.g.
// "manila", "Ontario") to a Place override.
func LookupPlace(name string) (Place, bool) {
	p, ok := places[strings.ToLower(strings.TrimSpace(name))]
	return p, ok
}
