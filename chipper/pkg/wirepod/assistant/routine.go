package assistant

import (
	"encoding/json"
	"time"

	"github.com/kercre123/wire-pod/chipper/pkg/vars"
	"github.com/kercre123/wire-pod/chipper/pkg/wirepod/reminders"
)

func goodMorning(esn string) {
	parts := []string{"Good morning! It's " + time.Now().Format("3:04 pm") + "."}

	if loc := robotLocation(esn); loc != "" && WeatherFn != nil {
		if wx, detail := WeatherFn(loc); wx != "" {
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
