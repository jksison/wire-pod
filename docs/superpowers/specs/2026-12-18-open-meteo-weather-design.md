# Open-Meteo weather provider — design

Date: 2026-12-18
Status: approved by human partner (in conversation)

## Intent & why

Vector's weather feature today requires a paid-signup API (weatherapi.com or
OpenWeatherMap) with an API key. The owner runs a local LLM stack and wants
working weather with **no account, no key, no cost**. An LLM alone cannot
answer weather questions (no live data; it would hallucinate), so the data
must come from a free real-time source: **Open-Meteo** (verified working,
free, keyless).

## Goals

- `weather.provider = "open-meteo"` works end-to-end with an empty key.
- Existing phrasings keep working: "what's the weather", "weather in <city>",
  "tomorrow", "this afternoon", etc. (forecast-time parsing is reused as-is).
- Condition vocabulary stays identical ("Sunny", "Cloudy", "Rain", "Snow",
  "Windy", ...) so localization/animations are unaffected.
- Units: reuse existing `weather.unit` / robot-settings logic (default F).

## Non-goals

- No LLM-phrased weather answers (possible future "Option B").
- No changes to the other two providers.
- No new config fields; no web UI redesign.

## Constraints

- Repo PR guidelines: minimally invasive, no test-filling, no big overhauls.
- Must compile on macOS arm64 with the repo's Go toolchain; wire-pod also runs
  under Linux/Docker (no OS-specific code).
- Open-Meteo endpoints (verified 2026-12-18):
  - Geocoding: `https://geocoding-api.open-meteo.com/v1/search?name=<loc>&count=1`
    → `results[0].latitude/longitude/name/country`
  - Forecast: `https://api.open-meteo.com/v1/forecast?latitude=..&longitude=..
    &current=temperature_2m,weather_code&hourly=temperature_2m,weather_code
    &temperature_unit=fahrenheit|celsius&timezone=auto&forecast_days=2`
  - WMO weather codes → condition mapping (same vocabulary as OWM branch):
    0 clear (day→Sunny/night→Stars via sunrise/sunset or hour), 1-2 partly
    cloudy→Cloudy, 3 overcast→Cloudy, 45/48 fog→Rain (matches OWM branch's
    Mist/Fog choice), 51-67 drizzle/rain→Rain, 71-77 snow→Snow, 80-82
    showers→Rain, 85/86 snow showers→Snow, 95-99 thunder→Thunderstorms.
    Day/night for "Sunny" vs "Stars": use the returned local hour
    (approximate sunset ~18:00 local is acceptable; keep it simple).

## The how (decided)

- **Approaches considered**: (a) Open-Meteo provider — chosen; (b) let the LLM
  guess weather — rejected, hallucinations; (c) fetch weather then phrase via
  local LLM — deferred (Option B), more plumbing in kgsim.go.
- `chipper/pkg/wirepod/ttr/weather.go`:
  - New branch `weatherAPIProvider == "open-meteo"` in `getWeather()`,
    following the OpenWeatherMap branch's structure (geocode → fetch → map).
  - Enable check: treat empty key as OK when provider is `open-meteo`.
  - Failure fallback: same sentinel values the other branches use on error
    (`local_datetime = "test"` triggers the existing "not configured" path —
    for open-meteo network errors, log and use that sentinel so the robot
    speaks a graceful message instead of panicking; note existing branches
    `panic(err)` on network failure — we will NOT panic; we degrade).
- `chipper/webroot/setup.html`: add `<option value="open-meteo">Open-Meteo
  (no API key needed)</option>`.
- `chipper/webroot/js/main.js`: `checkWeather()` hides the key field when
  provider is `""` **or** `"open-meteo"`; saving sends empty key.
- Builder discretion: exact struct shapes for JSON parsing, minor log wording.

## Verification

- `go build ./...` (repo toolchain) for chipper.
- Standalone curl of both endpoints (done at design time).
- End-to-end: ask Vector "what's the weather" / "weather in Chicago" after
  setting provider; watch wire-pod logs for parsed values.

## Left to the builder

- Precise WMO-code mapping table placement (helper func near other weather
  helpers).
- Whether to reuse `openWeatherMapAPIGeoCodingStruct` naming or add small
  open-meteo-specific structs (prefer new, clearly named structs).