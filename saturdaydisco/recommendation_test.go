package saturdaydisco_test

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	. "github.com/onsi/disco/saturdaydisco"
	"github.com/onsi/disco/weather"
)

var _ = Describe("Recommend", func() {
	forecast := func(temperature int, unit string, wind string, precipitation int) weather.Forecast {
		return weather.Forecast{
			StartTime:                  time.Date(2023, time.September, 30, 10, 0, 0, 0, time.UTC),
			EndTime:                    time.Date(2023, time.September, 30, 11, 0, 0, 0, time.UTC),
			Temperature:                temperature,
			TemperatureUnit:            unit,
			WindSpeed:                  wind,
			ProbabilityOfPrecipitation: precipitation,
		}
	}

	DescribeTable("with a forecast",
		func(f weather.Forecast, recommended bool, expectedText string, expectedReasons ...string) {
			recommendation := Recommend(f)
			Ω(recommendation.HasForecast).Should(BeTrue())
			Ω(recommendation.Poll).Should(Equal(recommended))
			Ω(recommendation.Text).Should(Equal(expectedText))
			Ω(recommendation.Reasons).Should(Equal(append([]string{}, expectedReasons...)))
		},
		Entry("is fine when nothing trips", forecast(72, "F", "8 mph", 10), false, "Looks fine, no poll needed"),

		Entry("just over the temperature threshold", forecast(32, "F", "0 mph", 0), false, "Looks fine, no poll needed"),
		Entry("at the temperature threshold", forecast(31, "F", "0 mph", 0), true, "Consider a poll: 31°F", "31°F"),
		Entry("well under the temperature threshold", forecast(-5, "F", "0 mph", 0), true, "Consider a poll: -5°F", "-5°F"),

		Entry("just under the wind threshold", forecast(72, "F", "14 mph", 0), false, "Looks fine, no poll needed"),
		Entry("at the wind threshold", forecast(72, "F", "15 mph", 0), false, "Looks fine, no poll needed"),
		Entry("just over the wind threshold", forecast(72, "F", "16 mph", 0), true, "Consider a poll: wind 16 mph", "wind 16 mph"),
		Entry("a wind range uses the top of the range", forecast(72, "F", "10 to 20 mph", 0), true, "Consider a poll: wind 20 mph", "wind 20 mph"),
		Entry("a wind range whose top is at the threshold", forecast(72, "F", "5 to 15 mph", 0), false, "Looks fine, no poll needed"),
		Entry("a wind range that is entirely calm", forecast(72, "F", "5 to 10 mph", 0), false, "Looks fine, no poll needed"),
		Entry("wind text with no numbers", forecast(72, "F", "Calm", 0), false, "Looks fine, no poll needed"),
		Entry("empty wind text", forecast(72, "F", "", 0), false, "Looks fine, no poll needed"),
		Entry("wind text with gusts", forecast(72, "F", "10 mph gusting to 25 mph", 0), true, "Consider a poll: wind 25 mph", "wind 25 mph"),

		Entry("just under the precipitation threshold", forecast(72, "F", "0 mph", 49), false, "Looks fine, no poll needed"),
		Entry("at the precipitation threshold", forecast(72, "F", "0 mph", 50), true, "Consider a poll: 50% chance of precipitation", "50% chance of precipitation"),
		Entry("over the precipitation threshold", forecast(72, "F", "0 mph", 51), true, "Consider a poll: 51% chance of precipitation", "51% chance of precipitation"),

		Entry("names every trigger that tripped, in order", forecast(28, "F", "20 mph", 60), true,
			"Consider a poll: 28°F, wind 20 mph, 60% chance of precipitation", "28°F", "wind 20 mph", "60% chance of precipitation"),
		Entry("names only the triggers that tripped", forecast(28, "F", "5 mph", 60), true,
			"Consider a poll: 28°F, 60% chance of precipitation", "28°F", "60% chance of precipitation"),

		Entry("converts Celsius: just above freezing", forecast(1, "C", "0 mph", 0), false, "Looks fine, no poll needed"),
		Entry("converts Celsius: freezing is not under 32°F", forecast(0, "C", "0 mph", 0), false, "Looks fine, no poll needed"),
		Entry("converts Celsius: just below freezing", forecast(-1, "C", "0 mph", 0), true, "Consider a poll: -1°C", "-1°C"),
		Entry("does not mistake a warm Celsius reading for a cold Fahrenheit one", forecast(20, "C", "0 mph", 0), false, "Looks fine, no poll needed"),
	)

	It("says there is no forecast, and recommends nothing, for a zero forecast", func() {
		recommendation := Recommend(weather.Forecast{})
		Ω(recommendation.HasForecast).Should(BeFalse())
		Ω(recommendation.Poll).Should(BeFalse())
		Ω(recommendation.Reasons).Should(BeEmpty())
		Ω(recommendation.Text).Should(Equal("No forecast yet"))
	})

	It("says there is no forecast even when the zero forecast would otherwise trip every trigger", func() {
		recommendation := Recommend(weather.Forecast{Temperature: 0, TemperatureUnit: "F", WindSpeed: "30 mph", ProbabilityOfPrecipitation: 90})
		Ω(recommendation.HasForecast).Should(BeFalse())
		Ω(recommendation.Poll).Should(BeFalse())
		Ω(recommendation.Text).Should(Equal("No forecast yet"))
	})
})
