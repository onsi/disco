package lunchtimedisco

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/onsi/disco/mail"
	"github.com/onsi/disco/weather"
	"github.com/onsi/say"
)

var GameKeys = []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M", "N", "O", "P"}
var ValidGameKeys = map[string]bool{}
var DT = map[string]time.Duration{
	"A": -4 * day,
	"B": -4*day + 1*time.Hour,
	"C": -4*day + 2*time.Hour,
	"D": -4*day + 3*time.Hour,

	"E": -3 * day,
	"F": -3*day + 1*time.Hour,
	"G": -3*day + 2*time.Hour,
	"H": -3*day + 3*time.Hour,

	"I": -2 * day,
	"J": -2*day + 1*time.Hour,
	"K": -2*day + 2*time.Hour,
	"L": -2*day + 3*time.Hour,

	"M": -1 * day,
	"N": -1*day + 1*time.Hour,
	"O": -1*day + 2*time.Hour,
	"P": -1*day + 3*time.Hour,
}

func init() {
	for _, key := range GameKeys {
		ValidGameKeys[key] = true
	}
}

func BuildGames(w io.Writer, T time.Time, participants LunchtimeParticipants, forecaster weather.ForecasterInt) Games {
	gameParticipants := map[string]mail.EmailAddresses{}
	for _, participant := range participants {
		for _, key := range participant.GameKeys {
			if _, ok := gameParticipants[key]; !ok {
				gameParticipants[key] = mail.EmailAddresses{}
			}
			gameParticipants[key] = append(gameParticipants[key], participant.Address)
		}
	}

	games := Games{}
	for _, key := range GameKeys {
		players := gameParticipants[key]
		if players == nil {
			players = mail.EmailAddresses{}
		}
		startTime := T.Add(DT[key])
		forecast, err := forecaster.ForecastFor(startTime)
		if err != nil {
			say.Fplni(w, 1, "{{red}}failed to get forecast for %s: %s{{/}}", startTime, err)
			forecast = weather.Forecast{}
		}
		games = append(games, Game{
			Key:       key,
			StartTime: T.Add(DT[key]),
			Forecast:  forecast,
			Players:   players,
		})
	}

	return games
}

type Game struct {
	Key       string
	Players   mail.EmailAddresses
	StartTime time.Time
	Forecast  weather.Forecast
}

func (g Game) IsZero() bool {
	return g.Key == ""
}

func (g Game) String() string {
	return fmt.Sprintf("%s - %d - %s - %s", g.Key, g.Count(), g.FullStartTime(), g.Forecast.String())
}

func (g Game) Count() int {
	return len(g.Players)
}

func (g Game) FullStartTime() string {
	return g.StartTime.Format("Monday 1/2 at 3:04pm")
}

func (g Game) FullStartTimeWithAdjustedTime(adjustedTime string) string {
	return g.StartTime.Format("Monday 1/2") + " at " + adjustedTime
}

func (g Game) GameDate() string {
	return g.StartTime.Format("Monday 1/2")
}
func (g Game) GameDay() string {
	return g.StartTime.Format("Mon")
}

func (g Game) GameTime() string {
	return g.StartTime.Format("3PM")
}

func (g Game) PublicPlayers() []string {
	names := []string{}
	for _, player := range g.Players {
		names = append(names, player.PublicName())
	}
	return names
}

func (g Game) PublicParticipants() string {
	names := g.PublicPlayers()
	switch last := len(names) - 1; last {
	case -1:
		return "No one's signed up yet"
	case 0:
		return names[0]
	default:
		return strings.Join(names[:last], ", ") + " and " + names[last]
	}
}

type Games []Game

func (g Games) Game(key string) Game {
	for _, game := range g {
		if game.Key == key {
			return game
		}
	}
	return Game{}
}

// MostPlayers breaks a tie with the earliest game.
func (g Games) MostPlayers() Game {
	best := Game{}
	for i, game := range g {
		if i == 0 || game.Count() > best.Count() {
			best = game
		}
	}
	return best
}
