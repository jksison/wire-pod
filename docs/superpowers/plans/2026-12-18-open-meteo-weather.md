# Open-Meteo Weather Provider Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a keyless "open-meteo" weather provider so Vector answers weather questions with real data and no account.

**Architecture:** New branch in the existing `getWeather()` provider switch, mirroring the OpenWeatherMap branch (geocode → fetch → map condition codes). Web UI gains a dropdown option and hides the key field for this provider.

**Tech Stack:** Go (stdlib `net/http`, `encoding/json`), vanilla JS/HTML web UI.

**Spec:** `docs/superpowers/specs/2026-12-18-open-meteo-weather-design.md`

## Global Constraints

- Minimally invasive; no test-filling, no comments bloat (repo PR guidelines — overrides TDD default; verification is build + live curl/e2e).
- No new config fields; existing providers untouched.
- Condition vocabulary limited to: Thunderstorms, Rain, Snow, Windy, Sunny, Stars, Cloudy.
- Build with repo toolchain: `PATH=/Users/johnsison/dev/wire-pod/go/1.27.4-arm64/bin:$PATH`, `GOCACHE=/tmp/gocache-wp` (default cache is root-polluted), from `chipper/`.

## Review Focus

- Geocoder returns zero results (typo'd city) → must degrade to the "test" sentinel, not panic or speak garbage.
- Network failure/timeout to open-meteo → must log and degrade gracefully (never `panic`, unlike older branches).
- Forecast request ("tomorrow") with hourly index past the returned window → clamp to last available hour.
- Provider selected in UI with empty key → config must save `enable: true` with empty key and getWeather must accept it.
- Fahrenheit/Celsius honoring `weather.unit` (default F) and robot-units override already handled upstream.

---

### Task 1: Open-Meteo provider backend

**Files:**
- Modify: `chipper/pkg/wirepod/ttr/weather.go` (enable check near line ~174; new branch after the openweathermap branch inside `getWeather()`)

**Interfaces:**
- Consumes: existing `getWeather(location, botUnits string, hoursFromNow int) (string, string, string, string, string, string)` contract — returns `(condition, is_forecast, local_datetime, speakable_location_string, temperature, temperature_unit)`; `local_datetime == "test"` triggers the existing graceful-error path in `intentparam.go`.
- Produces: provider value `"open-meteo"` accepted by `getWeather()`; helper `openMeteoCondition(code int, isDayHour int) string`.

- [ ] **Step 1: Add structs** near the other response structs in `weather.go`:

```go
type openMeteoGeoStruct struct {
    Results []struct {
        Name      string  `json:"name"`
        Latitude  float64 `json:"latitude"`
        Longitude float64 `json:"longitude"`
        Country   string  `json:"country"`
    } `json:"results"`
}

type openMeteoForecastStruct struct {
    Current struct {
        Time        string  `json:"time"`
        Temperature float64 `json:"temperature_2m"`
        WeatherCode int     `json:"weather_code"`
    } `json:"current"`
    Hourly struct {
        Time        []string  `json:"time"`
        Temperature []float64 `json:"temperature_2m"`
        WeatherCode []int     `json:"weather_code"`
    } `json:"hourly"`
}
```

- [ ] **Step 2: Add helper** `openMeteoCondition(code int, localHour int) string` mapping WMO codes per spec: 0→(6≤localHour<18 ? "Sunny" : "Stars"); 1–3→"Cloudy"; 45/48→"Rain"; 51–67, 80–82→"Rain"; 71–77, 85/86→"Snow"; 95–99→"Thunderstorms"; default "Cloudy".

- [ ] **Step 3: Relax the enable check** in `getWeather()`: `weatherEnabled = true` when `weatherAPIKey != ""` **or** (`weatherAPIEnabled && weatherAPIProvider == "open-meteo"`).

- [ ] **Step 4: Implement the branch** `} else if weatherAPIProvider == "open-meteo" {` after the openweathermap branch:
  1. Geocode: GET `https://geocoding-api.open-meteo.com/v1/search?name=` + `url.QueryEscape(location)` + `&count=1`; unmarshal into `openMeteoGeoStruct`. On error, zero results, or empty `results`: log, set the degrade sentinel (`condition="Snow", is_forecast="false", local_datetime="test", speakable_location_string=location, temperature="120", temperature_unit="C"`) and return. **No panic.**
  2. Fetch: GET `https://api.open-meteo.com/v1/forecast?latitude=..&longitude=..&current=temperature_2m,weather_code&hourly=temperature_2m,weather_code&temperature_unit=fahrenheit|celsius&timezone=auto&forecast_days=2` (unit from `weatherAPIUnit`, C→celsius else fahrenheit). On error: degrade sentinel, return.
  3. If `hoursFromNow == 0`: use `Current`; parse its `Time` (`"2006-01-02T15:04"`) for `local_datetime` and local hour. Else: find index `i` in `Hourly.Time` matching `now.Add(hoursFromNow)` truncated to the hour (compare `"2006-01-02T15"` prefixes of the RFC3339-ish strings; simplest: format `time.Now().Add(time.Hour*time.Duration(hoursFromNow))` and match prefix `t.Format("2006-01-02T15")`; if not found, clamp to last index). Use `Hourly.Temperature[i]`, `Hourly.WeatherCode[i]`, and the hour parsed from `Hourly.Time[i]`.
  4. Set outputs: `condition = openMeteoCondition(code, localHour)`, `is_forecast = "false"`, `local_datetime` = formatted time string, `speakable_location_string = results[0].Name`, `temperature = strconv.Itoa(int(math.Round(temp)))`, `temperature_unit` = weatherAPIUnit (F default).

- [ ] **Step 5: Build** — `go build ./pkg/wirepod/ttr/` with repo toolchain env. Expected: no errors.

- [ ] **Step 6: Standalone verification** — curl the two endpoints once more against a real city and confirm the JSON matches the structs (field names/casing).

- [ ] **Step 7: Commit** — `git add chipper/pkg/wirepod/ttr/weather.go && git commit -m "feat: add Open-Meteo weather provider (no API key required)"`

### Task 2: Web UI support

**Files:**
- Modify: `chipper/webroot/setup.html` (provider `<select>` near line 52-58)
- Modify: `chipper/webroot/js/main.js` (`checkWeather()` near line 219)

**Interfaces:**
- Consumes: provider value `"open-meteo"` from Task 1; existing `/api/set_weather_api` (no server change — it already stores any non-empty provider and enables weather).
- Produces: nothing for other tasks.

- [ ] **Step 1: Add option** to the select in `setup.html`: `<option value="open-meteo">Open-Meteo (no API key needed)</option>`.

- [ ] **Step 2: Hide key field** — in `checkWeather()`, change the display condition to hide `apiKeySpan` when value is `""` **or** `"open-meteo"`; show otherwise. (`sendWeatherAPIKey()` needs no change; it already posts an empty key.)

- [ ] **Step 3: Verify** — reload http://localhost setup page, pick Open-Meteo, confirm the key field disappears and Save returns "Changes successfully applied."; then `sudo`-check via web UI that switching back to None still disables weather.

- [ ] **Step 4: Commit** — `git add chipper/webroot/setup.html chipper/webroot/js/main.js && git commit -m "feat: Open-Meteo option in weather provider UI"`

### Task 3: End-to-end verification

**Files:** none (runtime test; remove `[DIAG]` line afterwards is a separate concern handled elsewhere)

- [ ] **Step 1:** Set provider to open-meteo in the UI (empty key), set the robot's location or plan to say "weather in <city>".
- [ ] **Step 2:** Restart wire-pod (`sudo ./start.sh`), ask Vector "what's the weather" and "what's the weather in Chicago tomorrow".
- [ ] **Step 3:** Expected: logs show geocoded lat/lon and a temperature; Vector speaks current + forecast conditions. Also test a bogus city ("weather in asdkjhqwe") → graceful "not configured"-style message, no crash.