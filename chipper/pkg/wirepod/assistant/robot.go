package assistant

import (
	"context"
	"strings"
	"time"

	"github.com/fforchino/vector-go-sdk/pkg/vectorpb"
	"github.com/kercre123/wire-pod/chipper/pkg/botconn"
)

func handleRobotStatus(t, esn string) bool {
	switch {
	case strings.Contains(t, "battery"):
		batteryStatus(esn)
		return true
	case t == "go charge yourself" || t == "go charge" || t == "go home" ||
		t == "return to charger" || t == "go back to your charger" ||
		strings.HasPrefix(t, "go charge"):
		goCharge(esn)
		return true
	}
	return false
}

func batteryStatus(esn string) {
	robot, err := botconn.Get(esn)
	if err != nil {
		speak(esn, "I can't check my battery right now.")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	resp, err := robot.Conn.BatteryState(ctx, &vectorpb.BatteryStateRequest{})
	if err != nil {
		speak(esn, "I can't check my battery right now.")
		return
	}
	level := "unknown"
	switch resp.BatteryLevel {
	case vectorpb.BatteryLevel_BATTERY_LEVEL_LOW:
		level = "low"
	case vectorpb.BatteryLevel_BATTERY_LEVEL_NOMINAL:
		level = "normal"
	case vectorpb.BatteryLevel_BATTERY_LEVEL_FULL:
		level = "full"
	}
	msg := "My battery is " + level
	if resp.IsCharging || resp.IsOnChargerPlatform {
		msg += " and I'm charging."
	} else {
		msg += "."
	}
	speak(esn, msg)
}

func goCharge(esn string) {
	robot, err := botconn.Get(esn)
	if err != nil {
		speak(esn, "I can't find my charger right now.")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, err = robot.Conn.DriveOnCharger(ctx, &vectorpb.DriveOnChargerRequest{})
	if err != nil {
		speak(esn, "Sorry, I couldn't drive to the charger.")
		return
	}
	speak(esn, "On my way to the charger. See you in a bit!")
}
