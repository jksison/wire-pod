package memoryverse

import (
	"os"
	"time"

	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/vars"
)

// defaultTimezone is used for "today"/"yesterday", spoken dates, and the
// 60-day retention window unless overridden.
const defaultTimezone = "America/Toronto"

// nowFn returns the current instant. Swapped in tests to pin time; all
// day/timezone math still goes through zone().
var nowFn = time.Now

func now() time.Time { return nowFn() }

// zone resolves the configured timezone: env VERSE_TIMEZONE wins, then
// apiConfig memory_verse.timezone, then the default. An invalid value is
// logged and falls back to the default so a typo can never break recall.
func zone() *time.Location {
	name := os.Getenv("VERSE_TIMEZONE")
	if name == "" {
		name = vars.Config().MemoryVerse.Timezone
	}
	if name == "" {
		name = defaultTimezone
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		logger.Println("MemoryVerse: unknown timezone " + name + ", using " + defaultTimezone + ": " + err.Error())
		loc, err = time.LoadLocation(defaultTimezone)
		if err != nil {
			return time.FixedZone("UTC", 0)
		}
		return loc
	}
	return loc
}
