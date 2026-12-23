package wirepod_ttr

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/vars"
	lcztn "github.com/kercre123/wire-pod/chipper/pkg/wirepod/localization"
)

/* TODO:
Create seperate functions for weatherAPI and openweathermap,
create a standard for how weather functions should be created
*/

// *** WEATHERAPI.COM ***

type weatherAPIResponseStruct struct {
	Location struct {
		Name      string `json:"name"`
		Localtime string `json:"localtime"`
	} `json:"location"`
	Current struct {
		LastUpdatedEpoch int     `json:"last_updated_epoch"`
		LastUpdated      string  `json:"last_updated"`
		TempC            float64 `json:"temp_c"`
		TempF            float64 `json:"temp_f"`
		Condition        struct {
			Text string `json:"text"`
			Icon string `json:"icon"`
			Code int    `json:"code"`
		} `json:"condition"`
	} `json:"current"`
}
type weatherAPICladStruct []struct {
	APIValue string `json:"APIValue"`
	CladType string `json:"CladType"`
}

// *** OPEN-METEO ***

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

// *** OPENWEATHERMAP.ORG ***

type openWeatherMapAPIGeoCodingStruct struct {
	Name       string            `json:"name"`
	LocalNames map[string]string `json:"local_names"`
	Lat        float64           `json:"lat"`
	Lon        float64           `json:"lon"`
	Country    string            `json:"country"`
	State      string            `json:"state"`
}

/*
//3.0 API, requires your credit card even to get 1k free requests per day

type openWeatherMapAPIResponseStruct struct {
    Lat      			float64 `json:"lat"`
	Lon					float64 `json:"lon"`
	timezone		  	string `json:"timezone"`
	timezone_offset	  	string `json:"timezone_offset"`
	Current struct {
		DT	 	 	int     `json:"dt"`
		Sunrise	 	int     `json:"sunrise"`
		Sunset	 	int     `json:"sunset"`
		Temp	    float64 `json:"temp"`
		FeelsLike   float64 `json:"feels_like"`
		Pressure	int     `json:"pressure"`
		Humidity	int     `json:"humidity"`
		DewPoint	float64 `json:"dew_point"`
		UVI	        float64 `json:"uvi"`
		Clouds	 	int     `json:"clouds"`
		Visibility	int     `json:"visibility"`
		WindSpeed	float64 `json:"wind_speed"`
		WindDeg	 	int     `json:"wid_deg"`
		WindGust	float64 `json:"wind_gust"`
		Weather        struct {
			Id	 		int    `json:"id"`
			Main 		string `json:"main"`
			Description string `json:"description"`
			Icon 		string `json:"icon"`
		} `json:"weather"`
	} `json:"current"`
}
*/

//2.5 API

func removeEndPunctuation(s string) string {
	if s == "" {
		return s
	}

	runes := []rune(s)
	lastIndex := len(runes) - 1

	if unicode.IsPunct(runes[lastIndex]) {
		return string(runes[:lastIndex])
	}

	return s
}

type WeatherStruct struct {
	Id          int    `json:"id"`
	Main        string `json:"main"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
}

type openWeatherMapAPIResponseStruct struct {
	Coord struct {
		Lat float64 `json:"lat"`
		Lon float64 `json:"lon"`
	} `json:"coord"`
	Weather []WeatherStruct `json:"weather"`
	Base    string          `json:"base"`
	Main    struct {
		Temp      float64 `json:"temp"`
		FeelsLike float64 `json:"feels_like"`
		TempMin   float64 `json:"temp_min"`
		TempMax   float64 `json:"temp_max"`
		Pressure  int     `json:"pressure"`
		Humidity  int     `json:"humidity"`
	} `json:"main"`
	Visibility int `json:"visibility"`
	Wind       struct {
		Speed float64 `json:"speed"`
		Deg   int     `json:"deg"`
	} `json:"wind"`
	Clouds struct {
		All int `json:"all"`
	} `json:"clouds"`
	DT  int `json:"dt"`
	Sys struct {
		Type    int    `json:"type"`
		Id      int    `json:"id"`
		Country string `json:"country"`
		Sunrise int    `json:"sunrise"`
		Sunset  int    `json:"sunset"`
	} `json:"sys"`
	Timezone int    `json:"timezone"`
	Id       int    `json:"id"`
	Name     string `json:"name"`
	Cod      int    `json:"cod"`
}

type openWeatherMapForecastAPIResponseStruct struct {
	Cod     string                            `json:"cod"`
	Message int                               `json:"message"`
	Cnt     int                               `json:"cnt"`
	List    []openWeatherMapAPIResponseStruct `json:"list"`
}

func getWeather(location string, botUnits string, hoursFromNow int) (string, string, string, string, string, string) {
	var weatherEnabled bool
	var condition string
	var is_forecast string
	var local_datetime string
	var speakable_location_string string
	var temperature string
	var temperature_unit string
	weatherAPIEnabled := vars.Config().Weather.Enable
	weatherAPIKey := vars.Config().Weather.Key
	weatherAPIUnit := vars.Config().Weather.Unit
	weatherAPIProvider := vars.Config().Weather.Provider
	if (weatherAPIEnabled && weatherAPIKey != "") || (weatherAPIEnabled && weatherAPIProvider == "open-meteo") {
		weatherEnabled = true
		logger.Println("Weather API enabled")
	} else {
		weatherEnabled = false
		logger.Println("Weather API not enabled, using placeholder")
		if weatherAPIEnabled && weatherAPIKey == "" {
			logger.Println("Weather API enabled, but Weather API key not set")
		}
	}
	if weatherEnabled {
		if botUnits != "" {
			switch botUnits {
			case "F":
				logger.Println("Weather units set to F")
				weatherAPIUnit = "F"
			case "C":
				logger.Println("Weather units set to C")
				weatherAPIUnit = "C"
			}
		} else if weatherAPIUnit != "F" && weatherAPIUnit != "C" {
			logger.Println("Weather API unit not set, using F")
			weatherAPIUnit = "F"
		}
	}

	if weatherEnabled {
		if weatherAPIProvider == "weatherapi.com" {
			params := url.Values{}
			params.Add("key", weatherAPIKey)
			params.Add("q", location)
			params.Add("aqi", "no")
			url := "http://api.weatherapi.com/v1/current.json"
			resp, err := http.PostForm(url, params)
			if err != nil {
				panic(err)
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			weatherResponse := string(body)
			var weatherAPICladMap weatherAPICladStruct
			mapPath := ""
			if runtime.GOOS == "android" || runtime.GOOS == "ios" {
				mapPath = vars.AndroidPath + "/static/weather-map.json"
			} else {
				mapPath = "./weather-map.json"
			}
			jsonFile, _ := os.ReadFile(mapPath)
			json.Unmarshal(jsonFile, &weatherAPICladMap)
			var weatherStruct weatherAPIResponseStruct
			json.Unmarshal([]byte(weatherResponse), &weatherStruct)
			var matchedValue bool
			for _, b := range weatherAPICladMap {
				if b.APIValue == weatherStruct.Current.Condition.Text {
					condition = b.CladType
					logger.Println("API Value: " + b.APIValue + ", Clad Type: " + b.CladType)
					matchedValue = true
					break
				}
			}
			if !matchedValue {
				condition = weatherStruct.Current.Condition.Text
			}
			is_forecast = "false"
			local_datetime = weatherStruct.Current.LastUpdated
			speakable_location_string = weatherStruct.Location.Name
			if weatherAPIUnit == "C" {
				temperature = strconv.Itoa(int(weatherStruct.Current.TempC))
				temperature_unit = "C"
			} else {
				temperature = strconv.Itoa(int(weatherStruct.Current.TempF))
				temperature_unit = "F"
			}
		} else if weatherAPIProvider == "openweathermap.org" {
			// First use geocoding api to convert location into coordinates
			// E.G. http://api.openweathermap.org/geo/1.0/direct?q={city name},{state code},{country code}&limit={limit}&appid={API key}
			url := "http://api.openweathermap.org/geo/1.0/direct?q=" + url.QueryEscape(location) + "&limit=1&appid=" + weatherAPIKey
			resp, err := http.Get(url)
			if err != nil {
				logger.Println(err)
			}
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			geoCodingResponse := string(body)

			var geoCodingInfoStruct []openWeatherMapAPIGeoCodingStruct

			err = json.Unmarshal([]byte(geoCodingResponse), &geoCodingInfoStruct)
			if err != nil {
				logger.Println(err)
				logger.Println("Geolocation API error: " + geoCodingResponse)
			}
			if len(geoCodingInfoStruct) == 0 {
				logger.Println("Geo provided no response.")
				condition = "undefined"
				is_forecast = "false"
				local_datetime = "test"              // preferably local time in UTC ISO 8601 format ("2022-06-15 12:21:22.123")
				speakable_location_string = location // preferably the processed location
				temperature = "120"
				temperature_unit = "C"
				return condition, is_forecast, local_datetime, speakable_location_string, temperature, temperature_unit
			}
			Lat := fmt.Sprintf("%f", geoCodingInfoStruct[0].Lat)
			Lon := fmt.Sprintf("%f", geoCodingInfoStruct[0].Lon)

			logger.Println("Lat: " + Lat + ", Lon: " + Lon)
			logger.Println("Name: " + geoCodingInfoStruct[0].Name)
			logger.Println("Country: " + geoCodingInfoStruct[0].Country)

			// Now that we have Lat and Lon, let's query the weather
			units := "metric"
			if weatherAPIUnit == "F" {
				units = "imperial"
			}
			if hoursFromNow == 0 {
				url = "https://api.openweathermap.org/data/2.5/weather?lat=" + Lat + "&lon=" + Lon + "&units=" + units + "&appid=" + weatherAPIKey
			} else {
				url = "https://api.openweathermap.org/data/2.5/forecast?lat=" + Lat + "&lon=" + Lon + "&units=" + units + "&appid=" + weatherAPIKey
			}
			resp, err = http.Get(url)
			if err != nil {
				panic(err)
			}
			defer resp.Body.Close()
			body, _ = io.ReadAll(resp.Body)
			weatherResponse := string(body)
			var openWeatherMapAPIResponse openWeatherMapAPIResponseStruct

			if hoursFromNow > 0 {
				// Forecast request: free API results are returned in 3 hours slots
				var openWeatherMapForecastAPIResponse openWeatherMapForecastAPIResponseStruct
				err = json.Unmarshal([]byte(weatherResponse), &openWeatherMapForecastAPIResponse)
				openWeatherMapAPIResponse = openWeatherMapForecastAPIResponse.List[hoursFromNow/3]
			} else {
				// Current weather request
				err = json.Unmarshal([]byte(weatherResponse), &openWeatherMapAPIResponse)
			}

			if err != nil {
				panic(err)
			}

			conditionCode := openWeatherMapAPIResponse.Weather[0].Id
			logger.Println(conditionCode)

			if conditionCode < 300 {
				// Thunderstorm
				condition = "Thunderstorms"
			} else if conditionCode < 400 {
				// Drizzle
				condition = "Rain"
			} else if conditionCode < 600 {
				// Rain
				condition = "Rain"
			} else if conditionCode < 700 {
				// Snow
				condition = "Snow"
			} else if conditionCode < 800 {
				// Athmosphere
				if openWeatherMapAPIResponse.Weather[0].Main == "Mist" ||
					openWeatherMapAPIResponse.Weather[0].Main == "Fog" {
					condition = "Rain"
				} else {
					condition = "Windy"
				}
			} else if conditionCode == 800 {
				// Clear
				if openWeatherMapAPIResponse.DT < openWeatherMapAPIResponse.Sys.Sunset {
					condition = "Sunny"
				} else {
					condition = "Stars"
				}
			} else if conditionCode < 900 {
				// Cloud
				condition = "Cloudy"
			} else {
				condition = openWeatherMapAPIResponse.Weather[0].Main
			}

			is_forecast = "false"
			t := time.Unix(int64(openWeatherMapAPIResponse.DT), 0)
			local_datetime = t.Format(time.RFC850)
			logger.Println(local_datetime)
			speakable_location_string = openWeatherMapAPIResponse.Name
			temperature = fmt.Sprintf("%f", math.Round(openWeatherMapAPIResponse.Main.Temp))
			if weatherAPIUnit == "C" {
				temperature_unit = "C"
			} else {
				temperature_unit = "F"
			}
			// *** OPEN-METEO (no API key required) ***
		} else if weatherAPIProvider == "open-meteo" {
			degradeWeather := func() (string, string, string, string, string, string) {
				return "Snow", "false", "test", location, "120", "C"
			}
			geoUrl := "https://geocoding-api.open-meteo.com/v1/search?name=" + url.QueryEscape(location) + "&count=1"
			geoResp, err := http.Get(geoUrl)
			if err != nil {
				logger.Println("Open-Meteo geocoding error: " + err.Error())
				return degradeWeather()
			}
			geoBody, _ := io.ReadAll(geoResp.Body)
			geoResp.Body.Close()
			var geoInfo openMeteoGeoStruct
			if err := json.Unmarshal(geoBody, &geoInfo); err != nil || len(geoInfo.Results) == 0 {
				logger.Println("Open-Meteo geocoding returned no results for: " + location)
				return degradeWeather()
			}
			lat := strconv.FormatFloat(geoInfo.Results[0].Latitude, 'f', -1, 64)
			lon := strconv.FormatFloat(geoInfo.Results[0].Longitude, 'f', -1, 64)
			unit := "fahrenheit"
			if weatherAPIUnit == "C" {
				unit = "celsius"
			}
			forecastUrl := "https://api.open-meteo.com/v1/forecast?latitude=" + lat + "&longitude=" + lon +
				"&current=temperature_2m,weather_code&hourly=temperature_2m,weather_code" +
				"&temperature_unit=" + unit + "&timezone=auto&forecast_days=2"
			forecastResp, err := http.Get(forecastUrl)
			if err != nil {
				logger.Println("Open-Meteo forecast error: " + err.Error())
				return degradeWeather()
			}
			forecastBody, _ := io.ReadAll(forecastResp.Body)
			forecastResp.Body.Close()
			var forecast openMeteoForecastStruct
			if err := json.Unmarshal(forecastBody, &forecast); err != nil {
				logger.Println("Open-Meteo forecast decode error: " + err.Error())
				return degradeWeather()
			}
			var temp float64
			var code int
			var timeStr string
			if hoursFromNow == 0 {
				temp = forecast.Current.Temperature
				code = forecast.Current.WeatherCode
				timeStr = forecast.Current.Time
			} else {
				// find the hourly entry matching now + hoursFromNow, clamped to the last available hour
				want := time.Now().Add(time.Hour * time.Duration(hoursFromNow)).Format("2006-01-02T15")
				idx := -1
				for i, t := range forecast.Hourly.Time {
					if len(t) >= 13 && t[:13] == want {
						idx = i
						break
					}
				}
				if idx == -1 {
					idx = len(forecast.Hourly.Time) - 1
				}
				if idx >= 0 && idx < len(forecast.Hourly.Temperature) && idx < len(forecast.Hourly.WeatherCode) {
					temp = forecast.Hourly.Temperature[idx]
					code = forecast.Hourly.WeatherCode[idx]
					timeStr = forecast.Hourly.Time[idx]
				} else {
					logger.Println("Open-Meteo returned no hourly data")
					return degradeWeather()
				}
			}
			localHour := 12
			if len(timeStr) >= 13 {
				if h, err := strconv.Atoi(timeStr[11:13]); err == nil {
					localHour = h
				}
			}
			condition = openMeteoCondition(code, localHour)
			is_forecast = "false"
			if len(timeStr) >= 16 {
				timeStr = timeStr[:16]
			}
			local_datetime = timeStr
			speakable_location_string = geoInfo.Results[0].Name
			temperature = strconv.Itoa(int(math.Round(temp)))
			if weatherAPIUnit == "C" {
				temperature_unit = "C"
			} else {
				temperature_unit = "F"
			}
		}
	} else {
		condition = "Snow"
		is_forecast = "false"
		local_datetime = "test"              // preferably local time in UTC ISO 8601 format ("2022-06-15 12:21:22.123")
		speakable_location_string = location // preferably the processed location
		temperature = "120"
		temperature_unit = "C"
	}
	return condition, is_forecast, local_datetime, speakable_location_string, temperature, temperature_unit
}

// Maps WMO weather codes (Open-Meteo) to the condition vocabulary used elsewhere in wire-pod
func openMeteoCondition(code int, localHour int) string {
	switch {
	case code == 0:
		if localHour >= 6 && localHour < 18 {
			return "Sunny"
		}
		return "Stars"
	case code >= 1 && code <= 3:
		return "Cloudy"
	case code == 45 || code == 48:
		return "Rain"
	case (code >= 51 && code <= 67) || (code >= 80 && code <= 82):
		return "Rain"
	case (code >= 71 && code <= 77) || code == 85 || code == 86:
		return "Snow"
	case code >= 95 && code <= 99:
		return "Thunderstorms"
	default:
		return "Cloudy"
	}
}

func weatherParser(speechText string, botLocation string, botUnits string) (string, string, string, string, string, string) {
	var specificLocation bool
	var apiLocation string
	var speechLocation string
	var hoursFromNow int
	if strings.Contains(speechText, lcztn.GetText(lcztn.STR_WEATHER_IN)) {
		splitPhrase := strings.SplitAfter(removeEndPunctuation(speechText), lcztn.GetText(lcztn.STR_WEATHER_IN))
		speechLocation = strings.TrimSpace(splitPhrase[1])
		if os.Getenv("STT_SERVICE") != "whisper.cpp" {
			if len(splitPhrase) == 3 {
				speechLocation = speechLocation + " " + strings.TrimSpace(splitPhrase[2])
			} else if len(splitPhrase) == 4 {
				speechLocation = speechLocation + " " + strings.TrimSpace(splitPhrase[2]) + " " + strings.TrimSpace(splitPhrase[3])
			} else if len(splitPhrase) > 4 {
				speechLocation = speechLocation + " " + strings.TrimSpace(splitPhrase[2]) + " " + strings.TrimSpace(splitPhrase[3])
			}
			splitLocation := strings.Split(speechLocation, " ")
			if len(splitLocation) == 2 {
				speechLocation = splitLocation[0] + ", " + splitLocation[1]
			} else if len(splitLocation) == 3 {
				speechLocation = splitLocation[0] + " " + splitLocation[1] + ", " + splitLocation[2]
			}
		}
		logger.Println("Location parsed from speech: " + "`" + speechLocation + "`")
		specificLocation = true
	} else {
		logger.Println("No location parsed from speech")
		specificLocation = false
	}
	hoursFromNow = 0
	hours, _, _ := time.Now().Clock()
	if strings.Contains(speechText, lcztn.GetText(lcztn.STR_WEATHER_THIS_AFTERNOON)) {
		if hours < 14 {
			hoursFromNow = 14 - hours
		}
	} else if strings.Contains(speechText, lcztn.GetText(lcztn.STR_WEATHER_TONIGHT)) {
		if hours < 20 {
			hoursFromNow = 20 - hours
		}
	} else if strings.Contains(speechText, lcztn.GetText(lcztn.STR_WEATHER_THE_DAY_AFTER_TOMORROW)) {
		hoursFromNow = 24 - hours + 24 + 9
	} else if strings.Contains(speechText, lcztn.GetText(lcztn.STR_WEATHER_FORECAST)) ||
		strings.Contains(speechText, lcztn.GetText(lcztn.STR_WEATHER_TOMORROW)) {
		hoursFromNow = 24 - hours + 9
	}
	logger.Println("Looking for forecast " + strconv.Itoa(hoursFromNow) + " hours from now...")

	if specificLocation {
		apiLocation = speechLocation
	} else {
		apiLocation = botLocation
	}
	// call to weather API
	condition, is_forecast, local_datetime, speakable_location_string, temperature, temperature_unit := getWeather(apiLocation, botUnits, hoursFromNow)
	return condition, is_forecast, local_datetime, speakable_location_string, temperature, temperature_unit
}

// summarizeWeather adapts the weather pipeline for the assistant package's
// good-morning routine (assigned to assistant.WeatherFn in LoadPlugins).
// Returns a short spoken summary and a trailing detail, or "","" on failure.
// units is the robot's preferred temperature unit ("F"/"C", possibly empty).
func summarizeWeather(location string, units string) (wx, detail string) {
	defer func() {
		// getWeather panics on HTTP errors; never let that kill the routine
		if r := recover(); r != nil {
			logger.Println("Assistant: weather summary failed:", r)
			wx, detail = "", ""
		}
	}()
	if !vars.Config().Weather.Enable {
		return "", ""
	}
	condition, _, localDatetime, speakableLocation, temperature, temperatureUnit := weatherParser("what's the weather", location, units)
	if localDatetime == "test" || condition == "" || temperature == "" {
		return "", ""
	}
	// Always name the unit: a bare "42 degrees" is ambiguous, and the pod
	// config defaults to Fahrenheit even on Celsius-configured robots.
	unitWord := ""
	switch temperatureUnit {
	case "F":
		unitWord = " Fahrenheit"
	case "C":
		unitWord = " Celsius"
	}
	wx = fmt.Sprintf("It's %s and %s degrees%s", condition, temperature, unitWord)
	if speakableLocation != "" && !strings.EqualFold(speakableLocation, location) {
		detail = "outside in " + speakableLocation
	} else {
		detail = "outside"
	}
	return wx, detail
}
