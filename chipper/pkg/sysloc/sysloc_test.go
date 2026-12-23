package sysloc

import (
	"errors"
	"testing"
)

// fakeFS builds injected readlink/readFile functions.
func fakeFS(links, files map[string]string) (func(string) (string, error), func(string) ([]byte, error)) {
	readlink := func(p string) (string, error) {
		if v, ok := links[p]; ok {
			return v, nil
		}
		return "", errors.New("not found")
	}
	readFile := func(p string) ([]byte, error) {
		if v, ok := files[p]; ok {
			return []byte(v), nil
		}
		return nil, errors.New("not found")
	}
	return readlink, readFile
}

func noFacts() (string, int, int) { return "", 0, 0 }

func TestDetectTZEnv(t *testing.T) {
	info := detect("", "America/Toronto", nil, nil, noFacts)
	if info.Country != "CA" || info.Region != "ON" || info.Zone != "America/Toronto" {
		t.Errorf("TZ detection = %+v, want CA/ON America/Toronto", info)
	}
}

func TestDetectWirepodLocationOverride(t *testing.T) {
	// Explicit override wins over everything.
	info := detect("CA:QC", "America/Toronto", nil, nil, noFacts)
	if info.Country != "CA" || info.Region != "QC" {
		t.Errorf("override = %+v, want CA/QC", info)
	}
	info = detect("PH", "", nil, nil, noFacts)
	if info.Country != "PH" || info.Region != "" {
		t.Errorf("override PH = %+v", info)
	}
	// Invalid specs fall through to other sources.
	info = detect("MARS:ZZ", "Asia/Manila", nil, nil, noFacts)
	if info.Country != "PH" {
		t.Errorf("invalid override should fall through, got %+v", info)
	}
}

func TestDetectEtcLocaltimeSymlink(t *testing.T) {
	rl, rf := fakeFS(
		map[string]string{"/etc/localtime": "/usr/share/zoneinfo/America/Vancouver"},
		nil,
	)
	info := detect("", "", rl, rf, noFacts)
	if info.Country != "CA" || info.Region != "BC" {
		t.Errorf("localtime symlink = %+v, want CA/BC", info)
	}
}

func TestDetectEtcTimezoneFile(t *testing.T) {
	rl, rf := fakeFS(nil, map[string]string{"/etc/timezone": "Asia/Manila\n"})
	info := detect("", "", rl, rf, noFacts)
	if info.Country != "PH" || info.Zone != "Asia/Manila" {
		t.Errorf("/etc/timezone = %+v, want PH", info)
	}
	// Gentoo-style quoted value.
	_, rf = fakeFS(nil, map[string]string{"/etc/conf.d/clock": `TIMEZONE="America/Toronto"`})
	info = detect("", "", nil, rf, noFacts)
	if info.Country != "CA" || info.Region != "ON" {
		t.Errorf("conf.d/clock = %+v, want CA/ON", info)
	}
}

func TestDetectHeuristics(t *testing.T) {
	cases := []struct {
		abbr        string
		janOff, jul int
		wantCountry string
		wantRegion  string
	}{
		{"NST", -12600, -12600, "CA", "NL"}, // Newfoundland Standard
		{"NDT", -9000, -9000, "CA", "NL"},   // Newfoundland Daylight
		{"PHT", 28800, 28800, "PH", ""},     // Philippines: +8, no DST
		{"EST", -18000, -18000, "", ""},     // US or Canada — do not guess
		{"PST", -28800, -25200, "", ""},     // PST/PDT — ambiguous
		{"CST", 28800, 28800, "PH", ""},     // +8 year-round is PH even if abbr looks odd
	}
	for _, c := range cases {
		info := detect("", "", nil, nil, func() (string, int, int) { return c.abbr, c.janOff, c.jul })
		if info.Country != c.wantCountry || info.Region != c.wantRegion {
			t.Errorf("heuristic(%s,%d,%d) = %+v, want %s/%s",
				c.abbr, c.janOff, c.jul, info, c.wantCountry, c.wantRegion)
		}
	}
}

func TestZoneMappingCoverage(t *testing.T) {
	// Every Canadian IANA zone in the table must map to CA with a region.
	for zone, cr := range zoneCountryRegion {
		if cr[0] == "CA" && cr[1] == "" {
			t.Errorf("zone %s maps to CA without a region", zone)
		}
	}
	if cr := zoneCountryRegion["Asia/Manila"]; cr[0] != "PH" {
		t.Errorf("Asia/Manila = %+v", cr)
	}
	if cr := zoneCountryRegion["America/New_York"]; cr[0] != "US" || cr[1] != "" {
		t.Errorf("America/New_York = %+v, want US without region", cr)
	}
}

func TestLookupPlace(t *testing.T) {
	cases := []struct {
		in          string
		wantCountry string
		wantRegion  string
		wantZone    string
	}{
		{"Manila", "PH", "", "Asia/Manila"},
		{"  ontario ", "CA", "ON", ""},
		{"Quebec", "CA", "QC", ""},
		{"New York", "US", "", "America/New_York"},
		{"canada", "CA", "", ""},
	}
	for _, c := range cases {
		p, ok := LookupPlace(c.in)
		if !ok {
			t.Errorf("LookupPlace(%q) not found", c.in)
			continue
		}
		if p.Country != c.wantCountry || p.Region != c.wantRegion || p.Zone != c.wantZone {
			t.Errorf("LookupPlace(%q) = %+v, want %s/%s/%s", c.in, p, c.wantCountry, c.wantRegion, c.wantZone)
		}
	}
	if _, ok := LookupPlace("atlantis"); ok {
		t.Error("LookupPlace(atlantis) should not match")
	}
}

func TestSetOverride(t *testing.T) {
	SetOverride(&Info{Country: "PH", Zone: "Asia/Manila", Label: "Manila"})
	defer SetOverride(nil)
	info := Detect()
	if info.Country != "PH" || info.Zone != "Asia/Manila" {
		t.Errorf("Detect with override = %+v", info)
	}
	SetOverride(nil)
	// After clearing, Detect falls back to real detection (must not panic).
	_ = Detect()
}
