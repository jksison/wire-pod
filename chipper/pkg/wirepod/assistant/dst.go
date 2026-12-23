package assistant

import (
	"fmt"
	"time"
)

// dstAnnouncement returns a spoken reminder about the next daylight saving
// time transition in the local (system) timezone, but only when it is at
// most 7 days away. Returns ("", false) when there is no upcoming change
// within the window (e.g. zones that don't observe DST).
func dstAnnouncement(now time.Time) (string, bool) {
	return dstAnnouncementAt(now, time.Local)
}

// dstAnnouncementAt is the testable core of dstAnnouncement: a pure function
// of the current moment and the timezone to inspect.
//
// It finds the next day whose UTC offset differs from the current offset by
// sampling local noon each day (noon avoids the 2 AM transition ambiguity),
// then renders "In N days, daylight saving time begins/ends and clocks go
// forward/back one hour."
func dstAnnouncementAt(now time.Time, loc *time.Location) (string, bool) {
	now = now.In(loc)
	_, baseOff := now.Zone()
	todayNoon := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, loc)
	for i := 0; i <= 400; i++ {
		day := todayNoon.AddDate(0, 0, i)
		_, off := day.Zone()
		if off == baseOff {
			continue
		}
		// First offset change found: this is the next transition.
		if i > 7 {
			return "", false
		}
		forward := off > baseOff
		when := fmt.Sprintf("In %d days", i)
		switch i {
		case 0:
			when = "Today"
		case 1:
			when = "Tomorrow"
		}
		verb, phrase := "ends", "go back"
		if forward {
			verb, phrase = "begins", "go forward"
		}
		return fmt.Sprintf("%s, daylight saving time %s and clocks %s one hour.", when, verb, phrase), true
	}
	return "", false
}