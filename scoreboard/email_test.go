package scoreboard_test

import (
	stdlibhtml "html"
	"regexp"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/onsi/disco/mail"
	. "github.com/onsi/disco/scoreboard"
	"github.com/onsi/disco/weather"
)

var _ = Describe("Email", func() {
	var email Email

	readable := func() string {
		text := regexp.MustCompile(`<[^>]*>`).ReplaceAllString(email.HTML(), " ")
		return strings.Join(strings.Fields(stdlibhtml.UnescapeString(text)), " ")
	}
	both := func(matcher OmegaMatcher) {
		GinkgoHelper()
		Ω(readable()).Should(matcher)
		Ω(strings.Join(strings.Fields(email.Text()), " ")).Should(matcher)
	}

	bothWithAlt := func(matcher OmegaMatcher) {
		GinkgoHelper()
		withAlt := regexp.MustCompile(`<img [^>]*alt="([^"]*)"[^>]*>`).ReplaceAllString(email.HTML(), "$1")
		Ω(strings.Join(strings.Fields(stdlibhtml.UnescapeString(regexp.MustCompile(`<[^>]*>`).ReplaceAllString(withAlt, " "))), " ")).Should(matcher)
		Ω(strings.Join(strings.Fields(email.Text()), " ")).Should(matcher)
	}

	BeforeEach(func() {
		start := time.Date(2026, time.December, 26, 10, 30, 0, 0, time.UTC)
		email = Email{
			Tone:     Asking,
			Emoji:    "🥏",
			Headline: "Who’s in?",
			Tagline:  "We need 3 more players",
			Date:     "Saturday 12/26",
			Time:     "10:30am",
			Forecast: &weather.Forecast{
				StartTime: start, EndTime: start.Add(time.Hour),
				Temperature: 52, TemperatureUnit: "F", ProbabilityOfPrecipitation: 10, WindSpeed: "8 mph",
				ShortForecast: "Mostly Sunny", ShortForecastEmoji: "🌤️",
			},
			Message: "Come **play**",
			Lede:    "It’ll be fun",
			Where:   &Link{Label: "James Bible Park", URL: "https://example.com/map"},
			Bring:   []Shirt{RedShirt, BlueShirt},
			SignUp: &SignUp{
				Primary:  Link{Label: "I’m in!", URL: "https://example.com/p?in=1"},
				More:     []Link{{Label: "Me +1", URL: "https://example.com/p?in=2"}, {Label: "More…", URL: "https://example.com/p"}},
				ReplyURL: "mailto:disco@example.com?subject=Re%3A%20Game&body=in",
			},
			Players:    &Players{SignedUp: []Player{{Name: "Onsi", Count: 1}, {Name: "Jane", Count: 2}, {Name: "Sam", Count: 1}}},
			Postscript: "Let us know ASAP!",
			Footer:     "We also play at lunch.",
		}
	})

	It("reads the same in plain text, in the same order", func() {
		Ω(email.Text()).Should(Equal(`🥏 Who’s in?
We need 3 more players
Saturday 12/26 at 10:30am

Weather Forecast: 🌤️ Mostly Sunny: 😎 52ºF | 💧 10% | 💨 8 mph

Come play

It’ll be fun

Where: James Bible Park (https://example.com/map)
Bring: Red shirt, Blue shirt

- I’m in! (https://example.com/p?in=1)
- Me +1 (https://example.com/p?in=2)
- More… (https://example.com/p)

Or just reply “in” to this email.

4 players
Onsi, Jane (2) and Sam

Let us know ASAP!

We also play at lunch.
Disco 🪩
sedenverultimate.net (https://www.sedenverultimate.net)`))
		Ω(readable()).Should(Equal("🥏 Who’s in? We need 3 more players Saturday 12/26 10:30am" +
			" 🌤️ Mostly Sunny 😎 52º 💧 10% 💨 8 mph Come play It’ll be fun" +
			" 📍 WHERE James Bible Park Tap for the map 🎒 BRING Red shirt Blue shirt" +
			" I’m in! Me +1 More… Or just reply “in” to this email." +
			" 4 players Onsi, Jane (2) and Sam Let us know ASAP!" +
			" We also play at lunch. Disco 🪩 · sedenverultimate.net"))
	})

	It("is just the header and the footer when everything optional is left out", func() {
		email = Email{Tone: NoGame, Emoji: "😕", Headline: "No game", Date: "Saturday 12/26"}
		Ω(email.Text()).Should(Equal("😕 No game\nSaturday 12/26\n\nDisco 🪩\nsedenverultimate.net (https://www.sedenverultimate.net)"))
		Ω(readable()).Should(Equal("😕 No game Saturday 12/26 Disco 🪩 · sedenverultimate.net"))
	})

	DescribeTable("each optional part is there, and is gone without leaving a trace",
		func(part string, remove func()) {
			email.GIF = GIF{URL: "https://media.example.com/turkey.gif", Alt: "a turkey"}
			bothWithAlt(ContainSubstring(part))
			remove()
			bothWithAlt(Not(ContainSubstring(part)))
		},
		Entry("the tagline", "We need 3 more players", func() { email.Tagline = "" }),
		Entry("the time", "10:30am", func() { email.Time = "" }),
		Entry("the forecast", "Mostly Sunny", func() { email.Forecast = nil }),
		Entry("the GIF", "a turkey", func() { email.GIF = GIF{} }),
		Entry("the message", "Come play", func() { email.Message = "" }),
		Entry("the lede", "It’ll be fun", func() { email.Lede = "" }),
		Entry("the place", "James Bible Park", func() { email.Where = nil }),
		Entry("the shirts", "Red shirt", func() { email.Bring = nil }),
		Entry("the sign-up", "I’m in!", func() { email.SignUp = nil }),
		Entry("the reply link", "Or just reply “in”", func() { email.SignUp.ReplyURL = "" }),
		Entry("the other sign-up buttons", "Me +1", func() { email.SignUp.More = nil }),
		Entry("the players", "4 players", func() { email.Players = nil }),
		Entry("the postscript", "ASAP", func() { email.Postscript = "" }),
		Entry("the footer's line", "at lunch", func() { email.Footer = "" }),
	)

	It("says so when there's no forecast yet", func() {
		email.Forecast = &weather.Forecast{}
		both(ContainSubstring("The weather forecast isn’t available yet"))
		both(Not(ContainSubstring("💨")))
	})

	It("shouts a new start time", func() {
		both(Not(ContainSubstring("NEW START TIME")))
		email.TimeChange = "We play at 10:30am until spring, not 10:00am"
		both(MatchRegexp(`Saturday 12/26 ⏰ NEW START TIME.*10:30am.*We play at 10:30am until spring, not 10:00am`))
	})

	DescribeTable("the players",
		func(players Players, expected string) {
			email.Players = &players
			both(ContainSubstring(expected + " Let us know"))
		},
		Entry("nobody", Players{Celebrate: true}, "No one’s signed up yet"),
		Entry("one", Players{SignedUp: []Player{{"Onsi", 1}}}, "1 player Onsi"),
		Entry("two", Players{SignedUp: []Player{{"Onsi", 1}, {"Jane", 3}}}, "4 players Onsi and Jane (3)"),
		Entry("enough", Players{SignedUp: []Player{{"Onsi", 8}}, Celebrate: true}, "8 players 🎉 Onsi (8)"),
	)

	It("escapes every value", func() {
		const evil = `<img src=x onerror="alert(1)">&copy;`
		email.Emoji, email.Headline, email.Tagline, email.Date = evil, evil, evil, evil
		email.Time, email.TimeChange, email.Lede, email.Postscript, email.Footer = evil, evil, evil, evil, evil
		email.Forecast.ShortForecast, email.Forecast.ShortForecastEmoji, email.Forecast.WindSpeed = evil, evil, evil
		email.Where = &Link{Label: evil, URL: `https://example.com/"><i>`}
		email.Bring = []Shirt{{Name: evil, Color: "red;} <i>", Outline: `"><i>`}}
		email.SignUp.Primary = Link{Label: evil, URL: "javascript:alert(1)"}
		email.SignUp.More = []Link{{Label: evil, URL: `"><i>`}}
		email.Players.SignedUp = []Player{{Name: evil, Count: 2}}

		html := email.HTML()
		Ω(html).ShouldNot(ContainSubstring("<img"))
		Ω(html).ShouldNot(ContainSubstring(`"><i>`))
		Ω(html).ShouldNot(ContainSubstring("javascript:"))
		Ω(html).ShouldNot(ContainSubstring("©"))
		Ω(strings.Count(html, "&lt;img src=x onerror=&#34;alert(1)&#34;&gt;&amp;copy;")).Should(Equal(17))
		Ω(email.Text()).Should(ContainSubstring(evil + " (2)"))
	})

	Describe("the message", func() {
		It("is markdown, with its styles inline", func() {
			email.Message = "Come **play** on 1/2\n\n[a link](https://example.com/x)\n\n- one"
			Ω(email.HTML()).Should(ContainSubstring(`Come <strong>play</strong> on 1/2</p>`))
			Ω(email.HTML()).Should(ContainSubstring(`<a href="https://example.com/x" target="_blank" style="color:#1c7a49">a link</a>`))
			Ω(email.HTML()).Should(MatchRegexp(`<li style="[^"]+">one</li>`))
			Ω(email.HTML()).ShouldNot(ContainSubstring("<p>"))
			Ω(email.Text()).Should(ContainSubstring("Come play on 1/2\n\na link (https://example.com/x)\n\n- one"))
		})

		It("can't break out of its part of the design", func() {
			email.Message = "<div><b>unclosed\n\n</td></tr></table>after"
			Ω(email.HTML()).ShouldNot(ContainSubstring("</td></tr></table>after"))
			Ω(strings.Count(email.HTML(), "<div")).Should(Equal(strings.Count(email.HTML(), "</div>")))
			Ω(strings.Count(email.HTML(), "<table")).Should(Equal(strings.Count(email.HTML(), "</table>")))
		})
	})

	Describe("the GIF", func() {
		BeforeEach(func() {
			email.GIF = GIF{URL: "https://media.example.com/turkey.gif?a=1&b=2", Alt: "a turkey dancing", Width: 480, Height: 270}
		})

		It("fills the top of the white area, above the message, at a width every mail client understands", func() {
			Ω(email.HTML()).Should(ContainSubstring(`<div style="padding-bottom:16px"><img src="https://media.example.com/turkey.gif?a=1&amp;b=2" alt="a turkey dancing" width="484" style="display:block;width:100%;max-width:484px;height:auto;border-radius:12px"></div>` + "\n<div"))
			Ω(email.HTML()).Should(MatchRegexp(`(?s)padding:18px 18px 2px;[^>]*>\s*<div [^>]*><img .*Come <strong>play</strong>.*James Bible Park`))
		})

		It("is one line of plain text with no address in it", func() {
			Ω(email.Text()).Should(ContainSubstring("8 mph\n\n[a turkey dancing]\n\nCome play\n\n"))
			Ω(email.Text()).ShouldNot(ContainSubstring("media.example.com"))
		})

		It("says what it is when it has no description", func() {
			email.GIF.Alt = ""
			Ω(email.HTML()).Should(ContainSubstring(`alt="Animated GIF"`))
			Ω(email.Text()).Should(ContainSubstring("\n[Animated GIF]\n"))
		})

		It("stands without a message", func() {
			email.Message = ""
			Ω(email.HTML()).Should(MatchRegexp(`<img [^>]*></div>\n<div [^>]*text-align:center;padding-bottom:16px">It’ll be fun`))
			Ω(email.Text()).Should(ContainSubstring("[a turkey dancing]\n\nIt’ll be fun"))
		})

		It("escapes its fields, and won't run a script", func() {
			email.GIF = GIF{URL: `https://x.com/"><i>`, Alt: `"><i>`}
			Ω(email.HTML()).ShouldNot(ContainSubstring("<i>"))
			email.GIF = GIF{URL: "javascript:alert(1)"}
			Ω(email.HTML()).ShouldNot(ContainSubstring("javascript:"))
		})
	})

	DescribeTable("holding up in mail clients",
		func(tone Tone, background string) {
			email.Tone = tone
			html := email.HTML()
			Ω(html).Should(ContainSubstring(`bgcolor="` + background + `" style="background:` + background))
			Ω(html).ShouldNot(MatchRegexp(`(?i)<(html|head|body|style|script|img)\b|\bclass=|background:#fff(fff)?\b|ZgotmplZ`))
			Ω(html).Should(ContainSubstring("max-width:520px"))
			for _, cell := range regexp.MustCompile(`<td[^>]*style="[^"]*background:(#\w+)[^>]*>`).FindAllStringSubmatch(html, -1) {
				Ω(cell[0]).Should(ContainSubstring(`bgcolor="` + cell[1] + `"`))
			}
			for _, link := range regexp.MustCompile(`<a [^>]*>`).FindAllString(html, -1) {
				Ω(link).Should(MatchRegexp(`[";]color:#`))
			}
		},
		Entry("asking is yellow", Asking, "#f5c542"),
		Entry("game on is green", GameOn, "#2dad6c"),
		Entry("no game is red", NoGame, "#c73e1d"),
	)

	Describe("replying to it", func() {
		quote := func(text string) string {
			return "> " + strings.ReplaceAll(text, "\n", "\n> ")
		}

		It("leaves only the reply, when the reply has plain text", func() {
			for _, reply := range []string{
				"Can't make it\n\nOn Sat, Dec 19, 2026 at 6:00 AM Saturday Disco <saturday-disco@sedenverultimate.net> wrote:\n" + quote(email.Text()),
				"Can't make it\n\nOn Sat, Dec 19, 2026, 6:00 AM Saturday Disco <\nsaturday-disco@sedenverultimate.net> wrote:\n" + quote(email.Text()),
				"Can't make it\n\n    On Saturday, December 19, 2026 at 06:00:12 AM MST, Saturday Disco <saturday-disco@sedenverultimate.net> wrote:  \n" + email.Text(),
				"Can't make it\n\n________________________________\nFrom: Saturday Disco <saturday-disco@sedenverultimate.net>\nSent: Saturday\n\n" + email.Text(),
			} {
				Ω(strings.TrimSpace(mail.ExtractTopMostPortion(reply))).Should(Equal("Can't make it"))
			}
		})

		It("leaves only the reply, when the reply is just HTML", func() {
			for _, reply := range []string{
				`<div dir="auto">Can't make it</div><br><div class="gmail_quote"><div dir="ltr" class="gmail_attr">On Sat, Dec 19, 2026, 6:00 AM Saturday Disco &lt;<a href="mailto:d@example.com">d@example.com</a>&gt; wrote:<br></div><blockquote class="gmail_quote">` + email.HTML() + `</blockquote></div>`,
				`<div>Can't make it</div><div><br><blockquote type="cite">On Dec 19, 2026, at 6:00 AM, Saturday Disco &lt;d@example.com&gt; wrote:<br><br></blockquote></div><blockquote type="cite"><div>` + email.HTML() + `</div></blockquote>`,
				`<div>Can't make it</div><hr><div id="divRplyFwdMsg"><i>From:</b> Saturday Disco &lt;d@example.com&gt;<br><b>Sent:</b> Saturday</div><div>` + email.HTML() + `</div>`,
			} {
				Ω(strings.TrimSpace(mail.ExtractTopMostPortionFromHTML(reply))).Should(Equal("Can't make it"))
			}
		})
	})
})
