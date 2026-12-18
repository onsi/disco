package saturdaydisco_test

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	clockpkg "github.com/onsi/disco/clock"
	"github.com/onsi/disco/config"
	"github.com/onsi/disco/mail"
	"github.com/onsi/disco/s3db"
	. "github.com/onsi/disco/saturdaydisco"
	"github.com/onsi/disco/server"
	"github.com/onsi/disco/weather"
)

var _ = Describe("The Saturday dashboard", func() {
	var outbox *mail.FakeOutbox
	var clock *clockpkg.FakeAlarmClock
	var interpreter *FakeInterpreter
	var forecaster *weather.FakeForecaster
	var disco *SaturdayDisco
	var conf config.Config

	const gameDate = "9/30"

	var playerEmail mail.EmailAddress
	var dashboardURL string

	le := func() mail.Email {
		return outbox.LastEmail()
	}

	dash := func(command DashboardCommand) {
		GinkgoHelper()
		Ω(disco.HandleDashboardCommand(command)).Should(Succeed())
	}

	startPoll := func() {
		GinkgoHelper()
		dash(DashboardCommand{CommandType: DashboardRunPoll})
	}

	setCount := func(address mail.EmailAddress, count int) {
		GinkgoHelper()
		dash(DashboardCommand{CommandType: DashboardSetCount, EmailAddress: address, Count: count})
	}

	fire := func(expected SaturdayDiscoState) {
		GinkgoHelper()
		clock.Fire()
		Eventually(disco.GetSnapshot).Should(HaveState(expected))
	}

	playerReplies := func(text string, count int) {
		GinkgoHelper()
		interpreter.SetCommand(Command{CommandType: CommandPlayerSetCount, Count: count})
		email := mail.E().WithFrom(playerEmail).WithTo(conf.SaturdayDiscoList).WithSubject("hey").WithBody(text)
		email.MessageID = uuid.New().String()
		disco.HandleIncomingEmail(email)
		Eventually(disco.GetSnapshot).Should(HaveParticipantWithCount(playerEmail, count))
	}

	openDashboard := func(anchor string) {
		GinkgoHelper()
		b.Navigate(dashboardURL)
		Eventually(anchor).Should(b.Exist())
	}

	row := func(address string) string {
		return `[data-test="player"][data-address="` + address + `"]`
	}

	toAwaitingCall := func() {
		startPoll()
		setCount(playerEmail, 7)
		fire(StateAwaitingCall)
	}

	toGameOnAsk := func() {
		startPoll()
		setCount(playerEmail, 8)
		fire(StateAwaitingCall)
		fire(StateRequestedGameOnApproval)
	}

	toNoGameAsk := func() {
		toAwaitingCall()
		fire(StateRequestedNoGameApproval)
	}

	BeforeEach(func() {
		b.Prepare()

		outbox = mail.NewFakeOutbox()
		clock = clockpkg.NewFakeAlarmClock()
		interpreter = NewFakeInterpreter()
		forecaster = weather.NewFakeForecaster()
		forecaster.SetForecast(weather.Forecast{
			Temperature:                72,
			TemperatureUnit:            "F",
			WindSpeed:                  "8 mph",
			ProbabilityOfPrecipitation: 10,
			ShortForecast:              "Partly Cloud",
			ShortForecastEmoji:         "🌤️",
		})
		conf = config.Config{
			BossEmail:                  mail.EmailAddress("Boss <boss@example.com>"),
			SaturdayDiscoEmail:         mail.EmailAddress("Disco <saturday-disco@sedenverultimate.net>"),
			SaturdayDiscoList:          mail.EmailAddress("Saturday-List <saturday-se-denver-ultimate@googlegroups.com>"),
			IncomingSaturdayEmailGUID:  "incoming-saturday",
			IncomingLunchtimeEmailGUID: "incoming-lunchtime",
		}
		playerEmail = mail.EmailAddress("player@example.com")
		clock.SetTime(time.Date(2023, time.September, 24, 0, 0, 0, 0, clockpkg.Timezone)) // a Sunday

		db := s3db.NewFakeS3DB()
		var err error
		disco, err = NewSaturdayDisco(conf, GinkgoWriter, clock, outbox, interpreter, forecaster, db)
		Ω(err).ShouldNot(HaveOccurred())
		DeferCleanup(disco.Stop)
		Ω(disco.GetSnapshot()).Should(HaveState(StatePending))
		outbox.Clear() //clear out the welcome email

		e := echo.New()
		server.NewServer(e, GinkgoWriter, "../", conf, outbox, db, disco, nil).Configure()
		app.Store(e)
		DeferCleanup(func() { app.Store(nil) })

		dashboardURL = appURL + "/saturday/" + disco.GetSnapshot().BossGUID
	})

	It("returns a 404 for any other guid", func() {
		b.NavigateWithStatus(appURL+"/saturday/not-the-guid", 404)
		Eventually("body").Should(b.HaveInnerText(ContainSubstring("not found")))
		Eventually("body").Should(b.HaveInnerText(Not(ContainSubstring(disco.GetSnapshot().BossGUID))))
		Ω(b.HasElement("#this-saturday")).Should(BeFalse())
	})

	Describe("This Saturday", func() {
		It("shows the date and time, the forecast at game time, and says no poll is needed when it looks fine", func() {
			openDashboard("#this-saturday")
			Eventually("#game-when").Should(b.HaveInnerText(gameDate + " at 10:00am"))
			Eventually("#forecast-emoji").Should(b.HaveInnerText("🌤️"))
			Eventually("#forecast-short").Should(b.HaveInnerText("Partly Cloud"))
			Eventually("#forecast-temperature").Should(b.HaveInnerText("72°F"))
			Eventually("#forecast-wind").Should(b.HaveInnerText("Wind 8 mph"))
			Eventually("#forecast-precipitation").Should(b.HaveInnerText("10% chance of precipitation"))
			Eventually("#recommendation").Should(b.HaveInnerText("Looks fine, no poll needed"))
			Eventually("#recommendation").Should(b.HaveAttribute("data-poll", "false"))
		})

		It("recommends a poll, naming every trigger, in a banner that stands out", func() {
			forecaster.SetForecast(weather.Forecast{
				Temperature:                28,
				TemperatureUnit:            "F",
				WindSpeed:                  "10 to 20 mph",
				ProbabilityOfPrecipitation: 60,
				ShortForecast:              "Snow",
				ShortForecastEmoji:         "🌨️",
			})
			openDashboard("#this-saturday")
			Eventually("#recommendation").Should(b.HaveInnerText("Consider a poll: 28°F, wind 20 mph, 60% chance of precipitation"))
			Eventually("#recommendation").Should(b.HaveAttribute("data-poll", "true"))
			Eventually("#recommendation").Should(b.HaveComputedStyle("background-color", b.MatchColor("var(--yellow)")))
		})

		It("says so when there is no forecast", func() {
			forecaster.SetError(errors.New("weather.gov is down"))
			openDashboard("#this-saturday")
			Eventually("#forecast").Should(b.HaveInnerText("No forecast yet"))
			Eventually("#recommendation").Should(b.HaveInnerText("No forecast yet"))
			Eventually("#recommendation").Should(b.HaveAttribute("data-poll", "false"))
		})
	})

	Describe("in a week with no poll", func() {
		BeforeEach(func() {
			fire(StatePlanSent)
			outbox.Clear()
		})

		It("describes what's next, offers to run a poll, and has no players or ask", func() {
			openDashboard("#run-poll-section")
			Eventually("#whats-next").Should(b.HaveInnerText(ContainSubstring("Game on goes to the list")))
			Eventually("#players-section").ShouldNot(b.Exist())
			Eventually("#badger-section").ShouldNot(b.Exist())
			Eventually("#ask").ShouldNot(b.Exist())
			Eventually("#delay-hours").ShouldNot(b.Exist())
		})

		Describe("running a poll", func() {
			It("sends the invitation to the list with the message on top, turns the poll on, and redraws with players", func() {
				openDashboard("#run-poll-section")

				b.Click("#toggle-preview-poll")
				Eventually("#preview-poll").Should(b.HaveInnerText(ContainSubstring("Subject: Saturday Bible Park Frisbee " + gameDate)))

				b.SetValue("#poll-message", "Come **play**")
				b.Click("#run-poll")

				Eventually("#players-section").Should(b.Exist())
				Eventually("#run-poll-section").ShouldNot(b.Exist())
				Eventually("#whats-next").Should(b.HaveInnerText(ContainSubstring("The poll is running")))

				Ω(outbox.Emails()).Should(HaveLen(1))
				Ω(le()).Should(HaveSubject("Saturday Bible Park Frisbee " + gameDate))
				Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
				Ω(le()).Should(HaveHTML(ContainSubstring("Come <strong>play</strong>")))
				Ω(disco.GetSnapshot()).Should(HaveState(StateInviteSent))
				Ω(disco.GetSnapshot()).Should(HavePoll(true))
			})

			It("disables the actions while a request is in flight, then redraws from the response", func() {
				openDashboard("#run-poll-section")
				hold := b.HoldResponse(ContainSubstring("/saturday/"))

				b.Click("#run-poll")
				hold.Await()
				Eventually("#run-poll").Should(b.HaveProperty("disabled", true))
				Eventually("#game-on").Should(b.HaveProperty("disabled", true))
				Eventually("#pause").Should(b.HaveProperty("disabled", true))
				Eventually("#players-section").ShouldNot(b.Exist())

				hold.Release()
				Eventually("#players-section").Should(b.Exist())
				Eventually("#game-on").Should(b.HaveProperty("disabled", false))
				Ω(hold.Count()).Should(Equal(1))
			})

			It("shows an error banner and leaves the page as it was when the invitation fails to send", func() {
				openDashboard("#run-poll-section")
				outbox.SetError(errors.New("smtp is down"))

				b.SetValue("#poll-message", "Come play")
				b.Click("#run-poll")

				Eventually("#error-text").Should(b.HaveInnerText(ContainSubstring("smtp is down")))
				Eventually("#run-poll").Should(b.HaveProperty("disabled", false))
				Eventually("#poll-message").Should(b.HaveValue("Come play"))
				Eventually("#players-section").ShouldNot(b.Exist())
				Eventually("#reload").ShouldNot(b.Exist())
				Ω(disco.GetSnapshot()).Should(HaveState(StatePlanSent))
				Ω(disco.GetSnapshot()).Should(HavePoll(false))

				By("succeeding once the outbox recovers, and dropping the banner")
				outbox.SetError(nil)
				b.Click("#run-poll")
				Eventually("#players-section").Should(b.Exist())
				Eventually("#error-banner").ShouldNot(b.Exist())
				Ω(disco.GetSnapshot()).Should(HavePoll(true))
			})
		})

		Describe("game on now", func() {
			It("sends game on, with the message and without counts", func() {
				openDashboard("#game-on-card")

				b.Click("#toggle-preview-gameOn")
				Eventually("#preview-gameOn").Should(b.HaveInnerText(ContainSubstring("GAME ON")))
				Eventually("#preview-gameOn").Should(b.HaveInnerText(Not(ContainSubstring("We have quorum"))))

				b.SetValue("#game-on-message", "See you **there**")
				b.Click("#game-on")

				Eventually("#whats-next").Should(b.HaveInnerText(ContainSubstring("Game on is out")))
				Eventually("#game-on-message").Should(b.HaveValue(""))
				Ω(outbox.Emails()).Should(HaveLen(1))
				Ω(le()).Should(HaveSubject("GAME ON THIS SATURDAY! " + gameDate))
				Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
				Ω(le()).Should(HaveHTML(ContainSubstring("See you <strong>there</strong>")))
				Ω(le()).Should(HaveNoCounts())
				Ω(disco.GetSnapshot()).Should(HaveState(StateGameOnSent))
				Ω(disco.GetSnapshot()).Should(HavePoll(false))
			})
		})

		Describe("no game now", func() {
			It("sends no game, with the message and without counts", func() {
				openDashboard("#no-game-card")

				b.Click("#toggle-preview-noGame")
				Eventually("#preview-noGame").Should(b.HaveInnerText(ContainSubstring("No Saturday game this week.")))

				b.SetValue("#no-game-message", "Too **cold**")
				b.Click("#no-game")

				Eventually("#whats-next").Should(b.HaveInnerText(ContainSubstring("No game is out")))
				Eventually("#no-game-message").Should(b.HaveValue(""))
				Ω(outbox.Emails()).Should(HaveLen(1))
				Ω(le()).Should(HaveSubject("No Saturday Game This Week " + gameDate))
				Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
				Ω(le()).Should(HaveHTML(ContainSubstring("Too <strong>cold</strong>")))
				Ω(le()).Should(HaveNoCounts())
				Ω(disco.GetSnapshot()).Should(HaveState(StateNoGameSent))
			})
		})
	})

	Describe("pausing", func() {
		It("pauses the week without sending anything, and takes the button away", func() {
			openDashboard("#pause")
			b.Click("#pause")

			Eventually("#whats-next").Should(b.HaveInnerText(ContainSubstring("Paused")))
			Eventually("#pause").ShouldNot(b.Exist())
			Ω(disco.GetSnapshot()).Should(HaveState(StateAbort))
			Ω(outbox.Emails()).Should(BeEmpty())
		})
	})

	Describe("resetting", func() {
		var guid string

		BeforeEach(func() {
			startPoll()
			setCount(playerEmail, 3)
			outbox.Clear()
			guid = disco.GetSnapshot().BossGUID
		})

		It("changes nothing when the boss cancels, and wipes the week when the boss confirms", func() {
			openDashboard("#reset")
			Eventually("#reset-confirm").ShouldNot(b.Exist())

			b.Click("#reset")
			Eventually("#reset-confirm").Should(b.HaveInnerText(ContainSubstring("Really wipe this week?")))
			Eventually("#reset").ShouldNot(b.Exist())

			b.Click("#reset-cancel")
			Eventually("#reset").Should(b.Exist())
			Eventually("#reset-confirm").ShouldNot(b.Exist())
			Consistently(disco.GetSnapshot).Should(And(HaveState(StateInviteSent), HavePoll(true), HaveCount(3)))
			Ω(outbox.Emails()).Should(BeEmpty())
			Eventually("#players-section").Should(b.Exist())

			b.Click("#reset")
			b.Click("#reset-confirm-yes")

			Eventually("#players-section").ShouldNot(b.Exist())
			Eventually("#run-poll-section").Should(b.Exist())
			Eventually("#reset").Should(b.Exist())
			Eventually(disco.GetSnapshot).Should(And(HaveState(StatePending), HavePoll(false), HaveCount(0)))
			Ω(disco.GetSnapshot().BossGUID).Should(Equal(guid))
			Ω(outbox.Emails()).Should(BeEmpty())
		})
	})

	Describe("in a poll week", func() {
		Describe("the players", func() {
			BeforeEach(func() {
				startPoll()
				playerReplies("in +6", 7)
				outbox.Clear()
			})

			It("shows each player's count against the quorum, and the replies behind it", func() {
				openDashboard(row("player@example.com"))
				Eventually("#total-count").Should(b.HaveInnerText("7"))
				Eventually("#total").Should(b.HaveInnerText(ContainSubstring("of 8 needed")))
				Eventually("#total").Should(b.HaveAttribute("data-has-quorum", "false"))
				Eventually(row("player@example.com") + ` [data-test="count"]`).Should(b.HaveInnerText("7"))
				Eventually(row("player@example.com") + ` [data-test="name"]`).Should(b.HaveInnerText("player"))
				Eventually(row("player@example.com") + ` [data-test="replies"]`).ShouldNot(b.Exist())

				b.Click(row("player@example.com") + ` [data-test="replies-toggle"]`)
				Eventually(row("player@example.com") + ` [data-test="replies"]`).Should(b.HaveInnerText(And(
					ContainSubstring("in +6"),
					ContainSubstring("hey"),
					ContainSubstring("player@example.com"),
				)))
			})

			It("sets the count of an existing player", func() {
				openDashboard(row("player@example.com"))

				b.SetValue(row("player@example.com")+` [data-test="count-input"]`, "9")
				b.Click(row("player@example.com") + " .set-count")

				Eventually(disco.GetSnapshot).Should(HaveParticipantWithCount(playerEmail, 9))
				Eventually(row("player@example.com") + ` [data-test="count"]`).Should(b.HaveInnerText("9"))
				Eventually("#total-count").Should(b.HaveInnerText("9"))
				Eventually("#total").Should(b.HaveAttribute("data-has-quorum", "true"))
				Ω(outbox.Emails()).Should(BeEmpty())
			})

			It("adds a new player, by name and address, and clears the form", func() {
				openDashboard("#add-player-form")
				Eventually("#add-player").Should(b.HaveProperty("disabled", true))

				b.SetValue("#new-player-address", "Newbie Joe <newbie@example.com>")
				b.SetValue("#new-player-count", "2")
				b.Click("#add-player")

				Eventually(disco.GetSnapshot).Should(HaveParticipantWithCount("newbie@example.com", 2))
				Eventually(row("newbie@example.com") + ` [data-test="name"]`).Should(b.HaveInnerText("Newbie Joe"))
				Eventually(row("newbie@example.com") + ` [data-test="count"]`).Should(b.HaveInnerText("2"))
				Eventually("#total-count").Should(b.HaveInnerText("9"))
				Eventually("#new-player-address").Should(b.HaveValue(""))
				Eventually("#new-player-count").Should(b.HaveValue("1"))
				Ω(outbox.Emails()).Should(BeEmpty())
			})

			It("adds a player from a bare address", func() {
				openDashboard("#add-player-form")
				b.SetValue("#new-player-address", "bare@example.com")
				b.Click("#add-player")
				Eventually(disco.GetSnapshot).Should(HaveParticipantWithCount("bare@example.com", 1))
				Eventually(row("bare@example.com")).Should(b.Exist())
			})
		})

		type ask struct {
			name        string
			enter       func()
			whatsNext   string
			previewKey  string
			previewText string

			approveState   SaturdayDiscoState
			approveSubject string
			approveAfter   string

			denyState   SaturdayDiscoState
			denySubject string
			denyAfter   string
		}

		asks := []ask{
			{
				name: "game on", enter: func() { toGameOnAsk() },
				whatsNext: "Waiting on you: call game on?", previewKey: "gameOn", previewText: "Subject: GAME ON THIS SATURDAY! " + gameDate,
				approveState: StateGameOnSent, approveSubject: "GAME ON THIS SATURDAY! " + gameDate, approveAfter: "Game on is out",
				denyState: StateNoGameSent, denySubject: "No Saturday Game This Week " + gameDate, denyAfter: "No game is out",
			},
			{
				name: "no game", enter: func() { toNoGameAsk() },
				whatsNext: "Waiting on you: call no game?", previewKey: "noGame", previewText: "Subject: No Saturday Game This Week " + gameDate,
				approveState: StateNoGameSent, approveSubject: "No Saturday Game This Week " + gameDate, approveAfter: "No game is out",
				denyState: StateAbort, denySubject: "", denyAfter: "Paused",
			},
		}

		for _, tc := range asks {
			Describe("at the "+tc.name+" ask", func() {
				BeforeEach(func() {
					tc.enter()
					outbox.Clear()
					openDashboard("#ask")
				})

				It("says what it is waiting on, and previews the email Approve sends", func() {
					Eventually("#whats-next").Should(b.HaveInnerText(ContainSubstring(tc.whatsNext)))
					Eventually("#delay-hours").Should(b.HaveValue("2"))
					Eventually("#preview-ask").ShouldNot(b.Exist())

					b.Click("#toggle-preview-ask")
					Eventually("#preview-ask").Should(b.HaveInnerText(ContainSubstring(tc.previewText)))
					b.Click("#toggle-preview-ask")
					Eventually("#preview-ask").ShouldNot(b.Exist())
				})

				It("approves, sending the list email with the boss' message on top", func() {
					b.SetValue("#ask-message", "From the **boss**")
					b.Click("#approve")

					Eventually(disco.GetSnapshot).Should(HaveState(tc.approveState))
					Eventually("#whats-next").Should(b.HaveInnerText(ContainSubstring(tc.approveAfter)))
					Eventually("#ask").ShouldNot(b.Exist())
					Ω(outbox.Emails()).Should(HaveLen(1))
					Ω(le()).Should(HaveSubject(tc.approveSubject))
					Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
					Ω(le()).Should(HaveHTML(ContainSubstring("From the <strong>boss</strong>")))
				})

				It("denies", func() {
					b.SetValue("#ask-message", "From the **boss**")
					b.Click("#deny")

					Eventually(disco.GetSnapshot).Should(HaveState(tc.denyState))
					Eventually("#whats-next").Should(b.HaveInnerText(ContainSubstring(tc.denyAfter)))
					Eventually("#ask").ShouldNot(b.Exist())
					if tc.denySubject == "" {
						Ω(outbox.Emails()).Should(BeEmpty())
					} else {
						Ω(outbox.Emails()).Should(HaveLen(1))
						Ω(le()).Should(HaveSubject(tc.denySubject))
						Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
						Ω(le()).Should(HaveHTML(ContainSubstring("From the <strong>boss</strong>")))
					}
				})

				It("delays by two hours by default, staying at the ask and sending nothing", func() {
					before := disco.GetSnapshot().NextEvent
					state := disco.GetSnapshot().State
					b.Click("#delay")

					Eventually(func() time.Time { return disco.GetSnapshot().NextEvent }).Should(BeTemporally("==", before.Add(2*time.Hour)))
					Eventually("#whats-next").Should(b.HaveInnerText(ContainSubstring(before.Add(2 * time.Hour).In(clockpkg.Timezone).Format("Monday 1/2 3:04pm"))))
					Eventually("#ask").Should(b.Exist())
					Ω(disco.GetSnapshot()).Should(HaveState(state))
					Ω(outbox.Emails()).Should(BeEmpty())
				})

				It("delays by the number of hours the boss picks", func() {
					before := disco.GetSnapshot().NextEvent
					b.SetValue("#delay-hours", "5")
					b.Click("#delay")

					Eventually(func() time.Time { return disco.GetSnapshot().NextEvent }).Should(BeTemporally("==", before.Add(5*time.Hour)))
					Eventually("#whats-next").Should(b.HaveInnerText(ContainSubstring(before.Add(5 * time.Hour).In(clockpkg.Timezone).Format("Monday 1/2 3:04pm"))))
				})
			})
		}

		Describe("the badger", func() {
			BeforeEach(func() {
				toAwaitingCall()
				outbox.Clear()
			})

			It("explains the wait for the Friday call, with no ask and a card offering a badger", func() {
				openDashboard("#badger-section")
				Eventually("#whats-next").Should(b.HaveInnerText(ContainSubstring("then ask you to call game on or no game")))
				Eventually("#ask").ShouldNot(b.Exist())
				Eventually("#last-badger").ShouldNot(b.Exist())
				Eventually("#send-badger").Should(b.HaveProperty("disabled", false))
			})

			It("sends the badger to the list with the message on top, shows when it went, and clears the box", func() {
				openDashboard("#badger-section")

				b.Click("#toggle-preview-badger")
				Eventually("#preview-badger").Should(b.HaveInnerText(ContainSubstring("Subject: Last Call! " + gameDate)))

				b.SetValue("#badger-message", "We need **you**")
				b.Click("#send-badger")

				sent := clock.Time().In(clockpkg.Timezone).Format("Monday 1/2 3:04pm")
				Eventually("#last-badger").Should(b.HaveInnerText("Last sent " + sent))
				Eventually("#badger-message").Should(b.HaveValue(""))
				Eventually("#send-badger").Should(b.HaveProperty("disabled", false))
				Ω(outbox.Emails()).Should(HaveLen(1))
				Ω(le()).Should(HaveSubject("Last Call! " + gameDate))
				Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
				Ω(le()).Should(HaveHTML(ContainSubstring("We need <strong>you</strong>")))
				Ω(disco.GetSnapshot()).Should(HaveState(StateAwaitingCall))
			})

			It("can be sent again, moving the time it shows", func() {
				openDashboard("#badger-section")
				b.Click("#send-badger")
				Eventually("#last-badger").Should(b.HaveInnerText(ContainSubstring("Last sent ")))

				clock.SetTime(clock.Time().Add(time.Hour))
				b.Click("#send-badger")
				later := clock.Time().In(clockpkg.Timezone).Format("Monday 1/2 3:04pm")
				Eventually("#last-badger").Should(b.HaveInnerText("Last sent " + later))
				Ω(outbox.Emails()).Should(HaveLen(2))
			})

			It("shows an error and keeps the message when the send fails", func() {
				openDashboard("#badger-section")
				outbox.SetError(errors.New("smtp is down"))

				b.SetValue("#badger-message", "We need you")
				b.Click("#send-badger")

				Eventually("#error-text").Should(b.HaveInnerText(ContainSubstring("smtp is down")))
				Eventually("#send-badger").Should(b.HaveProperty("disabled", false))
				Eventually("#badger-message").Should(b.HaveValue("We need you"))
				Eventually("#last-badger").ShouldNot(b.Exist())
				Ω(disco.GetSnapshot().LastBadgerAt).Should(BeZero())
			})

			It("is still on offer at an ask, and goes away once the call goes out", func() {
				fire(StateRequestedNoGameApproval)
				openDashboard("#ask")
				Eventually("#badger-section").Should(b.Exist())

				b.Click("#no-game")
				Eventually("#whats-next").Should(b.HaveInnerText(ContainSubstring("No game is out")))
				Eventually("#badger-section").ShouldNot(b.Exist())
				Eventually("#players-section").Should(b.Exist())
			})
		})

		Describe("when the page is out of date", func() {
			It("shows the out-of-date banner, sends nothing and leaves the page as it was", func() {
				toGameOnAsk()
				openDashboard("#approve")
				b.SetValue("#ask-message", "Too late?")

				By("letting the ask time out and be sent on its own, underneath the page")
				fire(StateGameOnSent)
				outbox.Clear()

				b.Click("#approve")

				Eventually("#error-text").Should(b.HaveInnerText(ContainSubstring("out of date")))
				Eventually("#reload").Should(b.Exist())
				Eventually("#approve").Should(b.HaveProperty("disabled", false))
				Eventually("#whats-next").Should(b.HaveInnerText(ContainSubstring("Waiting on you: call game on?")))
				Eventually("#ask-message").Should(b.HaveValue("Too late?"))
				Ω(outbox.Emails()).Should(BeEmpty())
				Ω(disco.GetSnapshot()).Should(HaveState(StateGameOnSent))
			})
		})
	})
})
