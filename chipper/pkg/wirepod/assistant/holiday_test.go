package assistant

import (
	"testing"
	"time"

	"github.com/kercre123/wire-pod/chipper/pkg/sysloc"
)

// fixedNow: Wednesday, December 23, 2026, 15:05 UTC.
var fixedNow = time.Date(2026, time.December, 23, 15, 5, 0, 0, time.UTC)

func withLocation(t *testing.T, country, region string) {
	t.Helper()
	sysloc.SetOverride(&sysloc.Info{Country: country, Region: region, Label: country})
	t.Cleanup(func() { sysloc.SetOverride(nil) })
}

func TestHolidayResponsesOntario(t *testing.T) {
	withLocation(t, "CA", "ON")
	cases := []struct{ phrase, want string }{
		{"is it a holiday today", "No, today is not a holiday in Ontario."},
		{"is it a holiday", "No, today is not a holiday in Ontario."},
		{"is december 25 a holiday", "Yes, December 25, 2026 is Christmas Day in Ontario."},
		{"is december 24 a holiday", "No, December 24, 2026 is not a holiday in Ontario."},
		{"what's the next holiday", "The next holiday is Christmas Day on Friday, December 25, 2026 in Ontario."},
		{"when is thanksgiving", "Thanksgiving is on Monday, October 11, 2027 in Ontario."},
		{"when is family day", "Family Day is on Monday, February 15, 2027 in Ontario."},
		{"how many days until christmas", "Christmas Day is in 2 days in Ontario."},
	}
	for _, c := range cases {
		got, ok := holidayResponseAt(c.phrase, fixedNow)
		if !ok {
			t.Errorf("holidayResponseAt(%q) not matched", c.phrase)
			continue
		}
		if got != c.want {
			t.Errorf("holidayResponseAt(%q) = %q, want %q", c.phrase, got, c.want)
		}
	}
}

func TestHolidayVictoriaDayAliasQuebec(t *testing.T) {
	withLocation(t, "CA", "QC")
	// "victoria day" must find the QC-renamed National Patriotes Day via alias.
	got, ok := holidayResponseAt("when is victoria day", fixedNow)
	if !ok {
		t.Fatal("victoria day query not matched in QC")
	}
	want := "National Patriotes Day is on Monday, May 24, 2027 in Quebec."
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestHolidayRegionExclusions(t *testing.T) {
	withLocation(t, "CA", "QC")
	got, ok := holidayResponseAt("when is family day", fixedNow)
	if !ok {
		t.Fatal("family day query not matched in QC")
	}
	if got != "Family Day is not a holiday in Quebec." {
		t.Errorf("got %q", got)
	}
	// Good Friday is not observed in QC.
	got, ok = holidayResponseAt("is april 3 a holiday", fixedNow)
	if !ok || got != "No, April 3, 2027 is not a holiday in Quebec." {
		// next occurrence of Apr 3 from Dec 23 2026 is 2027; Good Friday 2027 = Mar 26, so Apr 3 2027 is indeed not a holiday
		t.Errorf("got %q (ok=%v)", got, ok)
	}
}

func TestHolidayPlaceOverride(t *testing.T) {
	// Host location unknown/ambiguous; "in manila" supplies the scope.
	withLocation(t, "", "")
	got, ok := holidayResponseAt("is it a holiday in manila", fixedNow)
	if !ok {
		t.Fatal("manila override not matched")
	}
	if got != "No, today is not a holiday." {
		t.Errorf("got %q", got)
	}
	got, ok = holidayResponseAt("when is thanksgiving in ontario", fixedNow)
	if !ok || got != "Thanksgiving is on Monday, October 11, 2027 in Ontario." {
		t.Errorf("ontario override: got %q (ok=%v)", got, ok)
	}
}

func TestHolidayUnknownLocationFallsThrough(t *testing.T) {
	withLocation(t, "", "")
	for _, p := range []string{"when is thanksgiving", "is it a holiday today", "what's the next holiday"} {
		if got, ok := holidayResponseAt(p, fixedNow); ok {
			t.Errorf("%q should fall through with unknown location, got %q", p, got)
		}
	}
}

func TestHolidayNoFalsePositives(t *testing.T) {
	withLocation(t, "CA", "ON")
	for _, p := range []string{
		"set a timer for 10 minutes",
		"what time is it",
		"is december 25 a friday", // weekday question, handled by the time parser
		"play some music",
	} {
		if got, ok := holidayResponseAt(p, fixedNow); ok {
			t.Errorf("holidayResponseAt(%q) should not match, got %q", p, got)
		}
	}
}

func TestSplitPlace(t *testing.T) {
	phrase, place, ok := splitPlace("what time is it in manila")
	if !ok || phrase != "what time is it" || place.Country != "PH" || place.Zone != "Asia/Manila" {
		t.Errorf("splitPlace = %q %+v %v", phrase, place, ok)
	}
	phrase, place, ok = splitPlace("when is family day in ontario")
	if !ok || phrase != "when is family day" || place.Country != "CA" || place.Region != "ON" {
		t.Errorf("splitPlace = %q %+v %v", phrase, place, ok)
	}
	// no place at all: phrase unchanged, not found
	phrase, _, ok = splitPlace("what time is it")
	if ok || phrase != "what time is it" {
		t.Errorf("splitPlace without place = %q %v", phrase, ok)
	}
	// "in" that isn't a place must not trigger (phrase unchanged, not found)
	phrase, _, ok = splitPlace("is it a holiday in atlantis")
	if ok || phrase != "is it a holiday in atlantis" {
		t.Errorf("splitPlace unknown place = %q %v", phrase, ok)
	}
}
