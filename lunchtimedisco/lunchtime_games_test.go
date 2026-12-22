package lunchtimedisco_test

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	clockpkg "github.com/onsi/disco/clock"
	"github.com/onsi/disco/lunchtimedisco"
	"github.com/onsi/disco/mail"
	"github.com/onsi/disco/weather"
)

var _ = Describe("LunchtimeGames", func() {
	var address1, address2, address3 mail.EmailAddress
	BeforeEach(func() {
		address1 = mail.EmailAddress("player1@example.com")
		address2 = mail.EmailAddress("player2@example.com")
		address3 = mail.EmailAddress("player3@example.com")
	})

	Describe("Game", func() {
		It("knows when its zero", func() {
			Ω(lunchtimedisco.Game{}).Should(BeZero())
			Ω(lunchtimedisco.Game{Key: "A"}).ShouldNot(BeZero())
		})

		It("can return a count", func() {
			Ω(lunchtimedisco.Game{}.Count()).Should(Equal(0))
			Ω(lunchtimedisco.Game{
				Players: mail.EmailAddresses{
					"onsijoe@gmail.com",
					"player@example.com",
					"anotherplayer@example.com",
				},
			}.Count()).Should(Equal(3))
		})

		It("can return a public list of players", func() {
			Ω(lunchtimedisco.Game{}.PublicParticipants()).Should(Equal("No one's signed up yet"))
			Ω(lunchtimedisco.Game{
				Players: mail.EmailAddresses{
					"Onsi Fakhouri <onsijoe@gmail.com>",
					"yoyoma@cello.com",
					"player@example.com <player@example.com>",
				},
			}.PublicParticipants()).Should(Equal("Onsi, yoyoma and Player"))
			Ω(lunchtimedisco.Game{Players: mail.EmailAddresses{"yoyoma@cello.com"}}.PublicParticipants()).Should(Equal("yoyoma"))
		})
	})

	Describe("Games", func() {
		It("can return a particular game", func() {
			gameLookup := map[string]lunchtimedisco.Game{}
			games := lunchtimedisco.Games{}
			for _, key := range lunchtimedisco.GameKeys {
				game := lunchtimedisco.Game{
					Key: key,
					Players: mail.EmailAddresses{
						mail.EmailAddress(key + "@example.com"),
						mail.EmailAddress(key + "gmail.com"),
					},
				}
				gameLookup[key] = game
				games = append(games, game)
			}
			for _, key := range lunchtimedisco.GameKeys {
				Ω(games.Game(key)).Should(Equal(gameLookup[key]))
			}
			Ω(games.Game("nope")).Should(BeZero())
		})

		It("knows which has the most players, taking the earliest of a tie", func() {
			game := func(key string, players ...mail.EmailAddress) lunchtimedisco.Game {
				return lunchtimedisco.Game{Key: key, Players: players}
			}
			Ω(lunchtimedisco.Games{}.MostPlayers()).Should(BeZero())
			Ω(lunchtimedisco.Games{game("A"), game("B")}.MostPlayers().Key).Should(Equal("A"))
			Ω(lunchtimedisco.Games{game("A", address1), game("B", address1, address2), game("C", address2, address3)}.MostPlayers().Key).Should(Equal("B"))
		})
	})

	Describe("building games", func() {
		var forecaster *weather.FakeForecaster
		var T time.Time
		var participants lunchtimedisco.LunchtimeParticipants
		var games lunchtimedisco.Games
		var tuesdayAt10 time.Time
		BeforeEach(func() {
			forecaster = weather.NewFakeForecaster()
			forecaster.SetForecast(weather.Forecast{Temperature: 72})
			now := time.Date(2023, time.September, 24, 0, 0, 0, 0, clockpkg.Timezone) // a Sunday
			T = clockpkg.NextSaturdayAt10(now)
			participants = lunchtimedisco.LunchtimeParticipants{
				{Address: address1, GameKeys: []string{"A", "B", "C", "G", "I", "O"}},
				{Address: address2, GameKeys: []string{"C", "D", "E", "F", "G", "H", "P"}},
				{Address: address3, GameKeys: []string{"G", "H", "I", "J", "M"}},
				{Address: mail.EmailAddress("onsijoe@gmail.com"), GameKeys: []string{}},
			}
			games = lunchtimedisco.BuildGames(GinkgoWriter, T, participants, forecaster)
			tuesdayAt10 = T.Add(-4 * 24 * time.Hour)
			Ω(tuesdayAt10.Weekday()).Should(Equal(time.Tuesday))
			Ω(tuesdayAt10.Hour()).Should(Equal(10))
		})

		It("builds games with appropriate start times and weather forecasts", func() {
			G := func(key string, dt int, players ...mail.EmailAddress) lunchtimedisco.Game {
				dtHour := time.Duration(dt) * time.Hour
				if players == nil {
					players = mail.EmailAddresses{}
				}
				return lunchtimedisco.Game{
					Key:       key,
					Players:   players,
					StartTime: tuesdayAt10.Add(dtHour),
					Forecast: weather.Forecast{
						Temperature: 72,
						StartTime:   tuesdayAt10.Add(dtHour),
						EndTime:     tuesdayAt10.Add(dtHour + time.Hour),
					},
				}
			}

			Ω(games.Game("A")).Should(Equal(G("A", 0, address1)))
			Ω(games.Game("B")).Should(Equal(G("B", 1, address1)))
			Ω(games.Game("C")).Should(Equal(G("C", 2, address1, address2)))
			Ω(games.Game("D")).Should(Equal(G("D", 3, address2)))
			Ω(games.Game("E")).Should(Equal(G("E", 24, address2)))
			Ω(games.Game("F")).Should(Equal(G("F", 25, address2)))
			Ω(games.Game("G")).Should(Equal(G("G", 26, address1, address2, address3)))
			Ω(games.Game("H")).Should(Equal(G("H", 27, address2, address3)))
			Ω(games.Game("I")).Should(Equal(G("I", 48, address1, address3)))
			Ω(games.Game("J")).Should(Equal(G("J", 49, address3)))
			Ω(games.Game("K")).Should(Equal(G("K", 50)))
			Ω(games.Game("L")).Should(Equal(G("L", 51)))
			Ω(games.Game("M")).Should(Equal(G("M", 72, address3)))
			Ω(games.Game("N")).Should(Equal(G("N", 73)))
			Ω(games.Game("O")).Should(Equal(G("O", 74, address1)))
			Ω(games.Game("P")).Should(Equal(G("P", 75, address2)))
		})
	})
})
