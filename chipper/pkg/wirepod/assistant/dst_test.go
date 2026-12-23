package assistant

import (
	"strings"
	"testing"
	"time"
)

// Ground truth from zdump -v America/Toronto:
//   spring forward (EST->EDT): Sun Mar 14 2027, 2:00 AM local
//   fall back    (EDT->EST): Sun Nov  7 2027, 2:00 AM local
func toronto(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/Toronto")
	if err != nil {
		t.Skipf("tzdata unavailable: %v", err)
	}
	return loc
}

func TestDSTAnnouncementSpringForwardWithin7Days(t *testing.T) {
	loc := toronto(t)
	// March 11, 2027 -> transition on March 14 = 3 days away
	now := time.Date(2027, 3, 11, 8, 0, 0, 0, loc)
	msg, ok := dstAnnouncementAt(now, loc)
	if !ok {
		t.Fatal("expected an announcement 3 days before spring forward")
	}
	if !strings.Contains(msg, "In 3 days") || !strings.Contains(msg, "begins") || !strings.Contains(msg, "go forward") {
		t.Errorf("unexpected announcement: %q", msg)
	}
}

func TestDSTAnnouncementBoundaryIs7Days(t *testing.T) {
	loc := toronto(t)
	// exactly 7 days out: included
	now := time.Date(2027, 3, 7, 8, 0, 0, 0, loc)
	if _, ok := dstAnnouncementAt(now, loc); !ok {
		t.Error("expected an announcement exactly 7 days before the transition")
	}
	// 8 days out: excluded
	now = time.Date(2027, 3, 6, 8, 0, 0, 0, loc)
	if msg, ok := dstAnnouncementAt(now, loc); ok {
		t.Errorf("expected no announcement 8 days out, got %q", msg)
	}
}

func TestDSTAnnouncementTransitionDayBeforeChange(t *testing.T) {
	loc := toronto(t)
	// 12:30 AM on transition day, before the 2 AM switch: "Today"
	now := time.Date(2027, 3, 14, 0, 30, 0, 0, loc)
	msg, ok := dstAnnouncementAt(now, loc)
	if !ok {
		t.Fatal("expected an announcement on the transition day itself")
	}
	if !strings.HasPrefix(msg, "Today,") || !strings.Contains(msg, "begins") {
		t.Errorf("unexpected announcement: %q", msg)
	}
}

func TestDSTAnnouncementDayAfterTransitionStaysQuiet(t *testing.T) {
	loc := toronto(t)
	// The day after spring forward, the next change (Nov 7) is far away.
	now := time.Date(2027, 3, 15, 8, 0, 0, 0, loc)
	if msg, ok := dstAnnouncementAt(now, loc); ok {
		t.Errorf("expected no announcement the day after a transition, got %q", msg)
	}
}

func TestDSTAnnouncementFallBack(t *testing.T) {
	loc := toronto(t)
	// Nov 2, 2027 -> fall back on Nov 7 = 5 days away
	now := time.Date(2027, 11, 2, 8, 0, 0, 0, loc)
	msg, ok := dstAnnouncementAt(now, loc)
	if !ok {
		t.Fatal("expected an announcement before fall back")
	}
	if !strings.Contains(msg, "In 5 days") || !strings.Contains(msg, "ends") || !strings.Contains(msg, "go back") {
		t.Errorf("unexpected announcement: %q", msg)
	}
}

func TestDSTAnnouncementNoDstZone(t *testing.T) {
	loc := time.FixedZone("UTC", 0)
	now := time.Date(2027, 6, 1, 8, 0, 0, 0, loc)
	if msg, ok := dstAnnouncementAt(now, loc); ok {
		t.Errorf("expected no announcement in a zone without DST, got %q", msg)
	}
}