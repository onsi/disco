package scoreboard

import (
	"fmt"
	"strings"

	"github.com/onsi/disco/mail"
	"github.com/onsi/disco/weather"
)

// Calendar shows who can make each of the week's slots; every slot links to URL.
type Calendar struct {
	Caption string
	URL     string
	// Detailed adds the chance of rain and the wind to every slot.
	Detailed bool
	Days     []Day
}

type Day struct {
	Label string
	Slots []Slot
}

// Slot leaves out the weather when its Forecast is zero.
type Slot struct {
	Time     string
	Players  []string
	Forecast weather.Forecast
}

type shade struct {
	Background, Text string
}

func (s Slot) Count() int {
	return len(s.Players)
}

func (s Slot) Shade() shade {
	switch count := s.Count(); {
	case count >= 5:
		return shade{Background: "#2dad6c", Text: "#ffffff"}
	case count >= 3:
		return shade{Background: "#a9dfc2", Text: "#17633c"}
	case count >= 1:
		return shade{Background: "#e3f4ea", Text: "#17633c"}
	}
	return shade{Background: "#f0f2f1", Text: "#7a857f"}
}

func (c Calendar) WeatherLines(slot Slot) []string {
	forecast := slot.Forecast
	if forecast.IsZero() {
		return nil
	}
	temperature := strings.TrimSpace(fmt.Sprintf("%s %dº", forecast.ShortForecastEmoji, forecast.Temperature))
	if !c.Detailed {
		return []string{temperature}
	}
	return []string{
		temperature + forecast.TemperatureUnit,
		fmt.Sprintf("💧%d%%", forecast.ProbabilityOfPrecipitation),
		"💨" + forecast.WindSpeed,
	}
}

// Body is the calendar on its own, for an email that doesn't have the rest of the design.
func (c Calendar) Body() mail.Rendered {
	return mail.Rendered{Text: c.text(), HTML: render("calendar_alone", c)}
}

func (c Calendar) text() string {
	parts := []string{c.Caption}
	for _, day := range c.Days {
		lines := []string{day.Label}
		for _, slot := range day.Slots {
			lines = append(lines, slot.Time+": "+joinNonEmpty(" - ",
				playerCount(slot.Count()),
				strings.Join(c.WeatherLines(slot), " "),
				strings.Join(slot.Players, ", "),
			))
		}
		parts = append(parts, strings.Join(lines, "\n"))
	}
	return joinNonEmpty("\n\n", parts...)
}
