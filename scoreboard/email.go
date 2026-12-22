// Package scoreboard is the design of the emails that go to a mailing list.
package scoreboard

import (
	"embed"
	"fmt"
	"html/template"
	"strings"

	"github.com/onsi/disco/mail"
	"github.com/onsi/disco/weather"
)

//go:embed email.html.tmpl
var templateFS embed.FS

var templates = template.Must(template.ParseFS(templateFS, "email.html.tmpl"))

type Tone int

const (
	Asking Tone = iota
	GameOn
	NoGame
)

type palette struct {
	Background, Text, Strip string
}

var palettes = map[Tone]palette{
	Asking: {Background: "#f5c542", Text: "#3a2c00", Strip: "#e0ad22"},
	GameOn: {Background: "#2dad6c", Text: "#ffffff", Strip: "#23905a"},
	NoGame: {Background: "#c73e1d", Text: "#ffffff", Strip: "#a93318"},
}

// Email leaves out every part whose field is zero.
type Email struct {
	Tone     Tone
	Emoji    string
	Headline string
	Tagline  string
	Date     string
	Time     string
	// TimeChange explains a new start time, and makes the time shout.
	TimeChange string
	// Forecast is nil to say nothing about the weather, and a zero Forecast to say there isn't one yet.
	Forecast *weather.Forecast
	GIF      GIF
	Message  mail.Markdown
	Lede     string
	Where    *Link
	Bring    []Shirt
	SignUp   *SignUp
	// Calendar comes before the place and the shirts, with the sign-up both above and below it.
	Calendar   *Calendar
	Players    *Players
	Join       *Link
	Postscript string
	Footer     string
}

type Link struct {
	Label string
	URL   string
}

type Shirt struct {
	Name    string
	Color   string
	Outline string
}

var (
	RedShirt   = Shirt{Name: "Red shirt", Color: "#c73e1d", Outline: "#c73e1d"}
	BlueShirt  = Shirt{Name: "Blue shirt", Color: "#2d6dad", Outline: "#2d6dad"}
	WhiteShirt = Shirt{Name: "White shirt", Color: "#fdfefd", Outline: "#999999"}
)

var JamesBiblePark = Link{Label: "James Bible Park", URL: "https://maps.app.goo.gl/P1vm2nkZdYLGZbxb9"}

type SignUp struct {
	Primary  Link
	More     []Link
	ReplyURL string
}

type Players struct {
	SignedUp  []Player
	Celebrate bool
}

type Player struct {
	Name  string
	Count int
}

type listedPlayer struct {
	Player
	Separator string
}

func (p Players) Total() string {
	total := 0
	for _, player := range p.SignedUp {
		total += player.Count
	}
	out := playerCount(total)
	if p.Celebrate {
		out += " 🎉"
	}
	return out
}

func playerCount(count int) string {
	if count == 1 {
		return "1 player"
	}
	return fmt.Sprintf("%d players", count)
}

func (p Players) NoOne() string {
	return "No one’s signed up yet"
}

func (p Players) Listed() []listedPlayer {
	out := make([]listedPlayer, len(p.SignedUp))
	for i, player := range p.SignedUp {
		out[i].Player = player
		switch len(p.SignedUp) - i {
		case 1:
		case 2:
			out[i].Separator = " and "
		default:
			out[i].Separator = ", "
		}
	}
	return out
}

func (e Email) NoForecast() string {
	return "The weather forecast isn’t available yet"
}

type weatherCell struct {
	Emoji, Text string
}

func (e Email) WeatherCells() []weatherCell {
	return []weatherCell{
		{e.Forecast.ShortForecastEmoji, e.Forecast.ShortForecast},
		{e.Forecast.TemperatureEmoji(), fmt.Sprintf("%dº", e.Forecast.Temperature)},
		{"💧", fmt.Sprintf("%d%%", e.Forecast.ProbabilityOfPrecipitation)},
		{"💨", e.Forecast.WindSpeed},
	}
}

func (e Email) Palette() palette {
	return palettes[e.Tone]
}

// Body is the email's HTML and plain text, for mail.Email's WithBody.
func (e Email) Body() mail.Rendered {
	return mail.Rendered{Text: e.Text(), HTML: e.HTML()}
}

// HTML is a fragment with every style inline: mail clients and Google Groups drop <head> and <style>.
func (e Email) HTML() string {
	return render("email", e)
}

func render(name string, data any) string {
	out := &strings.Builder{}
	if err := templates.ExecuteTemplate(out, name, data); err != nil {
		panic(err)
	}
	return out.String()
}

func (e Email) Text() string {
	return joinNonEmpty("\n\n",
		joinNonEmpty("\n", strings.TrimSpace(e.Emoji+" "+e.Headline), e.Tagline, e.whenText()),
		e.timeChangeText(),
		e.weatherText(),
		e.GIF.text(),
		e.messageText(),
		e.Lede,
		e.calendarText(),
		joinNonEmpty("\n", e.whereText(), e.bringText()),
		e.signUpBelowTilesText(),
		e.playersText(),
		e.joinText(),
		e.Postscript,
		joinNonEmpty("\n", e.Footer, "Disco 🪩", "sedenverultimate.net (https://www.sedenverultimate.net)"),
	)
}

func (e Email) whenText() string {
	if e.Time == "" || e.TimeChange != "" {
		return e.Date
	}
	return e.Date + " at " + e.Time
}

func (e Email) timeChangeText() string {
	if e.TimeChange == "" {
		return ""
	}
	return "⏰ NEW START TIME: " + e.Time + " ⏰\n" + e.TimeChange
}

func (e Email) weatherText() string {
	switch {
	case e.Forecast == nil:
		return ""
	case e.Forecast.IsZero():
		return e.NoForecast()
	}
	return "Weather Forecast: " + e.Forecast.String()
}

func (e Email) whereText() string {
	if e.Where == nil {
		return ""
	}
	return "Where: " + e.Where.text()
}

func (e Email) bringText() string {
	if len(e.Bring) == 0 {
		return ""
	}
	names := []string{}
	for _, shirt := range e.Bring {
		names = append(names, shirt.Name)
	}
	return "Bring: " + strings.Join(names, ", ")
}

func (e Email) calendarText() string {
	if e.Calendar == nil {
		return ""
	}
	return joinNonEmpty("\n\n", e.signUpText(), e.Calendar.text(), e.signUpText())
}

func (e Email) signUpBelowTilesText() string {
	if e.Calendar != nil {
		return ""
	}
	return e.signUpText()
}

func (e Email) joinText() string {
	if e.Join == nil {
		return ""
	}
	return "- " + e.Join.text()
}

func (e Email) signUpText() string {
	if e.SignUp == nil {
		return ""
	}
	lines := []string{"- " + e.SignUp.Primary.text()}
	for _, link := range e.SignUp.More {
		lines = append(lines, "- "+link.text())
	}
	out := strings.Join(lines, "\n")
	if e.SignUp.ReplyURL != "" {
		out += "\n\nOr just reply “in” to this email."
	}
	return out
}

func (e Email) playersText() string {
	if e.Players == nil {
		return ""
	}
	if len(e.Players.SignedUp) == 0 {
		return e.Players.NoOne()
	}
	out := &strings.Builder{}
	out.WriteString(e.Players.Total() + "\n")
	for _, player := range e.Players.Listed() {
		out.WriteString(player.Name)
		if player.Count > 1 {
			fmt.Fprintf(out, " (%d)", player.Count)
		}
		out.WriteString(player.Separator)
	}
	return out.String()
}

func (l Link) text() string {
	return l.Label + " (" + l.URL + ")"
}

func joinNonEmpty(separator string, parts ...string) string {
	kept := []string{}
	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, separator)
}
