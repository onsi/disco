package saturdaydisco

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/onsi/disco/weather"
)

const (
	recommendBelowFahrenheit = 32
	recommendAboveMPH        = 15
	recommendAtPrecipitation = 50
)

type Recommendation struct {
	Poll        bool     `json:"poll"`
	HasForecast bool     `json:"hasForecast"`
	Reasons     []string `json:"reasons"`
	Text        string   `json:"text"`
}

var windNumberRegex = regexp.MustCompile(`\d+`)

func maxWindMPH(windSpeed string) (int, bool) {
	max, found := 0, false
	for _, match := range windNumberRegex.FindAllString(windSpeed, -1) {
		n, err := strconv.Atoi(match)
		if err == nil && (!found || n > max) {
			max, found = n, true
		}
	}
	return max, found
}

func Recommend(forecast weather.Forecast) Recommendation {
	if forecast.IsZero() {
		return Recommendation{Reasons: []string{}, Text: "No forecast yet"}
	}

	reasons := []string{}

	fahrenheit := float64(forecast.Temperature)
	if strings.EqualFold(forecast.TemperatureUnit, "C") {
		fahrenheit = fahrenheit*9/5 + 32
	}
	if fahrenheit < recommendBelowFahrenheit {
		reasons = append(reasons, fmt.Sprintf("%d°%s", forecast.Temperature, strings.ToUpper(forecast.TemperatureUnit)))
	}

	if wind, ok := maxWindMPH(forecast.WindSpeed); ok && wind > recommendAboveMPH {
		reasons = append(reasons, fmt.Sprintf("wind %d mph", wind))
	}

	if forecast.ProbabilityOfPrecipitation >= recommendAtPrecipitation {
		reasons = append(reasons, fmt.Sprintf("%d%% chance of precipitation", forecast.ProbabilityOfPrecipitation))
	}

	if len(reasons) == 0 {
		return Recommendation{HasForecast: true, Reasons: reasons, Text: "Looks fine, no poll needed"}
	}
	return Recommendation{
		Poll:        true,
		HasForecast: true,
		Reasons:     reasons,
		Text:        "Consider a poll: " + strings.Join(reasons, ", "),
	}
}
