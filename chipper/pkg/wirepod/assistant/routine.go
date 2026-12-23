package assistant

import (
	"encoding/json"
	"time"

	"github.com/kercre123/wire-pod/chipper/pkg/vars"
	"github.com/kercre123/wire-pod/chipper/pkg/wirepod/reminders"
)

func goodMorning(esn string) {
	now := time.Now()
	parts := []string{"Good morning! It's " + dateLabel(now) + " at " + now.Format("3:04 pm") + "."}
	if dst, ok := dstAnnouncement(now); ok {
		parts = append(parts, dst)
	}

	if loc := robotLocation(esn); loc != "" && WeatherFn != nil {
		if wx, detail := WeatherFn(loc, robotUnits(esn)); wx != "" {
			parts = append(parts, wx+" "+detail+".")
		}
	}
	if list := reminders.SummaryFor(esn); list != "" {
		parts = append(parts, list)
	}
	speak(esn, joinParts(parts))
}

func joinParts(parts []string) string {
	out := parts[0]
	for _, p := range parts[1:] {
		out += " " + p
	}
	return out
}

// robotUnits returns the robot's preferred temperature unit ("F" or "C")
// from its jdoc settings, or "" if unknown. Without this, weather summaries
// fall back to the pod config unit (Fahrenheit by default), which conflicts
// with robots set to Celsius.
func robotUnits(esn string) string {
	jdoc, exists := vars.GetJdoc("vic:"+esn, "vic.RobotSettings")
	if !exists {
		return ""
	}
	var settings struct {
		TempIsFahrenheit bool `json:"temp_is_fahrenheit"`
	}
	if err := json.Unmarshal([]byte(jdoc.JsonDoc), &settings); err != nil {
		return ""
	}
	if settings.TempIsFahrenheit {
		return "F"
	}
	return "C"
}

func robotLocation(esn string) string {
	jdoc, exists := vars.GetJdoc("vic:"+esn, "vic.RobotSettings")
	if !exists {
		return ""
	}
	var settings struct {
		DefaultLocation string `json:"default_location"`
	}
	if err := json.Unmarshal([]byte(jdoc.JsonDoc), &settings); err != nil {
		return ""
	}
	return settings.DefaultLocation
}
