package scoreboard_test

import (
	stdlibhtml "html"
	"regexp"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	. "github.com/onsi/disco/scoreboard"
	"github.com/onsi/disco/weather"
)

var _ = Describe("Calendar", func() {
	const pickerURL = "https://example.com/pick"
	var email Email
	var sunny weather.Forecast

	readable := func(html string) string {
		text := regexp.MustCompile(`<[^>]*>`).ReplaceAllString(html, " ")
		return strings.Join(strings.Fields(stdlibhtml.UnescapeString(text)), " ")
	}
	slotLinks := func(html string) []string {
		return regexp.MustCompile(`(?s)<td width="25%"[^>]*><a href="`+pickerURL+`" .*?</a></td>`).FindAllString(html, -1)
	}

	BeforeEach(func() {
		sunny = weather.Forecast{StartTime: time.Now(), Temperature: 52, TemperatureUnit: "F", ProbabilityOfPrecipitation: 10, WindSpeed: "8 mph", ShortForecast: "Sunny", ShortForecastEmoji: "☀️"}
		email = Email{
			Tone:     Asking,
			Emoji:    "🥗",
			Headline: "Lunch frisbee?",
			Date:     "Week of 1/4",
			GIF:      GIF{URL: "https://media.example.com/turkey.gif", Alt: "a turkey"},
			Message:  "Come play",
			SignUp:   &SignUp{Primary: Link{Label: "Pick my times", URL: pickerURL}},
			Calendar: &Calendar{
				Caption: "Who can make it so far",
				URL:     pickerURL,
				Days: []Day{
					{Label: "Tuesday 1/5", Slots: []Slot{
						{Time: "10AM", Players: []string{"Eric"}, Forecast: sunny},
						{Time: "11AM", Players: []string{"Onsi", "Jane", "Josh"}, Forecast: sunny},
						{Time: "12PM", Forecast: sunny},
						{Time: "1PM"},
					}},
					{Label: "Wednesday 1/6", Slots: []Slot{{Time: "10AM"}, {Time: "11AM"}, {Time: "12PM"}, {Time: "1PM"}}},
				},
			},
			Where: &JamesBiblePark,
			Bring: []Shirt{RedShirt, BlueShirt},
		}
	})

	It("comes after the message, between two sign-up buttons, and before the tiles", func() {
		Ω(email.Text()).Should(Equal(`🥗 Lunch frisbee?
Week of 1/4

[a turkey]

Come play

- Pick my times (https://example.com/pick)

Who can make it so far

Tuesday 1/5
10AM: 1 player - ☀️ 52º - Eric
11AM: 3 players - ☀️ 52º - Onsi, Jane, Josh
12PM: 0 players - ☀️ 52º
1PM: 0 players

Wednesday 1/6
10AM: 0 players
11AM: 0 players
12PM: 0 players
1PM: 0 players

- Pick my times (https://example.com/pick)

Where: James Bible Park (https://maps.app.goo.gl/P1vm2nkZdYLGZbxb9)
Bring: Red shirt, Blue shirt

Disco 🪩
sedenverultimate.net (https://www.sedenverultimate.net)`))
		Ω(readable(email.HTML())).Should(Equal("🥗 Lunch frisbee? Week of 1/4 Come play Pick my times Who can make it so far" +
			" Tuesday 1/5 10AM 1 ☀️ 52º Eric 11AM 3 ☀️ 52º Onsi Jane Josh 12PM 0 ☀️ 52º 1PM 0" +
			" Wednesday 1/6 10AM 0 11AM 0 12PM 0 1PM 0" +
			" Pick my times 📍 WHERE James Bible Park Tap for the map 🎒 BRING Red shirt Blue shirt" +
			" Disco 🪩 · sedenverultimate.net"))
	})

	It("links every slot to the picker", func() {
		Ω(slotLinks(email.HTML())).Should(HaveLen(8))
	})

	DescribeTable("shading a slot by its number of players",
		func(count int, background string) {
			email.Calendar.Days = []Day{{Label: "Tuesday 1/5", Slots: []Slot{{Time: "10AM", Players: make([]string, count)}}}}
			Ω(email.HTML()).Should(ContainSubstring(`<td width="25%" align="center" valign="top" bgcolor="` + background + `" style="background:` + background + ";"))
		},
		Entry(nil, 0, "#f0f2f1"),
		Entry(nil, 1, "#e3f4ea"),
		Entry(nil, 2, "#e3f4ea"),
		Entry(nil, 3, "#a9dfc2"),
		Entry(nil, 4, "#a9dfc2"),
		Entry(nil, 5, "#2dad6c"),
		Entry(nil, 12, "#2dad6c"),
	)

	It("has no trace of the weather in a slot with no forecast", func() {
		slots := slotLinks(email.HTML())
		Ω(slots[2]).Should(ContainSubstring("52º"))
		Ω(readable(slots[3])).Should(Equal("1PM 0"))
	})

	It("escapes every value", func() {
		const evil = `<b onclick="x">&`
		sunny.ShortForecastEmoji, sunny.WindSpeed, sunny.TemperatureUnit = evil, evil, evil
		email.Calendar = &Calendar{Caption: evil, URL: `"><i>`, Detailed: true, Days: []Day{{Label: evil, Slots: []Slot{{Time: evil, Players: []string{evil, evil}, Forecast: sunny}}}}}
		Ω(email.HTML()).ShouldNot(ContainSubstring("<b onclick"))
		Ω(email.HTML()).ShouldNot(ContainSubstring("<i>"))
		Ω(strings.Count(email.HTML(), "&lt;b onclick=&#34;x&#34;&gt;&amp;")).Should(Equal(8))
	})

	It("holds up in mail clients", func() {
		html := email.HTML()
		Ω(html).ShouldNot(ContainSubstring("ZgotmplZ"))
		Ω(html).Should(ContainSubstring("table-layout:fixed"))
		for _, cell := range regexp.MustCompile(`<td[^>]*style="[^"]*background:(#\w+)[^>]*>`).FindAllStringSubmatch(html, -1) {
			Ω(cell[0]).Should(ContainSubstring(`bgcolor="` + cell[1] + `"`))
		}
		for _, link := range regexp.MustCompile(`<a [^>]*>`).FindAllString(html, -1) {
			Ω(link).Should(MatchRegexp(`[";]color:#`))
		}
	})

	It("can stand on its own, with more of the weather", func() {
		email.Calendar.Detailed = true
		body := email.Calendar.Body()
		Ω(readable(body.HTML)).Should(HavePrefix("Who can make it so far Tuesday 1/5 10AM 1 ☀️ 52ºF 💧10% 💨8 mph Eric 11AM 3"))
		Ω(slotLinks(body.HTML)).Should(HaveLen(8))
		Ω(body.Text).Should(HavePrefix("Who can make it so far\n\nTuesday 1/5\n10AM: 1 player - ☀️ 52ºF 💧10% 💨8 mph - Eric\n"))
	})
})

var _ = Describe("The join button", func() {
	It("comes last, after the players", func() {
		email := Email{Headline: "GAME ON!", Players: &Players{SignedUp: []Player{{"Onsi", 1}}}, Join: &Link{Label: "Join us", URL: "https://example.com/pick"}, Footer: "Bye"}
		Ω(email.Text()).Should(ContainSubstring("1 player\nOnsi\n\n- Join us (https://example.com/pick)\n\nBye"))
		Ω(email.HTML()).Should(MatchRegexp(`(?s)Onsi.*<a href="https://example.com/pick" [^>]*>Join us</a>.*Bye`))
		email.Join = nil
		Ω(email.Text()).ShouldNot(ContainSubstring("Join us"))
		Ω(email.HTML()).ShouldNot(ContainSubstring("Join us"))
	})
})
