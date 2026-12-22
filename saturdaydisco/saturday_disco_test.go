package saturdaydisco_test

import (
	"encoding/json"
	"fmt"
	"html"
	neturl "net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	clockpkg "github.com/onsi/disco/clock"
	"github.com/onsi/disco/config"
	"github.com/onsi/disco/mail"
	"github.com/onsi/disco/s3db"
	. "github.com/onsi/disco/saturdaydisco"
	"github.com/onsi/disco/scoreboard"
	"github.com/onsi/disco/weather"
)

type saturdayDiscoTestConfig struct {
	Now         time.Time
	GameDate    string
	Description string
	Offset      int
	NewTime     string
	TimeChange  string
}

var testConfigs = []saturdayDiscoTestConfig{
	{
		Now:         time.Date(2023, time.September, 24, 0, 0, 0, 0, clockpkg.Timezone), // a Sunday
		GameDate:    "9/30",                                                             //the following Saturday
		Description: "during DST",
		Offset:      0,
	},
	{
		Now:         time.Date(2023, time.November, 12, 0, 0, 0, 0, clockpkg.Timezone), // a Sunday
		GameDate:    "11/18",                                                           //the following Saturday
		Description: "when not DST",
		Offset:      30,
		NewTime:     " - NEW TIME 10:30am", // the second Saturday after the clocks changed
		TimeChange:  "We play at 10:30am until spring, not 10:00am",
	},
}

const bossURLPrefix = "https://www.sedenverultimate.net/saturday/"

var _ = Describe("SaturdayDisco", func() {
	for _, testConfig := range testConfigs {
		testConfig := testConfig
		Describe(testConfig.Description, func() {
			var outbox *mail.FakeOutbox
			var clock *clockpkg.FakeAlarmClock
			var interpreter *FakeInterpreter
			var forecaster *weather.FakeForecaster
			var disco *SaturdayDisco
			var db *s3db.FakeS3DB
			var conf config.Config

			var now time.Time
			var gameTime time.Time
			var gameDate string
			var playerEmail mail.EmailAddress

			var le func() mail.Email
			var handleIncomingEmail = func(m mail.Email) mail.Email {
				GinkgoHelper()
				m.MessageID = uuid.New().String() //fake the message ID to simulate how real e-mails behave
				disco.HandleIncomingEmail(m)
				return m
			}
			var dash = func(command DashboardCommand) error {
				GinkgoHelper()
				return disco.HandleDashboardCommand(command)
			}
			var ask = func(commandType DashboardCommandType, state SaturdayDiscoState) error {
				GinkgoHelper()
				return dash(DashboardCommand{CommandType: commandType, State: state})
			}
			var saveDraft = func(email EmailName, draft scoreboard.Draft) error {
				GinkgoHelper()
				return dash(DashboardCommand{CommandType: DashboardSaveDraft, Email: email, Draft: draft})
			}
			var setMessage = func(email EmailName, message string) {
				GinkgoHelper()
				Ω(saveDraft(email, scoreboard.Draft{Message: message})).Should(Succeed())
			}
			var startPoll = func() {
				GinkgoHelper()
				Ω(dash(DashboardCommand{CommandType: DashboardRunPoll})).Should(Succeed())
			}
			var setCount = func(address mail.EmailAddress, count int) {
				GinkgoHelper()
				Ω(dash(DashboardCommand{CommandType: DashboardSetCount, EmailAddress: address, Count: count})).Should(Succeed())
			}
			var fire = func(expected SaturdayDiscoState) {
				GinkgoHelper()
				clock.Fire()
				Eventually(disco.GetSnapshot).Should(HaveState(expected))
			}
			var bossURL = func() string {
				GinkgoHelper()
				return bossURLPrefix + disco.GetSnapshot().BossGUID
			}
			var in4Hours = func() string {
				return clock.Time().Add(4 * time.Hour).Format("Monday 1/2 3:04pm")
			}
			var thursdayCall = func() time.Time {
				return gameTime.Add(-2*24*time.Hour + 4*time.Hour)
			}
			var fridayCall = func() time.Time {
				return gameTime.Add(-24*time.Hour - 4*time.Hour)
			}

			BeforeEach(func() {
				outbox = mail.NewFakeOutbox()
				le = outbox.LastEmail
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
				db = s3db.NewFakeS3DB()
				conf.BossEmail = mail.EmailAddress("Boss <boss@example.com>")
				conf.SaturdayDiscoEmail = mail.EmailAddress("Disco <saturday-disco@sedenverultimate.net>")
				conf.SaturdayDiscoList = mail.EmailAddress("Saturday-List <saturday-se-denver-ultimate@googlegroups.com>")
				playerEmail = mail.EmailAddress("player@example.com")

				now = testConfig.Now
				gameDate = testConfig.GameDate
				gameTime = clockpkg.NextSaturdayAt10Or1030(now)
				clock.SetTime(now)

				bootsItself, _ := CurrentSpecReport().MatchesLabelFilter("startup || custom-disco")
				if !bootsItself {
					var err error
					disco, err = NewSaturdayDisco(conf, GinkgoWriter, clock, outbox, interpreter, forecaster, db)
					Ω(err).ShouldNot(HaveOccurred())
					DeferCleanup(disco.Stop)
					Ω(disco.GetSnapshot()).Should(HaveState(StatePending))
					Ω(disco.GetSnapshot()).Should(HavePoll(false))
					outbox.Clear() //clear out the welcome email
				}
			})

			Describe("startup and persistence", Label("startup"), func() {
				put := func(snapshot SaturdayDiscoSnapshot) {
					data, err := json.Marshal(snapshot)
					Ω(err).ShouldNot(HaveOccurred())
					Ω(db.PutObject(KEY, data)).Should(Succeed())
				}
				// an old blob predates the poll option: it has no boss GUID and no poll flag
				putLegacy := func(state string, nextEvent time.Time, participants Participants) {
					data, err := json.Marshal(map[string]any{
						"state":               state,
						"participants":        participants,
						"next_event":          nextEvent,
						"reference_time":      gameTime,
						"processed_email_ids": []string{},
					})
					Ω(err).ShouldNot(HaveOccurred())
					Ω(db.PutObject(KEY, data)).Should(Succeed())
				}
				fetch := func() SaturdayDiscoSnapshot {
					data, err := db.FetchObject(KEY)
					Ω(err).ShouldNot(HaveOccurred())
					var snapshot SaturdayDiscoSnapshot
					Ω(json.Unmarshal(data, &snapshot)).Should(Succeed())
					return snapshot
				}
				boot := func() {
					GinkgoHelper()
					var err error
					disco, err = NewSaturdayDisco(conf, GinkgoWriter, clock, outbox, interpreter, forecaster, db)
					Ω(err).ShouldNot(HaveOccurred())
					DeferCleanup(disco.Stop)
				}

				Describe("backing up regularly", func() {
					It("saves the backup whenever a dashboard command occurs", func() {
						boot()
						startPoll()
						setCount("onsijoe@gmail.com", 2)
						Ω(disco.GetSnapshot()).Should(HaveCount(2))
						Ω(fetch().Participants).Should(Equal(disco.GetSnapshot().Participants))
						Ω(fetch().Poll).Should(BeTrue())
					})

					It("saves the backup whenever a player email occurs", func() {
						boot()
						startPoll()
						interpreter.SetCommand(Command{CommandType: CommandPlayerSetCount, Count: 2})
						handleIncomingEmail(mail.E().WithFrom(playerEmail).WithTo(conf.SaturdayDiscoList).WithSubject("hey").WithBody("in +1"))
						Eventually(disco.GetSnapshot).Should(HaveCount(2))
						Ω(fetch().Participants).Should(Equal(disco.GetSnapshot().Participants))
					})

					It("keeps the time of the last badger across a restart", func() {
						boot()
						startPoll()
						Ω(dash(DashboardCommand{CommandType: DashboardBadger})).Should(Succeed())
						sent := disco.GetSnapshot().LastBadgerAt
						Ω(sent).ShouldNot(BeZero())
						Ω(fetch().LastBadgerAt).Should(BeTemporally("==", sent))

						disco.Stop()
						boot()
						Ω(disco.GetSnapshot().LastBadgerAt).Should(BeTemporally("==", sent))
					})

					It("keeps the drafts across a restart", func() {
						boot()
						draft := scoreboard.Draft{Headline: "Burn off the turkey", GIF: scoreboard.GIF{URL: "https://media.example.com/turkey.gif", Alt: "a turkey", Width: 480, Height: 270}}
						Ω(saveDraft(EmailReminder, draft)).Should(Succeed())
						Ω(fetch().Drafts).Should(Equal(Drafts{EmailReminder: draft}))

						disco.Stop()
						boot()
						Ω(disco.GetSnapshot().Drafts).Should(Equal(Drafts{EmailReminder: draft}))
					})

					It("saves the backup whenever a schedule event occurs", func() {
						boot()
						clock.Fire()
						Eventually(disco.GetSnapshot).Should(HaveState(StatePlanSent))
						Ω(fetch().State).Should(Equal(disco.GetSnapshot().State))
					})
				})

				Context("when there is no backup stored in the database", func() {
					It("starts afresh, sends an email with the dashboard link, and persists that link", func() {
						boot()
						Ω(le()).Should(HaveSubject("SaturdayDisco Joined the Dance Floor"))
						Ω(le()).Should(BeSentTo(conf.BossEmail))
						Ω(le()).Should(HaveText(ContainSubstring("I'm up and running now:\nNo backup found, starting from scratch...")))
						Ω(le()).Should(HaveText(ContainSubstring("Current State: pending")))
						Ω(le()).Should(HaveText(ContainSubstring("No poll this week")))
						Ω(le()).Should(HaveText(ContainSubstring(bossURL())))
						Ω(le()).Should(HaveHTML(ContainSubstring(`href="` + bossURL() + `"`)))
						Ω(disco.GetSnapshot()).Should(HaveState(StatePending))
						Ω(disco.GetSnapshot()).Should(HaveCount(0))
						Ω(disco.GetSnapshot().BossGUID).ShouldNot(BeEmpty())
						Ω(fetch().BossGUID).Should(Equal(disco.GetSnapshot().BossGUID))
						Ω(disco.GetSnapshot().PlayerGUID).ShouldNot(BeEmpty())
						Ω(disco.GetSnapshot().PlayerGUID).ShouldNot(Equal(disco.GetSnapshot().BossGUID))
						Ω(fetch().PlayerGUID).Should(Equal(disco.GetSnapshot().PlayerGUID))

						outbox.Clear()
						clock.Fire()
						Ω(clock.Time()).Should(BeOn(time.Tuesday, 6, testConfig.Offset))
						Eventually(disco.GetSnapshot).Should(HaveState(StatePlanSent))
					})
				})

				Context("if the backup fails to load", func() {
					BeforeEach(func() {
						db.SetFetchError(fmt.Errorf("boom"))
					})

					It("returns an error and sends an email", func() {
						var err error
						disco, err = NewSaturdayDisco(conf, GinkgoWriter, clock, outbox, interpreter, forecaster, db)
						Ω(err).Should(HaveOccurred())
						Ω(le()).Should(HaveSubject("SaturdayDisco FAILED to Join the Dance Floor"))
						Ω(le()).Should(BeSentTo(conf.BossEmail))
						Ω(le()).Should(HaveText(ContainSubstring("FAILED TO LOAD BACKUP: boom")))
					})
				})

				Context("if the backup fails to unmarshal", func() {
					BeforeEach(func() {
						Ω(db.PutObject(KEY, []byte("ß"))).Should(Succeed())
					})

					It("returns an error and sends an email", func() {
						var err error
						disco, err = NewSaturdayDisco(conf, GinkgoWriter, clock, outbox, interpreter, forecaster, db)
						Ω(err).Should(HaveOccurred())
						Ω(le()).Should(HaveSubject("SaturdayDisco FAILED to Join the Dance Floor"))
						Ω(le()).Should(BeSentTo(conf.BossEmail))
						Ω(le()).Should(HaveText(ContainSubstring("FAILED TO UNMARSHAL BACKUP: %s", err.Error())))
					})
				})

				Context("if the backup is from a prior game week", func() {
					BeforeEach(func() {
						put(SaturdayDiscoSnapshot{
							State: StateRequestedGameOnApproval,
							Participants: Participants{
								Participant{Address: playerEmail, Count: 2},
							},
							BossGUID:   "old-guid",
							PlayerGUID: "old-player-guid",
							Poll:       true,
							Drafts:     Drafts{EmailGameOn: {Headline: "Last week's"}},
							T:          clockpkg.NextSaturdayAt10Or1030(now.Add(-time.Hour * 24 * 7)),
							NextEvent:  clockpkg.NextSaturdayAt10Or1030(now.Add(-time.Hour * 24 * 7)).Add(-2*time.Hour*24 + 8*time.Hour),
						})
					})

					It("discards the backup, starts afresh with a new link and no poll, and sends an eamil", func() {
						boot()
						Ω(le()).Should(HaveSubject("SaturdayDisco Joined the Dance Floor"))
						Ω(le()).Should(BeSentTo(conf.BossEmail))
						Ω(le()).Should(HaveText(ContainSubstring("I'm up and running now:\nBackup is from a previous week.  Resetting.")))
						Ω(le()).Should(HaveText(ContainSubstring("Current State: pending")))
						Ω(disco.GetSnapshot()).Should(HaveState(StatePending))
						Ω(disco.GetSnapshot()).Should(HaveCount(0))
						Ω(disco.GetSnapshot()).Should(HavePoll(false))
						Ω(disco.GetSnapshot().Drafts).Should(BeEmpty())
						Ω(disco.GetSnapshot().BossGUID).ShouldNot(Equal("old-guid"))
						Ω(disco.GetSnapshot().PlayerGUID).ShouldNot(Or(BeEmpty(), Equal("old-player-guid")))
						Ω(fetch().BossGUID).Should(Equal(disco.GetSnapshot().BossGUID))

						outbox.Clear()
						clock.Fire()
						Ω(clock.Time()).Should(BeOn(time.Tuesday, 6, testConfig.Offset))
						Eventually(disco.GetSnapshot).Should(HaveState(StatePlanSent))
					})
				})

				Context("if the backup is good", func() {
					BeforeEach(func() {
						put(SaturdayDiscoSnapshot{
							State: StateRequestedGameOnApproval,
							Participants: Participants{
								Participant{Address: playerEmail, Count: 2},
								Participant{Address: "onsijoe@gmail.com", Count: 6}, //have quorum
							},
							BossGUID:   "existing-guid",
							PlayerGUID: "existing-player-guid",
							Poll:       true,
							T:          gameTime,
							NextEvent:  thursdayCall(),
						})
						clock.SetTime(thursdayCall().Add(-time.Hour))
					})

					It("spins up and picks up where it left off, keeping the link and the poll (and sends an e-mail)", func() {
						boot()
						Ω(le()).Should(HaveSubject("SaturdayDisco Joined the Dance Floor"))
						Ω(le()).Should(BeSentTo(conf.BossEmail))
						Ω(le()).Should(HaveText(ContainSubstring("I'm up and running now:\nBackup is good.  Spinning up...")))
						Ω(le()).Should(HaveText(ContainSubstring("Current State: requested game on approval")))
						Ω(le()).Should(HaveText(ContainSubstring("onsijoe@gmail.com: 6")))
						Ω(le()).Should(HaveText(ContainSubstring(bossURLPrefix + "existing-guid")))
						Ω(disco.GetSnapshot()).Should(HaveState(StateRequestedGameOnApproval))
						Ω(disco.GetSnapshot()).Should(HaveCount(8))
						Ω(disco.GetSnapshot()).Should(HavePoll(true))
						Ω(disco.GetSnapshot().BossGUID).Should(Equal("existing-guid"))
						Ω(disco.GetSnapshot().PlayerGUID).Should(Equal("existing-player-guid"))

						outbox.Clear()
						clock.Fire()
						Ω(clock.Time()).Should(BeOn(time.Thursday, 14, testConfig.Offset))
						Eventually(disco.GetSnapshot).Should(HaveState(StateGameOnSent))
						Ω(le()).Should(HaveSubject("GAME ON THIS SATURDAY! " + gameDate + testConfig.NewTime))
						Ω(le()).Should(HaveText(ContainSubstring("onsijoe (6)")))
					})
				})

				Context("if the backup has no boss GUID", func() {
					BeforeEach(func() {
						putLegacy("plan_sent", fridayCall(), nil)
					})

					It("mints one, persists it, and puts it in the startup email", func() {
						boot()
						guid := disco.GetSnapshot().BossGUID
						Ω(guid).ShouldNot(BeEmpty())
						Ω(fetch().BossGUID).Should(Equal(guid))
						Ω(le()).Should(HaveText(ContainSubstring(bossURLPrefix + guid)))
						Ω(disco.GetSnapshot()).Should(HaveState(StatePlanSent))
						Ω(disco.GetSnapshot().PlayerGUID).ShouldNot(BeEmpty())
						Ω(fetch().PlayerGUID).Should(Equal(disco.GetSnapshot().PlayerGUID))
					})
				})

				Context("if the backup is from before players could sign up on the web", func() {
					BeforeEach(func() {
						data, err := json.Marshal(map[string]any{
							"state":               "invite_sent",
							"participants":        Participants{Participant{Address: playerEmail, Count: 2}},
							"next_event":          thursdayCall(),
							"reference_time":      gameTime,
							"processed_email_ids": []string{},
							"boss_guid":           "existing-guid",
							"poll":                true,
						})
						Ω(err).ShouldNot(HaveOccurred())
						Ω(db.PutObject(KEY, data)).Should(Succeed())
					})

					It("mints a player link and persists it, leaving the rest of the week alone", func() {
						boot()
						guid := disco.GetSnapshot().PlayerGUID
						Ω(guid).ShouldNot(BeEmpty())
						Ω(fetch().PlayerGUID).Should(Equal(guid))
						Ω(disco.GetSnapshot().BossGUID).Should(Equal("existing-guid"))
						Ω(disco.GetSnapshot()).Should(And(HaveState(StateInviteSent), HavePoll(true), HaveCount(2)))
					})

					It("has no drafts, and can take one", func() {
						boot()
						Ω(disco.GetSnapshot().Drafts).Should(BeEmpty())
						Ω(dash(DashboardCommand{CommandType: DashboardBadger})).Should(Succeed())
						Ω(le()).Should(HaveText(HavePrefix("📣 Last call!\n")))

						setMessage(EmailBadger, "Hurry")
						Ω(fetch().Drafts).Should(Equal(Drafts{EmailBadger: {Message: "Hurry"}}))
					})
				})

				Context("if the backup is from before the poll option", func() {
					players := Participants{
						Participant{Address: playerEmail, Count: 2},
						Participant{Address: "onsijoe@gmail.com", Count: 6},
					}

					Context("and is in requested_invite_approval", func() {
						BeforeEach(func() {
							putLegacy("requested_invite_approval", gameTime.Add(-4*24*time.Hour), nil)
							clock.SetTime(gameTime.Add(-5 * 24 * time.Hour))
						})

						It("loads as pending, with no poll, and sends the plan when the Tuesday alarm goes off", func() {
							boot()
							Ω(disco.GetSnapshot()).Should(HaveState(StatePending))
							Ω(disco.GetSnapshot()).Should(HavePoll(false))
							Ω(disco.GetSnapshot().NextEvent).Should(BeOn(time.Tuesday, 6, testConfig.Offset))
							Ω(fetch().State).Should(Equal(StatePending))

							outbox.Clear()
							clock.Fire()
							Eventually(disco.GetSnapshot).Should(HaveState(StatePlanSent))
							Ω(le()).Should(HaveSubject("Plan Saturday " + gameDate))
						})
					})

					Context("and is in requested_invite_approval, and Tuesday 6am has already passed", func() {
						BeforeEach(func() {
							putLegacy("requested_invite_approval", gameTime.Add(-4*24*time.Hour), nil)
							clock.SetTime(gameTime.Add(-3 * 24 * time.Hour))
						})

						It("re-arms the alarm at Tuesday 6am, which is overdue", func() {
							boot()
							Ω(disco.GetSnapshot()).Should(HaveState(StatePending))
							Ω(disco.GetSnapshot().NextEvent).Should(BeOn(time.Tuesday, 6, testConfig.Offset))
							Ω(disco.GetSnapshot().NextEvent).Should(BeTemporally("<", clock.Time()))
							outbox.Clear()
							clock.Fire()
							Eventually(disco.GetSnapshot).Should(HaveState(StatePlanSent))
							Ω(le()).Should(HaveSubject("Plan Saturday " + gameDate))
						})
					})

					Context("and is in no_invite_sent, because the boss cancelled the week", func() {
						BeforeEach(func() {
							putLegacy("no_invite_sent", gameTime.Add(2*time.Hour), nil)
							clock.SetTime(gameTime.Add(-3 * 24 * time.Hour))
						})

						It("loads as no_game_sent rather than un-cancelling the week", func() {
							boot()
							Ω(disco.GetSnapshot()).Should(HaveState(StateNoGameSent))
							Ω(disco.GetSnapshot().NextEvent).Should(BeOn(time.Saturday, 12, testConfig.Offset))
							Ω(le()).Should(HaveText(ContainSubstring("Current State: no game sent")))

							outbox.Clear()
							clock.Fire()
							Eventually(disco.GetSnapshot).Should(HaveState(StatePending))
							Ω(outbox.Emails()).Should(BeEmpty())
						})
					})

					Context("and is in a state after the invitation went out", func() {
						BeforeEach(func() {
							putLegacy("requested_game_on_approval", thursdayCall(), players)
							clock.SetTime(thursdayCall().Add(-time.Hour))
						})

						It("keeps counting players, since it was a poll week", func() {
							boot()
							Ω(disco.GetSnapshot()).Should(HaveState(StateRequestedGameOnApproval))
							Ω(disco.GetSnapshot()).Should(HavePoll(true))
							Ω(disco.GetSnapshot().LastBadgerAt).Should(BeZero())
							Ω(disco.GetSnapshot()).Should(HaveCount(8))
							Ω(le()).Should(HaveText(ContainSubstring("onsijoe@gmail.com: 6")))
						})
					})
				})

				Describe("if the backup is from when the badger was an ask", func() {
					putBadgerBlob := func(state string, count int) {
						put(SaturdayDiscoSnapshot{
							State:        SaturdayDiscoState(state),
							Participants: Participants{Participant{Address: playerEmail, Count: count}},
							BossGUID:     "existing-guid",
							Poll:         true,
							T:            gameTime,
							NextEvent:    thursdayCall().Add(4 * time.Hour),
						})
					}

					DescribeTable("it loads as awaiting_call and checks for quorum on Friday morning",
						func(state string, count int, expectedState SaturdayDiscoState, expectedSubject string) {
							putBadgerBlob(state, count)
							clock.SetTime(thursdayCall().Add(time.Hour))
							boot()
							Ω(disco.GetSnapshot()).Should(HaveState(StateAwaitingCall))
							Ω(disco.GetSnapshot()).Should(HavePoll(true))
							Ω(disco.GetSnapshot().LastBadgerAt).Should(BeZero())
							Ω(disco.GetSnapshot().NextEvent).Should(BeOn(time.Friday, 6, testConfig.Offset))
							Ω(fetch().State).Should(Equal(StateAwaitingCall))
							Ω(le()).Should(HaveText(ContainSubstring("Current State: awaiting call")))

							outbox.Clear()
							fire(expectedState)
							Ω(clock.Time()).Should(BeOn(time.Friday, 6, testConfig.Offset))
							Ω(le()).Should(HaveSubject(expectedSubject))
							Ω(le()).Should(BeSentTo(conf.BossEmail))
						},
						Entry("requested_badger_approval, short", "requested_badger_approval", 7, StateRequestedNoGameApproval, "Can I call NO GAME?"),
						Entry("badger_sent, at quorum", "badger_sent", 8, StateRequestedGameOnApproval, "Can I call GAME ON?"),
						Entry("badger_not_sent, short", "badger_not_sent", 7, StateRequestedNoGameApproval, "Can I call NO GAME?"),
					)

					It("arms an alarm that is already overdue when Friday 6am has passed", func() {
						putBadgerBlob("badger_sent", 7)
						clock.SetTime(fridayCall().Add(time.Hour))
						boot()
						Ω(disco.GetSnapshot()).Should(HaveState(StateAwaitingCall))
						Ω(disco.GetSnapshot().NextEvent).Should(BeTemporally("<", clock.Time()))

						outbox.Clear()
						fire(StateRequestedNoGameApproval)
						Ω(le()).Should(HaveSubject("Can I call NO GAME?"))
					})
				})
			})

			Describe("emails that arrive", func() {
				Describe("in a week without a poll", func() {
					It("never asks the interpreter, never forwards, and never counts", func() {
						interpreter.SetCommand(Command{CommandType: CommandPlayerSetCount, Count: 2})
						handleIncomingEmail(mail.E().WithFrom(playerEmail).WithTo(conf.SaturdayDiscoList).WithSubject("hey").WithBody("I'm in!"))
						Consistently(interpreter.GetEmails).Should(BeEmpty())
						Ω(outbox.Emails()).Should(BeEmpty())
						Ω(disco.GetSnapshot()).Should(HaveCount(0))
					})

					It("ignores them in plan_sent, too", func() {
						fire(StatePlanSent)
						outbox.Clear()
						interpreter.SetCommand(Command{CommandType: CommandPlayerSetCount, Count: 2})
						handleIncomingEmail(mail.E().WithFrom(playerEmail).WithTo(conf.SaturdayDiscoList).WithSubject("hey").WithBody("I'm in!"))
						Consistently(interpreter.GetEmails).Should(BeEmpty())
						Ω(outbox.Emails()).Should(BeEmpty())
						Ω(disco.GetSnapshot()).Should(HaveCount(0))
					})
				})

				Describe("in a poll week", func() {
					BeforeEach(func() {
						startPoll()
						setCount(playerEmail, 1)
						outbox.Clear()
					})

					It("allows players to register themselves, forwarding the e-mail to the boss with the dashboard link", func() {
						interpreter.SetCommand(Command{CommandType: CommandPlayerSetCount, Count: 2})
						handleIncomingEmail(mail.E().WithFrom(playerEmail).WithTo(conf.SaturdayDiscoEmail, conf.SaturdayDiscoList, mail.EmailAddress("brother@example.com")).WithSubject("hey").WithBody("My brother's joining too!"))

						Eventually(disco.GetSnapshot).Should(HaveCount(2))
						Ω(interpreter.GetMostRecentCount()).Should(Equal(1)) //the interpreter is told the sender's current count
						Ω(le()).Should(HaveSubject("Fwd: hey"))
						Ω(le()).Should(BeSentTo(conf.BossEmail))
						Ω(le()).Should(HaveText(ContainSubstring("I've set the player's count to 2.")))
						Ω(le()).Should(HaveText(ContainSubstring(bossURL())))
						Ω(le()).Should(HaveText(Not(ContainSubstring("/set"))))
						Ω(le()).Should(HaveHTML(ContainSubstring(`<a href="` + bossURL() + `" target="_blank">`)))
					})

					It("keeps every player email on the participant", func() {
						interpreter.SetCommand(Command{CommandType: CommandPlayerSetCount, Count: 2})
						first := handleIncomingEmail(mail.E().WithFrom(playerEmail).WithTo(conf.SaturdayDiscoList).WithSubject("hey").WithBody("in +1"))
						Eventually(disco.GetSnapshot).Should(HaveCount(2))
						interpreter.SetCommand(Command{CommandType: CommandPlayerSetCount, Count: 0})
						second := handleIncomingEmail(mail.E().WithFrom(playerEmail).WithTo(conf.SaturdayDiscoList).WithSubject("hey").WithBody("never mind"))
						Eventually(disco.GetSnapshot).Should(HaveCount(0))

						participants := disco.GetSnapshot().Participants
						Ω(participants).Should(HaveLen(1))
						Ω(participants[0].RelevantEmails).Should(HaveLen(2))
						Ω([]string{participants[0].RelevantEmails[0].MessageID, participants[0].RelevantEmails[1].MessageID}).Should(ConsistOf(first.MessageID, second.MessageID))
					})

					It("does nothing when disco is unsure it's a command", func() {
						interpreter.SetCommand(Command{CommandType: CommandPlayerIgnore})
						handleIncomingEmail(mail.E().WithFrom(playerEmail).WithTo(conf.SaturdayDiscoList).WithSubject("hey").WithBody("Make me a bagel."))
						Eventually(interpreter.GetEmails).Should(HaveLen(1))
						Consistently(le).Should(BeZero())
						Ω(disco.GetSnapshot()).Should(HaveCount(1))
					})

					It("notifies the boss when interpreting an email fails", func() {
						interpreter.SetError(fmt.Errorf("boom"))
						handleIncomingEmail(mail.E().WithFrom(playerEmail).WithTo(conf.SaturdayDiscoList).WithSubject("hey").WithBody("I'm in!"))

						Eventually(le).Should(HaveSubject("Fwd: hey"))
						Ω(le()).Should(BeSentTo(conf.BossEmail))
						Ω(le()).Should(HaveText(ContainSubstring("I got an error while processing this email:\nboom")))
						Ω(le()).Should(HaveText(ContainSubstring(bossURL())))
						Ω(le()).Should(HaveHTML(""))
					})

					It("completely ignores e-mails from disco itself", func() {
						interpreter.SetCommand(Command{CommandType: CommandPlayerSetCount, Count: 2})
						handleIncomingEmail(mail.E().WithFrom(conf.SaturdayDiscoEmail).WithTo(conf.SaturdayDiscoList).WithSubject("hey").WithBody("Is the game on?"))
						Consistently(interpreter.GetEmails).Should(BeEmpty())
						Consistently(le).Should(BeZero())
					})

					It("completely ignores e-mails from the boss, even ones that used to be commands", func() {
						interpreter.SetCommand(Command{CommandType: CommandPlayerSetCount, Count: 2})
						handleIncomingEmail(mail.E().WithFrom(conf.BossEmail).WithTo(conf.SaturdayDiscoEmail).WithSubject("hey").WithBody("/set onsijoe@gmail.com 3"))
						handleIncomingEmail(mail.E().WithFrom(conf.BossEmail).WithTo(conf.SaturdayDiscoList, conf.SaturdayDiscoEmail).WithSubject("hey").WithBody("/game-on"))
						Consistently(interpreter.GetEmails).Should(BeEmpty())
						Consistently(le).Should(BeZero())
						Ω(disco.GetSnapshot()).Should(HaveCount(1))
						Ω(disco.GetSnapshot()).Should(HaveState(StateInviteSent))
					})

					It("keeps counting players while paused", func() {
						Ω(dash(DashboardCommand{CommandType: DashboardPause})).Should(Succeed())
						interpreter.SetCommand(Command{CommandType: CommandPlayerSetCount, Count: 3})
						handleIncomingEmail(mail.E().WithFrom(mail.EmailAddress("other@example.com")).WithTo(conf.SaturdayDiscoList).WithSubject("hey").WithBody("in +2"))
						Eventually(disco.GetSnapshot).Should(HaveCount(4))
					})
				})

				Describe("when a reset lands between interpreting an email and acting on it", Label("custom-disco"), func() {
					BeforeEach(func() {
						resetting := &resettingInterpreter{}
						var err error
						disco, err = NewSaturdayDisco(conf, GinkgoWriter, clock, outbox, resetting, forecaster, db)
						Ω(err).ShouldNot(HaveOccurred())
						DeferCleanup(disco.Stop)
						resetting.disco = disco
						startPoll()
						outbox.Clear()
					})

					It("ignores the count", func() {
						handleIncomingEmail(mail.E().WithFrom(playerEmail).WithTo(conf.SaturdayDiscoList).WithSubject("hey").WithBody("in"))
						Eventually(disco.GetSnapshot).Should(HavePoll(false))
						Consistently(disco.GetSnapshot).Should(HaveCount(0))
						Ω(outbox.Emails()).Should(BeEmpty())
					})
				})

				Describe("when the same e-mail is received twice (which can happen when disco gets an e-mail directly *and* via the mailing list)", func() {
					BeforeEach(func() {
						startPoll()
						interpreter.SetCommand(Command{CommandType: CommandPlayerSetCount, Count: 2})
						outbox.Clear()
					})

					It("reports the processed message IDs in the snapshot", func() {
						message := handleIncomingEmail(mail.E().WithFrom(playerEmail).WithTo(conf.SaturdayDiscoList).WithSubject("hey").WithBody("in +1"))
						Eventually(disco.GetSnapshot).Should(HaveField("ProcessedEmailIDs", ConsistOf(message.MessageID)))
					})

					It("only runs once", func() {
						message := handleIncomingEmail(mail.E().WithFrom(playerEmail).WithTo(conf.SaturdayDiscoList).WithSubject("hey").WithBody("in +1"))
						Eventually(disco.GetSnapshot).Should(HaveCount(2))
						interpreter.SetCommand(Command{CommandType: CommandPlayerSetCount, Count: 1})
						handleIncomingEmail(mail.E().WithFrom(playerEmail).WithTo(conf.SaturdayDiscoList).WithSubject("hey").WithBody("actually just me")) //some other message
						Eventually(disco.GetSnapshot).Should(HaveCount(1))

						disco.HandleIncomingEmail(message) //now the original message comes back
						Eventually(interpreter.GetEmails).Should(HaveLen(3))
						Consistently(disco.GetSnapshot).Should(HaveCount(1))
						Ω(outbox.Emails()).Should(HaveLen(2)) // only two forwards were sent

						Ω(dash(DashboardCommand{CommandType: DashboardReset})).Should(Succeed()) //when a reset occurs...
						Ω(disco.GetSnapshot()).Should(HaveField("ProcessedEmailIDs", BeEmpty()))
						startPoll()
						disco.HandleIncomingEmail(message) //...we clear the cache
						Eventually(disco.GetSnapshot).Should(HaveCount(1))
					})
				})

				Describe("when e-mails carry no message ID", func() {
					BeforeEach(func() {
						startPoll()
						interpreter.SetCommand(Command{CommandType: CommandPlayerSetCount, Count: 1})
					})

					It("processes every one of them: an empty ID is not a duplicate", func() {
						disco.HandleIncomingEmail(mail.E().WithFrom(playerEmail).WithTo(conf.SaturdayDiscoList).WithSubject("hey").WithBody("in"))
						Eventually(disco.GetSnapshot).Should(HaveCount(1))
						disco.HandleIncomingEmail(mail.E().WithFrom("other@example.com").WithTo(conf.SaturdayDiscoList).WithSubject("hey").WithBody("in"))
						Eventually(disco.GetSnapshot).Should(HaveCount(2))
						disco.HandleIncomingEmail(mail.E().WithFrom("third@example.com").WithTo(conf.SaturdayDiscoList).WithSubject("hey").WithBody("in"))
						Eventually(disco.GetSnapshot).Should(HaveCount(3))
						Ω(disco.GetSnapshot().ProcessedEmailIDs).Should(BeEmpty())
					})

					It("still processes dashboard commands", func() {
						setCount("one@example.com", 2)
						setCount("two@example.com", 3)
						Ω(disco.GetSnapshot()).Should(HaveCount(5))
						Ω(disco.GetSnapshot().ProcessedEmailIDs).Should(BeEmpty())
					})
				})
			})

			Describe("signing up from the web", func() {
				const jane = mail.EmailAddress("jane@example.com")
				signUp := func(name string, email string, count int) error {
					GinkgoHelper()
					_, _, err := disco.HandlePlayerSignUp(name, email, count)
					return err
				}
				saved := func() SaturdayDiscoSnapshot {
					GinkgoHelper()
					data, err := db.FetchObject(KEY)
					Ω(err).ShouldNot(HaveOccurred())
					var snapshot SaturdayDiscoSnapshot
					Ω(json.Unmarshal(data, &snapshot)).Should(Succeed())
					return snapshot
				}

				Describe("in a week without a poll", func() {
					It("refuses, changing nothing", func() {
						Ω(signUp("Jane Player", "jane@example.com", 2)).Should(MatchError("There's no sign-up this week"))
						Ω(disco.GetSnapshot().Participants).Should(BeEmpty())
						Consistently(outbox.Emails).Should(BeEmpty())
					})

					It("says the game is off once the boss calls it off", func() {
						Ω(dash(DashboardCommand{CommandType: DashboardNoGame})).Should(Succeed())
						Ω(signUp("Jane Player", "jane@example.com", 2)).Should(MatchError("This week's game has been called off"))
					})
				})

				Describe("in a poll week", func() {
					BeforeEach(func() {
						startPoll()
						outbox.Clear()
					})

					It("counts the player, backs up, and tells the boss", func() {
						player, data, err := disco.HandlePlayerSignUp("Jane Player", "jane@example.com", 2)
						Ω(err).ShouldNot(HaveOccurred())
						Ω(player).Should(Equal(Player{Name: "Jane Player", Email: "jane@example.com"}))
						Ω(data.Participants.Count()).Should(Equal(2))
						Ω(disco.GetSnapshot()).Should(HaveParticipantWithCount(jane, 2))
						Ω(disco.GetSnapshot().Participants[0].Address).Should(Equal(mail.EmailAddress("Jane Player <jane@example.com>")))
						Ω(saved().Participants).Should(Equal(disco.GetSnapshot().Participants))

						Eventually(outbox.Emails).Should(HaveLen(1))
						Ω(le()).Should(HaveSubject("Jane Player: 2 for Saturday " + gameDate))
						Ω(le()).Should(BeFrom(conf.SaturdayDiscoEmail))
						Ω(le()).Should(BeSentTo(conf.BossEmail))
						Ω(le()).Should(HaveText(ContainSubstring("Jane Player (jane@example.com) is in for 2.")))
						Ω(le()).Should(HaveText(ContainSubstring(bossURL())))
						Ω(le()).Should(HaveText(ContainSubstring("jane@example.com: 2")))
						Ω(le()).Should(HaveText(ContainSubstring("Disco 🪩")))
						Ω(le()).Should(HaveHTML(ContainSubstring(`<a href="` + bossURL() + `"`)))
					})

					It("changes an existing count, and takes it to zero", func() {
						Ω(signUp("Jane Player", "jane@example.com", 2)).Should(Succeed())
						Eventually(outbox.Emails).Should(HaveLen(1))

						Ω(signUp("Jane Player", "JANE@example.com", 3)).Should(Succeed())
						Ω(disco.GetSnapshot().Participants).Should(HaveLen(1))
						Ω(disco.GetSnapshot()).Should(HaveCount(3))
						Eventually(outbox.Emails).Should(HaveLen(2))
						Ω(le()).Should(HaveSubject("Jane Player: 3 for Saturday " + gameDate))

						Ω(signUp("Jane Player", "jane@example.com", 0)).Should(Succeed())
						Ω(disco.GetSnapshot()).Should(HaveCount(0))
						Ω(saved().Participants.Count()).Should(Equal(0))
						Eventually(outbox.Emails).Should(HaveLen(3))
						Ω(le()).Should(HaveSubject("Jane Player can't make it Saturday " + gameDate))
						Ω(le()).Should(HaveText(ContainSubstring("Jane Player (jane@example.com) can't make it.")))
					})

					It("changes the count of a player who signed up by e-mail", func() {
						setCount("Jane Player <Jane@Example.com>", 1)
						Ω(signUp("Jane Player", "jane@example.com", 4)).Should(Succeed())
						Ω(disco.GetSnapshot().Participants).Should(HaveLen(1))
						Ω(disco.GetSnapshot()).Should(HaveCount(4))
					})

					It("succeeds without an e-mail when the count is the same", func() {
						Ω(signUp("Jane Player", "jane@example.com", 2)).Should(Succeed())
						Eventually(outbox.Emails).Should(HaveLen(1))
						outbox.Clear()

						Ω(signUp("Jane Player", "jane@example.com", 2)).Should(Succeed())
						Ω(signUp("Bob", "bob@example.com", 0)).Should(Succeed())
						Consistently(outbox.Emails).Should(BeEmpty())
						Ω(disco.GetSnapshot()).Should(HaveCount(2))
					})

					It("accepts the largest count", func() {
						Ω(signUp("Jane Player", "jane@example.com", 20)).Should(Succeed())
						Ω(disco.GetSnapshot()).Should(HaveCount(20))
					})

					DescribeTable("refusing, changing nothing",
						func(name string, email string, count int, reason string) {
							setCount("jane@example.com", 1)
							before := saved()
							Ω(signUp(name, email, count)).Should(MatchError(reason))
							Ω(disco.GetSnapshot()).Should(HaveCount(1))
							Ω(disco.GetSnapshot().Participants).Should(HaveLen(1))
							Ω(saved()).Should(Equal(before))
							Consistently(outbox.Emails).Should(BeEmpty())
						},
						Entry("a negative count", "Jane", "jane@example.com", -1, "Please pick a number from 0 to 20"),
						Entry("too big a count", "Jane", "jane@example.com", 21, "Please pick a number from 0 to 20"),
						Entry("no name", "", "jane@example.com", 2, "Please tell us your name"),
						Entry("a name with nothing left once cleaned", "<<**>> .-'", "jane@example.com", 2, "Please tell us your name"),
						Entry("no address", "Jane", "", 2, "That doesn't look like an e-mail address"),
						Entry("no domain", "Jane", "jane", 2, "That doesn't look like an e-mail address"),
						Entry("no dot", "Jane", "jane@localhost", 2, "That doesn't look like an e-mail address"),
						Entry("two addresses", "Jane", "jane@example.com, eve@example.com", 2, "That doesn't look like an e-mail address"),
						Entry("a second address on another line", "Jane", "jane@example.com\nBcc: eve@example.com", 2, "That doesn't look like an e-mail address"),
						Entry("a named address", "Jane", "Eve <eve@example.com>", 2, "That doesn't look like an e-mail address"),
						Entry("markup", "Jane", "<b>@example.com", 2, "That doesn't look like an e-mail address"),
						Entry("an endless address", "Jane", strings.Repeat("a", 250)+"@example.com", 2, "That doesn't look like an e-mail address"),
					)

					DescribeTable("cleaning up names",
						func(name string, cleaned string) {
							player, _, err := disco.HandlePlayerSignUp(name, " jane@example.com ", 1)
							Ω(err).ShouldNot(HaveOccurred())
							Ω(player).Should(Equal(Player{Name: cleaned, Email: "jane@example.com"}))
							address := disco.GetSnapshot().Participants[0].Address
							Ω(address).Should(Equal(mail.EmailAddress(cleaned + " <jane@example.com>")))
							Ω(address.Address()).Should(Equal("jane@example.com"))
						},
						Entry(nil, "O'Brien", "O'Brien"),
						Entry(nil, "Shaun O’Brien", "Shaun O’Brien"),
						Entry(nil, "José Núñez", "José Núñez"),
						Entry(nil, "Mary-Jane J. Watson", "Mary-Jane J. Watson"),
						Entry(nil, "  Jane \t  Player  ", "Jane Player"),
						Entry("markdown", "**Jane** _P_ `x` # [a](http://evil.com)", "Jane P x ahttpevil.com"),
						Entry("HTML", `<img src="x" onerror=alert(1)>Jane &amp;`, "img srcx onerroralert1Jane amp"),
						Entry("newlines", "Jane\r\n\r\n# Game off", "Jane Game off"),
						Entry("a second address", "Jane <eve@evil.com>, Bob", "Jane eveevil.com Bob"),
						Entry("control and direction characters", "Ja\x00ne\u202e Player\u200b", "Jane Player"),
						Entry("an endless name", strings.Repeat("é", 150), strings.Repeat("é", 100)),
					)

					It("keeps a player's markup out of the e-mail to the list", func() {
						Ω(signUp("[*Jane*](http://evil.com)", "jane@example.com", 1)).Should(Succeed())
						Eventually(outbox.Emails).Should(HaveLen(1))
						Ω(dash(DashboardCommand{CommandType: DashboardBadger})).Should(Succeed())
						Ω(le()).Should(HaveHTML(Not(ContainSubstring(`href="http://evil.com"`))))
						Ω(le()).Should(HaveHTML(Not(ContainSubstring("<em>"))))
						Ω(le()).Should(HaveText(ContainSubstring("1 player\nJanehttpevil.Com\n")))
					})

					It("still takes sign-ups once game on has gone out", func() {
						Ω(dash(DashboardCommand{CommandType: DashboardGameOn})).Should(Succeed())
						Ω(signUp("Jane Player", "jane@example.com", 2)).Should(Succeed())
						Ω(disco.GetSnapshot()).Should(And(HaveState(StateGameOnSent), HaveCount(2)))
					})

					It("refuses once no game has gone out", func() {
						Ω(dash(DashboardCommand{CommandType: DashboardNoGame})).Should(Succeed())
						outbox.Clear()
						Ω(signUp("Jane Player", "jane@example.com", 2)).Should(MatchError("This week's game has been called off"))
						Ω(disco.GetSnapshot()).Should(HaveCount(0))
						Consistently(outbox.Emails).Should(BeEmpty())
					})

					It("still succeeds when the e-mail to the boss fails", func() {
						outbox.SetError(fmt.Errorf("smtp is down"))
						Ω(signUp("Jane Player", "jane@example.com", 2)).Should(Succeed())
						Eventually(outbox.Emails).Should(HaveLen(1))
						Ω(disco.GetSnapshot()).Should(And(HaveState(StateInviteSent), HaveCount(2)))
						Ω(saved().Participants.Count()).Should(Equal(2))
					})

					It("keeps the player link when the boss resets the week, so links already sent still work", func() {
						guid := disco.GetSnapshot().PlayerGUID
						Ω(dash(DashboardCommand{CommandType: DashboardReset})).Should(Succeed())
						Ω(disco.GetSnapshot().PlayerGUID).Should(Equal(guid))
						Ω(saved().PlayerGUID).Should(Equal(guid))
					})

					It("starts a new player link with the new week", func() {
						guid := disco.GetSnapshot().PlayerGUID
						Ω(dash(DashboardCommand{CommandType: DashboardNoGame})).Should(Succeed())
						fire(StatePending)
						Ω(disco.GetSnapshot().PlayerGUID).ShouldNot(Or(BeEmpty(), Equal(guid)))
					})
				})

				Describe("when saving or e-mailing is slow", Label("custom-disco"), func() {
					var slowDB *gatedDB
					var slowOutbox *gatedOutbox

					signingUp := func(name string, email string) chan error {
						done := make(chan error, 1)
						go func() {
							defer GinkgoRecover()
							done <- signUp(name, email, 2)
						}()
						return done
					}

					BeforeEach(func() {
						slowDB = &gatedDB{FakeS3DB: db}
						slowOutbox = &gatedOutbox{FakeOutbox: outbox}
						var err error
						disco, err = NewSaturdayDisco(conf, GinkgoWriter, clock, slowOutbox, interpreter, forecaster, slowDB)
						Ω(err).ShouldNot(HaveOccurred())
						DeferCleanup(disco.Stop)
						startPoll()
						outbox.Clear()
					})

					It("doesn't reply until the sign-up is backed up", func() {
						release := slowDB.gate.shut()
						done := signingUp("Jane Player", "jane@example.com")
						Consistently(done).ShouldNot(Receive())
						release()
						Eventually(done).Should(Receive(BeNil()))
						Ω(saved().Participants.Count()).Should(Equal(2))
					})

					It("never keeps a player waiting on the e-mail to the boss", func() {
						release := slowOutbox.gate.shut()
						Eventually(signingUp("Jane Player", "jane@example.com")).Should(Receive(BeNil()))
						Eventually(signingUp("Bob Player", "bob@example.com")).Should(Receive(BeNil()))
						Ω(outbox.Emails()).Should(BeEmpty())
						release()
						Eventually(outbox.Emails).Should(HaveLen(2))
					})
				})
			})

			Describe("the dashboard commands", func() {
				It("refuses an unknown command and changes nothing", func() {
					err := dash(DashboardCommand{CommandType: "floop"})
					Ω(err).Should(MatchError(ContainSubstring("unknown command")))
					Ω(disco.GetSnapshot()).Should(HaveState(StatePending))
					Ω(outbox.Emails()).Should(BeEmpty())
				})

				Describe("running a poll", func() {
					It("sends the invitation to the list right away, with the boss' message on top, and starts the poll", func() {
						setMessage(EmailInvitation, "Lets **GO!**")
						startPoll()
						Ω(le()).Should(HaveSubject("Saturday Bible Park Frisbee " + gameDate + testConfig.NewTime))
						Ω(le()).Should(BeFrom(conf.SaturdayDiscoEmail))
						Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
						Ω(le()).Should(HaveText(HavePrefix("🥏 Who’s in?\nSaturday " + gameDate)))
						Ω(le()).Should(HaveText(ContainSubstring(gameTime.Format("3:04pm"))))
						Ω(le()).Should(HaveText(MatchRegexp(`(?s)mph\n\nLets GO!\n\nWhere: `)))
						Ω(le()).Should(HaveText(ContainSubstring("Where: James Bible Park")))
						Ω(le()).Should(HaveText(ContainSubstring("Weather Forecast: 🌤️ Partly Cloud: 😎 72ºF | 💧 10% | 💨 8 mph")))
						Ω(le()).Should(HaveHTML(ContainSubstring("Lets <strong>GO!</strong>")))
						Ω(le()).Should(HaveHTML(MatchRegexp(`<a href="https://maps.app.goo.gl/P1vm2nkZdYLGZbxb9" [^>]*>James Bible Park</a>`)))
						Ω(disco.GetSnapshot()).Should(HaveState(StateInviteSent))
						Ω(disco.GetSnapshot()).Should(HavePoll(true))
						Ω(outbox.Emails()).Should(HaveLen(1))
					})

					It("offers one-tap sign-up links, and still takes replies", func() {
						startPoll()
						expectSignUpLinks(le(), disco.GetSnapshot().PlayerGUID, "Saturday Bible Park Frisbee "+gameDate+testConfig.NewTime)
					})

					It("checks for quorum on Thursday at 2pm when it runs before then", func() {
						startPoll()
						clock.Fire()
						Ω(clock.Time()).Should(BeOn(time.Thursday, 14, testConfig.Offset))
					})

					It("works once the plan has been sent", func() {
						fire(StatePlanSent)
						outbox.Clear()
						startPoll()
						Ω(le()).Should(HaveSubject("Saturday Bible Park Frisbee " + gameDate + testConfig.NewTime))
						Ω(disco.GetSnapshot()).Should(HaveState(StateInviteSent))
						Ω(disco.GetSnapshot()).Should(HavePoll(true))
						clock.Fire()
						Ω(clock.Time()).Should(BeOn(time.Thursday, 14, testConfig.Offset))
					})

					It("skips the Thursday check when it runs at Thursday 2pm or later, and waits for the Friday call", func() {
						fire(StatePlanSent)
						clock.SetTime(thursdayCall())
						outbox.Clear()
						startPoll()
						Ω(le()).Should(HaveSubject("Saturday Bible Park Frisbee " + gameDate + testConfig.NewTime))
						Ω(outbox.Emails()).Should(HaveLen(1))
						Ω(disco.GetSnapshot()).Should(HaveState(StateAwaitingCall))
						Ω(disco.GetSnapshot()).Should(HavePoll(true))
						clock.Fire()
						Ω(clock.Time()).Should(BeOn(time.Friday, 6, testConfig.Offset))
					})

					It("still gets the Thursday check when it runs just before Thursday 2pm", func() {
						fire(StatePlanSent)
						clock.SetTime(thursdayCall().Add(-time.Minute))
						startPoll()
						Ω(disco.GetSnapshot()).Should(HaveState(StateInviteSent))
					})

					It("asks about game on or no game on Friday after a late poll", func() {
						fire(StatePlanSent)
						clock.SetTime(thursdayCall().Add(time.Hour))
						startPoll()
						setCount("onsijoe@gmail.com", 8)
						outbox.Clear()
						fire(StateRequestedGameOnApproval)
						Ω(clock.Time()).Should(BeOn(time.Friday, 6, testConfig.Offset))
						Ω(le()).Should(HaveSubject("Can I call GAME ON?"))
						Ω(le()).Should(BeSentTo(conf.BossEmail))
					})

					It("is refused once the Friday call has gone out, and sends nothing", func() {
						fire(StatePlanSent)
						fire(StateGameOnSent)
						outbox.Clear()
						err := dash(DashboardCommand{CommandType: DashboardRunPoll})
						Ω(err).Should(MatchError(ContainSubstring("too late to run a poll")))
						Ω(disco.GetSnapshot()).Should(HaveState(StateGameOnSent))
						Ω(disco.GetSnapshot()).Should(HavePoll(false))
						Ω(outbox.Emails()).Should(BeEmpty())
					})

					It("is refused when a poll is already running or Disco is paused", func() {
						startPoll()
						outbox.Clear()
						Ω(dash(DashboardCommand{CommandType: DashboardRunPoll})).Should(MatchError(ContainSubstring("too late to run a poll")))
						Ω(dash(DashboardCommand{CommandType: DashboardPause})).Should(Succeed())
						Ω(dash(DashboardCommand{CommandType: DashboardRunPoll})).Should(MatchError(ContainSubstring("too late to run a poll")))
						Ω(outbox.Emails()).Should(BeEmpty())
					})

					It("changes nothing when the invitation fails to send", func() {
						outbox.SetError(fmt.Errorf("boom"))
						err := dash(DashboardCommand{CommandType: DashboardRunPoll})
						Ω(err).Should(MatchError(ContainSubstring("boom")))
						Ω(disco.GetSnapshot()).Should(HaveState(StatePending))
						Ω(disco.GetSnapshot()).Should(HavePoll(false))

						outbox.SetError(nil)
						startPoll()
						Ω(disco.GetSnapshot()).Should(HaveState(StateInviteSent))
						Ω(disco.GetSnapshot()).Should(HavePoll(true))
					})
				})

				Describe("calling game on and no game", func() {
					inPlanSent := func() { fire(StatePlanSent) }
					inInviteSent := func() { startPoll(); setCount(playerEmail, 7); setCount("onsijoe@gmail.com", 1) }
					inAwaitingCall := func() { startPoll(); setCount(playerEmail, 7); fire(StateAwaitingCall) }
					inGameOnAsk := func() {
						startPoll()
						setCount(playerEmail, 8)
						fire(StateAwaitingCall)
						fire(StateRequestedGameOnApproval)
					}
					inNoGameAsk := func() {
						startPoll()
						setCount(playerEmail, 7)
						fire(StateAwaitingCall)
						fire(StateRequestedNoGameApproval)
					}
					expectedTotal := func() string {
						if count := disco.GetSnapshot().Participants.Count(); count < 8 {
							return fmt.Sprintf("%d players\n", count)
						}
						return "8 players 🎉\n"
					}
					inPaused := func() { Ω(dash(DashboardCommand{CommandType: DashboardPause})).Should(Succeed()) }

					DescribeTable("game on now",
						func(prepare func(), poll bool) {
							prepare()
							outbox.Clear()
							setMessage(EmailGameOn, "LETS **GO**")
							Ω(dash(DashboardCommand{CommandType: DashboardGameOn})).Should(Succeed())
							Ω(disco.GetSnapshot()).Should(HaveState(StateGameOnSent))
							Ω(outbox.Emails()).Should(HaveLen(1))
							Ω(le()).Should(HaveSubject("GAME ON THIS SATURDAY! " + gameDate + testConfig.NewTime))
							Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
							Ω(le()).Should(HaveText(HavePrefix("🎉 GAME ON!\nSaturday " + gameDate)))
							Ω(le()).Should(HaveText(MatchRegexp(`(?s)mph\n\nLETS GO\n\nWhere: `)))
							Ω(le()).Should(HaveHTML(ContainSubstring("LETS <strong>GO</strong>")))
							if poll {
								Ω(le()).Should(HaveText(ContainSubstring(expectedTotal())))
								Ω(le()).Should(HaveText(ContainSubstring("\nplayer (")))
							} else {
								Ω(le()).Should(HaveNoCounts())
							}
							clock.Fire()
							Ω(clock.Time()).Should(BeOn(time.Saturday, 6, testConfig.Offset))
						},
						Entry("from pending, in a week with no poll", func() {}, false),
						Entry("from plan_sent", inPlanSent, false),
						Entry("from invite_sent, in a poll week", inInviteSent, true),
						Entry("from awaiting_call", inAwaitingCall, true),
						Entry("from a game on ask", inGameOnAsk, true),
						Entry("from a no game ask", inNoGameAsk, true),
						Entry("from paused, in a week with no poll", inPaused, false),
					)

					DescribeTable("no game now",
						func(prepare func(), poll bool) {
							prepare()
							outbox.Clear()
							setMessage(EmailNoGame, "TOO MUCH **SNOW**")
							Ω(dash(DashboardCommand{CommandType: DashboardNoGame})).Should(Succeed())
							Ω(disco.GetSnapshot()).Should(HaveState(StateNoGameSent))
							Ω(outbox.Emails()).Should(HaveLen(1))
							Ω(le()).Should(HaveSubject("No Saturday Game This Week " + gameDate))
							Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
							Ω(le()).Should(HaveText(HavePrefix("😕 No game\nSaturday " + gameDate + "\n\nTOO MUCH SNOW\n\nWe’ll try again next week!\n\n")))
							Ω(le()).Should(HaveHTML(ContainSubstring("TOO MUCH <strong>SNOW</strong>")))
							if poll {
								Ω(le()).Should(HaveText(ContainSubstring(" players\nplayer (")))
								Ω(le()).Should(HaveText(ContainSubstring("missed your reply")))
							} else {
								Ω(le()).Should(HaveNoCounts())
							}
							clock.Fire()
							Eventually(disco.GetSnapshot).Should(HaveState(StatePending))
							Ω(clock.Time()).Should(BeOn(time.Saturday, 12, testConfig.Offset))
						},
						Entry("from pending, in a week with no poll", func() {}, false),
						Entry("from plan_sent", inPlanSent, false),
						Entry("from invite_sent, in a poll week", inInviteSent, true),
						Entry("from awaiting_call", inAwaitingCall, true),
						Entry("from a game on ask", inGameOnAsk, true),
						Entry("from paused, in a week with no poll", inPaused, false),
					)

					It("reports a failure to send without changing state", func() {
						fire(StatePlanSent)
						outbox.SetError(fmt.Errorf("boom"))
						Ω(dash(DashboardCommand{CommandType: DashboardGameOn})).Should(MatchError(ContainSubstring("boom")))
						Ω(dash(DashboardCommand{CommandType: DashboardNoGame})).Should(MatchError(ContainSubstring("boom")))
						Ω(disco.GetSnapshot()).Should(HaveState(StatePlanSent))
					})
				})

				Describe("pausing", func() {
					It("jumps to abort without sending any e-mail, and the next clock tick resets the system", func() {
						fire(StatePlanSent)
						outbox.Clear()
						Ω(dash(DashboardCommand{CommandType: DashboardPause})).Should(Succeed())
						Ω(disco.GetSnapshot()).Should(HaveState(StateAbort))
						clock.Fire()
						Ω(clock.Time()).Should(BeOn(time.Saturday, 12, testConfig.Offset))
						Eventually(disco.GetSnapshot).Should(HaveState(StatePending))
						Ω(outbox.Emails()).Should(BeEmpty())
					})

					It("stops the scheduled game on", func() {
						fire(StatePlanSent)
						Ω(dash(DashboardCommand{CommandType: DashboardPause})).Should(Succeed())
						outbox.Clear()
						clock.Fire()
						Eventually(disco.GetSnapshot).Should(HaveState(StatePending))
						Ω(outbox.Emails()).Should(BeEmpty())
					})

					It("is refused when already paused", func() {
						Ω(dash(DashboardCommand{CommandType: DashboardPause})).Should(Succeed())
						Ω(dash(DashboardCommand{CommandType: DashboardPause})).Should(MatchError(ContainSubstring("already paused")))
						Ω(disco.GetSnapshot()).Should(HaveState(StateAbort))
					})
				})

				Describe("resetting", func() {
					BeforeEach(func() {
						startPoll()
						setCount("onsijoe@gmail.com", 3)
						Ω(disco.GetSnapshot()).Should(HaveCount(3))
					})

					It("wipes the week, turns the poll off, and keeps the boss' link", func() {
						guid := disco.GetSnapshot().BossGUID
						Ω(dash(DashboardCommand{CommandType: DashboardReset})).Should(Succeed())
						Ω(disco.GetSnapshot()).Should(HaveState(StatePending))
						Ω(disco.GetSnapshot()).Should(HaveCount(0))
						Ω(disco.GetSnapshot()).Should(HavePoll(false))
						Ω(disco.GetSnapshot().BossGUID).Should(Equal(guid))

						clock.Fire()
						Ω(clock.Time()).Should(BeOn(time.Tuesday, 6, testConfig.Offset))
						Eventually(disco.GetSnapshot).Should(HaveState(StatePlanSent))
					})
				})

				Describe("setting counts", func() {
					It("is refused when there is no poll", func() {
						Ω(dash(DashboardCommand{CommandType: DashboardSetCount, EmailAddress: "onsijoe@gmail.com", Count: 2})).Should(MatchError(ContainSubstring("no poll")))
						Ω(disco.GetSnapshot()).Should(HaveCount(0))
					})

					Context("when there is a poll", func() {
						BeforeEach(func() {
							startPoll()
							outbox.Clear()
						})

						It("allows the boss to add players, silently", func() {
							setCount("Onsi Fakhouri <onsijoe@gmail.com>", 2)
							Ω(disco.GetSnapshot()).Should(HaveCount(2))
							Ω(disco.GetSnapshot()).Should(HaveParticipantWithCount("onsijoe@gmail.com", 2))
							Ω(outbox.Emails()).Should(BeEmpty())
						})

						It("allows the boss to set multiple players and change a player's count", func() {
							setCount("Onsi onsijoe@gmail.com", 2)
							setCount("player@example.com", 4)
							Ω(disco.GetSnapshot()).Should(HaveCount(6))

							setCount("Onsi Fakhouri <onsijoe@gmail.com>", 6)
							Ω(disco.GetSnapshot()).Should(HaveCount(10))
							Ω(disco.GetSnapshot()).Should(HaveParticipantWithCount("onsijoe@gmail.com", 6))
							Ω(disco.GetSnapshot()).Should(HaveParticipantWithCount("player@example.com", 4))
							Ω(disco.GetSnapshot().Participants[0].Address).Should(Equal(mail.EmailAddress("Onsi Fakhouri <onsijoe@gmail.com>"))) // we updated the name!

							setCount("player@example.com", 0)
							Ω(disco.GetSnapshot()).Should(HaveCount(6))
						})

						It("does not invent relevant emails for counts set on the dashboard", func() {
							setCount("player@example.com", 4)
							Ω(disco.GetSnapshot().Participants[0].RelevantEmails).Should(BeEmpty())
						})

						It("refuses a negative count and a missing address", func() {
							Ω(dash(DashboardCommand{CommandType: DashboardSetCount, EmailAddress: "onsijoe@gmail.com", Count: -1})).Should(MatchError(ContainSubstring("negative")))
							Ω(dash(DashboardCommand{CommandType: DashboardSetCount, EmailAddress: "  ", Count: 1})).Should(MatchError(ContainSubstring("address is required")))
							Ω(disco.GetSnapshot()).Should(HaveCount(0))
						})
					})
				})

				Describe("sending a badger", func() {
					const message = "We need **YOU**"

					badger := func() error {
						GinkgoHelper()
						if err := saveDraft(EmailBadger, scoreboard.Draft{Message: message}); err != nil {
							return err
						}
						return dash(DashboardCommand{CommandType: DashboardBadger})
					}

					It("offers one-tap sign-up links, and still takes replies", func() {
						startPoll()
						Ω(badger()).Should(Succeed())
						expectSignUpLinks(le(), disco.GetSnapshot().PlayerGUID, "Saturday Bible Park Frisbee "+gameDate+testConfig.NewTime)
					})

					DescribeTable("is allowed, emails the list, and changes neither the state nor the alarm",
						func(prepare func(), nextState SaturdayDiscoState) {
							prepare()
							before := disco.GetSnapshot()
							outbox.Clear()

							Ω(badger()).Should(Succeed())

							Ω(outbox.Emails()).Should(HaveLen(1))
							Ω(le()).Should(HaveSubject("Last Call! " + gameDate + testConfig.NewTime))
							Ω(le()).Should(BeFrom(conf.SaturdayDiscoEmail))
							Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
							Ω(le()).Should(HaveText(HavePrefix("📣 Last call!\n")))
							if needed := 8 - before.Participants.Count(); needed > 0 {
								Ω(le()).Should(HaveText(ContainSubstring("Last call!\nWe need %d more player", needed)))
							} else {
								Ω(le()).Should(HaveText(Not(ContainSubstring("We need 0"))))
							}
							Ω(le()).Should(HaveText(MatchRegexp(`(?s)mph\n\nWe need YOU\n\nWhere: `)))
							Ω(le()).Should(HaveText(ContainSubstring("missed your reply")))
							Ω(le()).Should(HaveText(MatchRegexp(`[78] players( 🎉)?\nplayer \([78]\)`)))
							Ω(le()).Should(HaveHTML(ContainSubstring("We need <strong>YOU</strong>")))
							Ω(disco.GetSnapshot()).Should(HaveState(before.State))
							Ω(disco.GetSnapshot().NextEvent).Should(BeTemporally("==", before.NextEvent))
							Ω(disco.GetSnapshot().LastBadgerAt).Should(BeTemporally("==", clock.Time()))

							outbox.Clear()
							fire(nextState)
						},
						Entry("before Thursday", func() { startPoll(); setCount(playerEmail, 7) }, StateAwaitingCall),
						Entry("in awaiting_call", func() { startPoll(); setCount(playerEmail, 7); fire(StateAwaitingCall) }, StateRequestedNoGameApproval),
						Entry("at the game on ask", func() {
							startPoll()
							setCount(playerEmail, 8)
							fire(StateAwaitingCall)
							fire(StateRequestedGameOnApproval)
						}, StateGameOnSent),
						Entry("at the no game ask", func() {
							startPoll()
							setCount(playerEmail, 7)
							fire(StateAwaitingCall)
							fire(StateRequestedNoGameApproval)
						}, StateNoGameSent),
						Entry("when paused", func() {
							startPoll()
							setCount(playerEmail, 7)
							Ω(dash(DashboardCommand{CommandType: DashboardPause})).Should(Succeed())
						}, StatePending),
					)

					It("can be sent any number of times, recording the time of the latest", func() {
						startPoll()
						Ω(disco.GetSnapshot().LastBadgerAt).Should(BeZero())
						outbox.Clear()

						Ω(badger()).Should(Succeed())
						first := clock.Time()
						Ω(disco.GetSnapshot().LastBadgerAt).Should(BeTemporally("==", first))

						clock.SetTime(first.Add(time.Hour))
						Ω(badger()).Should(Succeed())
						Ω(disco.GetSnapshot().LastBadgerAt).Should(BeTemporally("==", first.Add(time.Hour)))
						Ω(outbox.Emails()).Should(HaveLen(2))
						Ω(disco.GetSnapshot()).Should(HaveState(StateInviteSent))
					})

					It("is refused, sending nothing, when there is no poll", func() {
						Ω(badger()).Should(MatchError(ContainSubstring("no poll")))
						fire(StatePlanSent)
						outbox.Clear()
						Ω(badger()).Should(MatchError(ContainSubstring("no poll")))
						Ω(outbox.Emails()).Should(BeEmpty())
						Ω(disco.GetSnapshot().LastBadgerAt).Should(BeZero())
					})

					DescribeTable("is refused, sending nothing, once the call has gone out",
						func(prepare func(), state SaturdayDiscoState) {
							startPoll()
							setCount(playerEmail, 7)
							prepare()
							Ω(disco.GetSnapshot()).Should(HaveState(state))
							outbox.Clear()

							Ω(badger()).Should(MatchError(ContainSubstring("too late to badger")))
							Ω(outbox.Emails()).Should(BeEmpty())
							Ω(disco.GetSnapshot().LastBadgerAt).Should(BeZero())
						},
						Entry("game on", func() { Ω(dash(DashboardCommand{CommandType: DashboardGameOn})).Should(Succeed()) }, StateGameOnSent),
						Entry("the reminder", func() {
							Ω(dash(DashboardCommand{CommandType: DashboardGameOn})).Should(Succeed())
							fire(StateReminderSent)
						}, StateReminderSent),
						Entry("no game", func() { Ω(dash(DashboardCommand{CommandType: DashboardNoGame})).Should(Succeed()) }, StateNoGameSent),
					)

					It("records nothing and returns the error when the send fails, keeping the earlier time", func() {
						startPoll()
						Ω(badger()).Should(Succeed())
						first := disco.GetSnapshot().LastBadgerAt
						Ω(first).ShouldNot(BeZero())

						clock.SetTime(first.Add(time.Hour))
						outbox.SetError(fmt.Errorf("boom"))
						Ω(badger()).Should(MatchError(ContainSubstring("boom")))
						Ω(disco.GetSnapshot().LastBadgerAt).Should(BeTemporally("==", first))
						Ω(disco.GetSnapshot()).Should(HaveState(StateInviteSent))
					})

					It("is cleared by a reset from the dashboard", func() {
						startPoll()
						Ω(badger()).Should(Succeed())
						Ω(dash(DashboardCommand{CommandType: DashboardReset})).Should(Succeed())
						Ω(disco.GetSnapshot().LastBadgerAt).Should(BeZero())
					})

					It("is cleared when the week resets itself on Saturday at noon", func() {
						startPoll()
						Ω(badger()).Should(Succeed())
						Ω(dash(DashboardCommand{CommandType: DashboardNoGame})).Should(Succeed())
						fire(StatePending)
						Ω(disco.GetSnapshot().LastBadgerAt).Should(BeZero())
					})
				})

				Describe("answering an ask that is stale", func() {
					BeforeEach(func() {
						startPoll()
						setCount(playerEmail, 8)
						fire(StateAwaitingCall)
						fire(StateRequestedGameOnApproval)
						outbox.Clear()
					})

					DescribeTable("approve, deny and delay",
						func(commandType DashboardCommandType) {
							err := dash(DashboardCommand{CommandType: commandType, State: StateAwaitingCall, Hours: 1})
							Ω(err).Should(MatchError(ContainSubstring("out of date")))
							Ω(disco.GetSnapshot()).Should(HaveState(StateRequestedGameOnApproval))
							Ω(outbox.Emails()).Should(BeEmpty())
						},
						Entry("approve", DashboardApprove),
						Entry("deny", DashboardDeny),
						Entry("delay", DashboardDelay),
					)

					It("tells the boss they're too late when the ask timed out and was sent on its own", func() {
						fire(StateGameOnSent)
						outbox.Clear()
						err := ask(DashboardApprove, StateRequestedGameOnApproval)
						Ω(err).Should(MatchError(ContainSubstring("out of date")))
						Ω(err).Should(MatchError(ContainSubstring(string(StateGameOnSent))))
						Ω(disco.GetSnapshot()).Should(HaveState(StateGameOnSent))
						Ω(outbox.Emails()).Should(BeEmpty())
					})

					It("refuses an answer when disco isn't waiting on anything, even if the page's state is right", func() {
						fire(StateGameOnSent)
						outbox.Clear()
						err := ask(DashboardApprove, StateGameOnSent)
						Ω(err).Should(MatchError(ContainSubstring("isn't waiting on you")))
						Ω(outbox.Emails()).Should(BeEmpty())
					})

					It("refuses a delay of zero or fewer hours", func() {
						Ω(dash(DashboardCommand{CommandType: DashboardDelay, State: StateRequestedGameOnApproval, Hours: 0})).Should(MatchError(ContainSubstring("more than 0 hours")))
						Ω(dash(DashboardCommand{CommandType: DashboardDelay, State: StateRequestedGameOnApproval, Hours: -2})).Should(MatchError(ContainSubstring("more than 0 hours")))
						outbox.Clear()
						fire(StateGameOnSent)
						Ω(clock.Time()).Should(BeOn(time.Friday, 10, testConfig.Offset)) //the timer did not move
					})
				})
			})

			Describe("a week with no poll", func() {
				var plan mail.Email

				Describe("Tuesday at 6am", func() {
					BeforeEach(func() {
						fire(StatePlanSent)
						plan = le()
					})

					It("emails the plan to the boss, and only the boss", func() {
						Ω(clock.Time()).Should(BeOn(time.Tuesday, 6, testConfig.Offset))
						Ω(outbox.Emails()).Should(HaveLen(1))
						Ω(plan).Should(HaveSubject("Plan Saturday " + gameDate))
						Ω(plan).Should(BeFrom(conf.SaturdayDiscoEmail))
						Ω(plan).Should(BeSentTo(conf.BossEmail))
						Ω(plan).Should(HaveText(ContainSubstring("Forecast: 🌤️ Partly Cloud: 😎 72ºF | 💧 10% | 💨 8 mph")))
						Ω(plan).Should(HaveText(ContainSubstring("Looks fine, no poll needed")))
						Ω(plan).Should(HaveText(ContainSubstring("game on goes out on its own " + fridayCall().Format("Monday 1/2 3:04pm"))))
						Ω(plan).Should(HaveText(ContainSubstring(bossURL())))
						Ω(plan).Should(HaveHTML(ContainSubstring(`<a href="` + bossURL() + `" target="_blank">`)))
						Ω(disco.GetSnapshot()).Should(HavePoll(false))
					})

					It("sends no further e-mail until Friday at 6am", func() {
						Ω(disco.GetSnapshot().NextEvent).Should(BeOn(time.Friday, 6, testConfig.Offset))
						Consistently(outbox.Emails).Should(HaveLen(1))
					})
				})

				It("recommends a poll in the plan when the forecast is bad", func() {
					forecaster.SetForecast(weather.Forecast{
						Temperature:                28,
						TemperatureUnit:            "F",
						WindSpeed:                  "10 to 20 mph",
						ProbabilityOfPrecipitation: 60,
						ShortForecast:              "Snow",
					})
					fire(StatePlanSent)
					Ω(le()).Should(HaveText(ContainSubstring("Consider a poll: 28°F, wind 20 mph, 60% chance of precipitation")))
				})

				It("says so when there is no forecast", func() {
					forecaster.SetError(fmt.Errorf("no forecast"))
					fire(StatePlanSent)
					Ω(le()).Should(HaveText(ContainSubstring("No forecast yet")))
				})

				It("sends game on, without counts, on Friday at 6am, then the reminder on Saturday at 6am, then resets with a new link and no poll", func() {
					fire(StatePlanSent)
					outbox.Clear()
					guid := disco.GetSnapshot().BossGUID

					fire(StateGameOnSent)
					Ω(clock.Time()).Should(BeOn(time.Friday, 6, testConfig.Offset))
					Ω(outbox.Emails()).Should(HaveLen(1))
					Ω(le()).Should(HaveSubject("GAME ON THIS SATURDAY! " + gameDate + testConfig.NewTime))
					Ω(le()).Should(BeFrom(conf.SaturdayDiscoEmail))
					Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
					Ω(le()).Should(HaveText(HavePrefix("🎉 GAME ON!\nSaturday " + gameDate)))
					Ω(le()).Should(HaveText(ContainSubstring(gameTime.Format("3:04pm"))))
					Ω(le()).Should(HaveText(ContainSubstring("Where: James Bible Park")))
					Ω(le()).Should(HaveText(ContainSubstring("Bring: Red shirt, Blue shirt, White shirt")))
					Ω(le()).Should(HaveText(ContainSubstring("Weather Forecast: 🌤️ Partly Cloud: 😎 72ºF | 💧 10% | 💨 8 mph")))
					Ω(le()).Should(HaveNoCounts())
					Ω(le()).Should(HaveHTML(Not(MatchRegexp(`(?i)\d players?|signed up`))))

					fire(StateReminderSent)
					Ω(clock.Time()).Should(BeOn(time.Saturday, 6, testConfig.Offset))
					Ω(le()).Should(HaveSubject("Reminder: GAME ON TODAY! " + gameDate + testConfig.NewTime))
					Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
					Ω(le()).Should(HaveText(HavePrefix("🥏 Game on TODAY!\nSaturday " + gameDate)))
					Ω(le()).Should(HaveText(ContainSubstring("Weather Forecast: 🌤️ Partly Cloud: 😎 72ºF | 💧 10% | 💨 8 mph")))
					Ω(le()).Should(HaveNoCounts())

					fire(StatePending)
					Ω(clock.Time()).Should(BeOn(time.Saturday, 12, testConfig.Offset))
					Ω(outbox.Emails()).Should(HaveLen(2))
					Ω(disco.GetSnapshot().BossGUID).ShouldNot(Equal(guid))
					Ω(disco.GetSnapshot()).Should(HavePoll(false))
				})

				It("retries the plan in five minutes when it fails to send", func() {
					outbox.SetError(fmt.Errorf("boom"))
					clock.Fire()
					Eventually(le).Should(HaveSubject("Help!"))
					Ω(clock.Time()).Should(BeOn(time.Tuesday, 6, testConfig.Offset))
					Ω(le()).Should(BeFrom(conf.SaturdayDiscoEmail))
					Ω(le()).Should(BeSentTo(conf.BossEmail))
					Ω(le()).Should(HaveText(ContainSubstring("boom")))
					Ω(le()).Should(HaveText(ContainSubstring("Plan Saturday " + gameDate))) // the email we were trying to send is sent
					Ω(disco.GetSnapshot()).Should(HaveState(StatePending))

					outbox.SetError(nil)
					clock.Fire()
					Ω(clock.Time()).Should(BeOn(time.Tuesday, 6, 5+testConfig.Offset))
					Eventually(disco.GetSnapshot).Should(HaveState(StatePlanSent))
					Eventually(le).Should(HaveSubject("Plan Saturday " + gameDate))
				})
			})

			Describe("a poll week", func() {
				var approvalRequest mail.Email

				Describe("after the poll starts - when there is no quorum yet", func() {
					BeforeEach(func() {
						startPoll()
						setCount(playerEmail, 7)
						Ω(disco.GetSnapshot()).Should(HaveCount(7)) // no quorum yet

						outbox.Clear()
						fire(StateAwaitingCall)
						approvalRequest = le()
					})

					It("nudges the boss on Thursday at 2pm, previewing the badger and pointing at the dashboard", func() {
						Ω(clock.Time()).Should(BeOn(time.Thursday, 14, testConfig.Offset))
						Ω(approvalRequest).Should(HaveSubject("7 of 8 so far: send a badger?"))
						Ω(approvalRequest).Should(BeFrom(conf.SaturdayDiscoEmail))
						Ω(approvalRequest).Should(BeSentTo(conf.BossEmail))
						Ω(approvalRequest).Should(HaveText(ContainSubstring(bossURL())))
						Ω(approvalRequest).Should(HaveHTML(ContainSubstring(`<a href="` + bossURL() + `" target="_blank">`)))
						Ω(approvalRequest).Should(HaveText(ContainSubstring("I'll check for quorum again " + fridayCall().Format("Monday 1/2 3:04pm"))))
						Ω(approvalRequest).Should(HaveText(ContainSubstring("Subject: Last Call! " + gameDate + testConfig.NewTime)))
						Ω(approvalRequest).Should(HaveText(ContainSubstring("We need 1 more player\n")))
						expectEmbedded(approvalRequest, disco.TemplateData().Previews()[EmailBadger])
						Ω(approvalRequest).Should(HaveText(Not(ContainSubstring("/approve"))))
						Ω(approvalRequest).Should(HaveText(ContainSubstring("Current State: invite sent")))
						Ω(approvalRequest).Should(HaveText(ContainSubstring("Next Event on: " + fridayCall().Format("Monday 1/2 3:04pm"))))
						Ω(approvalRequest).Should(HaveText(ContainSubstring("player@example.com: 7")))
					})

					It("sends nothing to the list, and waits for Friday at 6am", func() {
						Ω(outbox.Emails()).Should(HaveLen(1))
						Ω(disco.GetSnapshot().NextEvent).Should(BeOn(time.Friday, 6, testConfig.Offset))
						Ω(disco.GetSnapshot().LastBadgerAt).Should(BeZero())
					})

					It("asks for no-game approval on Friday morning if there is still no quorum", func() {
						outbox.Clear()
						fire(StateRequestedNoGameApproval)
						Ω(clock.Time()).Should(BeOn(time.Friday, 6, testConfig.Offset))
						Ω(le()).Should(HaveSubject("Can I call NO GAME?"))
						Ω(le()).Should(BeSentTo(conf.BossEmail))
					})

					It("asks for game-on approval on Friday morning if quorum came after the nudge", func() {
						setCount("onsijoe@gmail.com", 1)
						Ω(disco.GetSnapshot()).Should(HaveCount(8)) // quorum!
						outbox.Clear()
						fire(StateRequestedGameOnApproval)
						Ω(clock.Time()).Should(BeOn(time.Friday, 6, testConfig.Offset))
						Ω(le()).Should(HaveSubject("Can I call GAME ON?"))
						Ω(le()).Should(BeSentTo(conf.BossEmail))
					})

					It("still asks about game on or no game on Friday after the boss sends a badger", func() {
						Ω(dash(DashboardCommand{CommandType: DashboardBadger})).Should(Succeed())
						Ω(disco.GetSnapshot()).Should(HaveState(StateAwaitingCall))
						outbox.Clear()
						fire(StateRequestedNoGameApproval)
						Ω(clock.Time()).Should(BeOn(time.Friday, 6, testConfig.Offset))
						Ω(le()).Should(HaveSubject("Can I call NO GAME?"))
					})
				})

				Describe("after the poll starts - when the nudge fails to send", func() {
					It("retries in five minutes, staying in invite_sent until it gets through", func() {
						startPoll()
						setCount(playerEmail, 7)
						outbox.Clear()
						outbox.SetError(fmt.Errorf("boom"))
						clock.Fire()
						Eventually(le).Should(HaveSubject("Help!"))
						Ω(clock.Time()).Should(BeOn(time.Thursday, 14, testConfig.Offset))
						Ω(le()).Should(HaveText(ContainSubstring("boom")))
						Ω(le()).Should(HaveText(ContainSubstring("7 of 8 so far: send a badger?")))
						Ω(disco.GetSnapshot()).Should(HaveState(StateInviteSent))

						outbox.SetError(nil)
						clock.Fire()
						Ω(clock.Time()).Should(BeOn(time.Thursday, 14, 5+testConfig.Offset))
						Eventually(disco.GetSnapshot).Should(HaveState(StateAwaitingCall))
						Eventually(le).Should(HaveSubject("7 of 8 so far: send a badger?"))
					})
				})

				Describe("after the poll starts - when there is quorum on Thursday", func() {
					BeforeEach(func() {
						startPoll()
						setCount(playerEmail, 8)
						outbox.Clear()
						fire(StateAwaitingCall)
					})

					It("sends nothing at all, and waits for Friday at 6am", func() {
						Ω(clock.Time()).Should(BeOn(time.Thursday, 14, testConfig.Offset))
						Ω(outbox.Emails()).Should(BeEmpty())
						Ω(disco.GetSnapshot().NextEvent).Should(BeOn(time.Friday, 6, testConfig.Offset))
					})

					It("asks for game-on approval on Friday morning", func() {
						fire(StateRequestedGameOnApproval)
						Ω(clock.Time()).Should(BeOn(time.Friday, 6, testConfig.Offset))
						Ω(le()).Should(HaveSubject("Can I call GAME ON?"))
						Ω(le()).Should(BeSentTo(conf.BossEmail))
					})

					It("asks about no game on Friday morning instead if quorum was lost in between", func() {
						setCount(playerEmail, 7)
						outbox.Clear()
						fire(StateRequestedNoGameApproval)
						Ω(le()).Should(HaveSubject("Can I call NO GAME?"))
					})
				})

				Describe("after the poll starts - when there is quorum", func() {
					BeforeEach(func() {
						startPoll()
						setCount(playerEmail, 5)
						setCount("Onsi Fakhouri <onsijoe@gmail.com>", 1)
						setCount("Josh McJoshson <josh@example.com>", 2)
						Ω(disco.GetSnapshot()).Should(HaveCount(8)) //quorum!

						fire(StateAwaitingCall)
						outbox.Clear()
						fire(StateRequestedGameOnApproval)
						approvalRequest = le()
					})

					It("asks for permission to call game on Friday at 6am, previewing both outcomes", func() {
						Ω(clock.Time()).Should(BeOn(time.Friday, 6, testConfig.Offset))
						Ω(approvalRequest).Should(HaveSubject("Can I call GAME ON?"))
						Ω(approvalRequest).Should(BeFrom(conf.SaturdayDiscoEmail))
						Ω(approvalRequest).Should(BeSentTo(conf.BossEmail))
						Ω(approvalRequest).Should(HaveText(ContainSubstring(bossURL())))
						Ω(approvalRequest).Should(HaveText(ContainSubstring("on my own " + in4Hours())))
						Ω(approvalRequest).Should(HaveText(ContainSubstring("Subject: GAME ON THIS SATURDAY! " + gameDate + testConfig.NewTime)))
						Ω(approvalRequest).Should(HaveText(ContainSubstring("Subject: No Saturday Game This Week " + gameDate)))
						Ω(approvalRequest).Should(HaveText(ContainSubstring("🎉 GAME ON!\nSaturday " + gameDate)))
						Ω(approvalRequest).Should(HaveText(ContainSubstring("😕 No game\nSaturday " + gameDate)))
						expectEmbedded(approvalRequest, disco.TemplateData().Previews()[EmailGameOn], disco.TemplateData().Previews()[EmailNoGame])
						Ω(approvalRequest).Should(HaveText(Not(ContainSubstring("/approve"))))
						Ω(approvalRequest).Should(HaveText(ContainSubstring("Total Count: 8")))
						Ω(approvalRequest).Should(HaveText(ContainSubstring("Has Quorum: true")))
						Ω(approvalRequest).Should(HaveHTML(ContainSubstring("player <b>(5)</b>, Onsi and Josh <b>(2)</b>")))
					})

					Context("if the boss doesn't reply", func() {
						It("sends the game on e-mail after ~4 hours, with counts, then the reminder, then resets", func() {
							outbox.Clear()
							fire(StateGameOnSent)
							Ω(clock.Time()).Should(BeOn(time.Friday, 10, testConfig.Offset))
							Ω(le()).Should(HaveSubject("GAME ON THIS SATURDAY! " + gameDate + testConfig.NewTime))
							Ω(le()).Should(BeFrom(conf.SaturdayDiscoEmail))
							Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
							Ω(le()).Should(HaveText(And(HavePrefix("🎉 GAME ON!\nSaturday "+gameDate), ContainSubstring("8 players 🎉"))))
							Ω(le()).Should(HaveHTML(ContainSubstring("player <b>(5)</b>, Onsi and Josh <b>(2)</b>")))
							Ω(le()).Should(HaveHTML(ContainSubstring("<b>8 players 🎉</b>")))

							By("refusing the boss' late answer")
							Ω(ask(DashboardApprove, StateRequestedGameOnApproval)).Should(MatchError(ContainSubstring("out of date")))
							Ω(disco.GetSnapshot()).Should(HaveState(StateGameOnSent))

							By("sending the reminder with counts on Saturday morning")
							fire(StateReminderSent)
							Ω(clock.Time()).Should(BeOn(time.Saturday, 6, testConfig.Offset))
							Ω(le()).Should(HaveSubject("Reminder: GAME ON TODAY! " + gameDate + testConfig.NewTime))
							Ω(le()).Should(BeFrom(conf.SaturdayDiscoEmail))
							Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
							Ω(le()).Should(HaveText(HavePrefix("🥏 Game on TODAY!\nSaturday " + gameDate)))
							Ω(le()).Should(HaveHTML(ContainSubstring("player <b>(5)</b>, Onsi and Josh <b>(2)</b>")))
							Ω(le()).Should(HaveHTML(ContainSubstring("<b>8 players 🎉</b>")))

							fire(StatePending)
							Ω(clock.Time()).Should(BeOn(time.Saturday, 12, testConfig.Offset))
							Ω(disco.GetSnapshot()).Should(HavePoll(false))
							Ω(disco.GetSnapshot()).Should(HaveCount(0))
						})
					})

					Context("if the boss approves", func() {
						It("sends the game-on email immediately, with counts, then the reminder", func() {
							outbox.Clear()
							Ω(ask(DashboardApprove, StateRequestedGameOnApproval)).Should(Succeed())
							Ω(le()).Should(HaveSubject("GAME ON THIS SATURDAY! " + gameDate + testConfig.NewTime))
							Ω(le()).Should(BeFrom(conf.SaturdayDiscoEmail))
							Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
							Ω(le()).Should(HaveText(And(HavePrefix("🎉 GAME ON!\nSaturday "+gameDate), ContainSubstring("8 players 🎉"))))
							Ω(le()).Should(HaveHTML(ContainSubstring("player <b>(5)</b>, Onsi and Josh <b>(2)</b>")))
							Ω(disco.GetSnapshot()).Should(HaveState(StateGameOnSent))

							fire(StateReminderSent)
							Ω(clock.Time()).Should(BeOn(time.Saturday, 6, testConfig.Offset))
							Ω(le()).Should(HaveSubject("Reminder: GAME ON TODAY! " + gameDate + testConfig.NewTime))
							Ω(le()).Should(HaveHTML(ContainSubstring("<b>8 players 🎉</b>")))
						})

						It("includes the boss' message", func() {
							outbox.Clear()
							setMessage(EmailGameOn, "We have a **solid** group this week!")
							Ω(ask(DashboardApprove, StateRequestedGameOnApproval)).Should(Succeed())
							Ω(le()).Should(HaveText(ContainSubstring("We have a solid group this week!")))
							Ω(le()).Should(HaveText(ContainSubstring("8 players 🎉")))
							Ω(le()).Should(HaveHTML(ContainSubstring("We have a <strong>solid</strong> group this week!")))
							Ω(disco.GetSnapshot()).Should(HaveState(StateGameOnSent))
						})
					})

					Context("if the boss asks for a delay", func() {
						It("delays sending game on by that many hours", func() {
							outbox.Clear()
							Ω(dash(DashboardCommand{CommandType: DashboardDelay, State: StateRequestedGameOnApproval, Hours: 1})).Should(Succeed())
							Ω(outbox.Emails()).Should(BeEmpty())
							fire(StateGameOnSent)
							Ω(clock.Time()).Should(BeOn(time.Friday, 11, testConfig.Offset)) // 1 hour later
							Ω(le()).Should(HaveSubject("GAME ON THIS SATURDAY! " + gameDate + testConfig.NewTime))
						})
					})

					Context("if the boss denies", func() {
						BeforeEach(func() {
							outbox.Clear()
							setMessage(EmailNoGame, "We have the numbers but the **weather** has turned :(")
							Ω(ask(DashboardDeny, StateRequestedGameOnApproval)).Should(Succeed())
						})

						It("sends the no-game email, with counts, and resets on Saturday at noon", func() {
							Ω(le()).Should(HaveSubject("No Saturday Game This Week " + gameDate))
							Ω(le()).Should(BeFrom(conf.SaturdayDiscoEmail))
							Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
							Ω(le()).Should(HaveText(ContainSubstring("We’ll try again next week!")))
							Ω(le()).Should(HaveText(ContainSubstring("8 players\nplayer (5), Onsi and Josh (2)")))
							Ω(le()).Should(HaveHTML(ContainSubstring("the <strong>weather</strong> has turned")))
							Ω(disco.GetSnapshot()).Should(HaveState(StateNoGameSent))

							fire(StatePending)
							Ω(clock.Time()).Should(BeOn(time.Saturday, 12, testConfig.Offset))
						})
					})

					Context("if quorum is lost before its time", func() {
						BeforeEach(func() {
							setCount("Onsi Fakhouri <onsijoe@gmail.com>", 0)
							Ω(disco.GetSnapshot()).Should(HaveCount(7))
							outbox.Clear()
						})

						It("asks for permission to send the no-game email when the boss doesn't reply before the timer goes off", func() {
							fire(StateRequestedNoGameApproval)
							Ω(clock.Time()).Should(BeOn(time.Friday, 10, testConfig.Offset))
							Ω(le()).Should(HaveSubject("Can I call NO GAME?"))
							Ω(le()).Should(BeFrom(conf.SaturdayDiscoEmail))
							Ω(le()).Should(BeSentTo(conf.BossEmail))
							Ω(le()).Should(HaveText(ContainSubstring("on my own " + in4Hours())))
						})

						It("does not call game on when the boss approves; it asks about no game instead", func() {
							Ω(ask(DashboardApprove, StateRequestedGameOnApproval)).Should(Succeed())
							Ω(disco.GetSnapshot()).Should(HaveState(StateRequestedNoGameApproval))
							Ω(outbox.Emails()).Should(HaveLen(1))
							Ω(le()).Should(HaveSubject("Can I call NO GAME?"))
							Ω(le()).Should(BeSentTo(conf.BossEmail))
						})

						It("sends the no-game email when the boss denies", func() {
							Ω(ask(DashboardDeny, StateRequestedGameOnApproval)).Should(Succeed())
							Ω(le()).Should(HaveSubject("No Saturday Game This Week " + gameDate))
							Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
							Ω(le()).Should(HaveText(HavePrefix("😕 No game\nSaturday " + gameDate + "\n\nWe’ll try again next week!")))
							Ω(disco.GetSnapshot()).Should(HaveState(StateNoGameSent))
						})
					})
				})

				Describe("the no game flow", func() {
					BeforeEach(func() {
						startPoll()
						setCount("onsijoe@gmail.com", 7) //almost quorum! but not quite
						Ω(disco.GetSnapshot()).Should(HaveCount(7))
						fire(StateAwaitingCall)
						outbox.Clear()
						fire(StateRequestedNoGameApproval)
						approvalRequest = le()
					})

					It("asks for permission to send the no-game email", func() {
						Ω(approvalRequest).Should(BeSentTo(conf.BossEmail))
						Ω(approvalRequest).Should(HaveSubject("Can I call NO GAME?"))
						expectEmbedded(approvalRequest, disco.TemplateData().Previews()[EmailNoGame])
						Ω(approvalRequest).Should(HaveText(ContainSubstring(bossURL())))
						Ω(approvalRequest).Should(HaveText(ContainSubstring("Subject: No Saturday Game This Week " + gameDate)))
						Ω(approvalRequest).Should(HaveText(ContainSubstring("on my own " + in4Hours())))
					})

					Context("if the boss doesn't respond in time", func() {
						It("sends the no-game e-mail, with counts, and resets on Saturday", func() {
							fire(StateNoGameSent)
							Ω(clock.Time()).Should(BeOn(time.Friday, 10, testConfig.Offset))
							Ω(le()).Should(HaveSubject("No Saturday Game This Week " + gameDate))
							Ω(le()).Should(BeFrom(conf.SaturdayDiscoEmail))
							Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
							Ω(le()).Should(HaveText(HavePrefix("😕 No game\nSaturday " + gameDate + "\n\nWe’ll try again next week!")))
							Ω(le()).Should(HaveText(ContainSubstring("onsijoe (7)")))

							fire(StatePending)
							Ω(clock.Time()).Should(BeOn(time.Saturday, 12, testConfig.Offset))
						})
					})

					Context("if the boss approves", func() {
						It("sends the no-game e-mail, with the boss' message on top", func() {
							setMessage(EmailNoGame, "We did **not** manage to get to quorum.")
							Ω(ask(DashboardApprove, StateRequestedNoGameApproval)).Should(Succeed())
							Ω(disco.GetSnapshot()).Should(HaveState(StateNoGameSent))
							Ω(le()).Should(HaveSubject("No Saturday Game This Week " + gameDate))
							Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
							Ω(le()).Should(HaveText(HavePrefix("😕 No game\nSaturday " + gameDate + "\n\nWe did not manage to get to quorum.\n\nWe’ll try again next week!")))
							Ω(le()).Should(HaveHTML(ContainSubstring("We did <strong>not</strong> manage to get to quorum.")))
						})
					})

					Context("if the boss denies", func() {
						It("pauses, sending nothing", func() {
							outbox.Clear()
							Ω(ask(DashboardDeny, StateRequestedNoGameApproval)).Should(Succeed())
							Ω(disco.GetSnapshot()).Should(HaveState(StateAbort))
							Ω(outbox.Emails()).Should(BeEmpty())
						})
					})

					Context("if the boss asks for a delay", func() {
						It("delays sending the no-game email by that many hours", func() {
							outbox.Clear()
							Ω(dash(DashboardCommand{CommandType: DashboardDelay, State: StateRequestedNoGameApproval, Hours: 1})).Should(Succeed())
							fire(StateNoGameSent)
							Ω(clock.Time()).Should(BeOn(time.Friday, 11, testConfig.Offset)) // 1 hour later
							Ω(le()).Should(HaveSubject("No Saturday Game This Week " + gameDate))
						})
					})

					Context("quorum is attained before no-game is resolved", func() {
						BeforeEach(func() {
							setCount(playerEmail, 1)
							Ω(disco.GetSnapshot()).Should(HaveCount(8)) // quorum!
							outbox.Clear()
						})

						It("sends the game-on approval request if the boss doesn't respond in time", func() {
							fire(StateRequestedGameOnApproval)
							Ω(clock.Time()).Should(BeOn(time.Friday, 10, testConfig.Offset))
							Ω(le()).Should(HaveSubject("Can I call GAME ON?"))
							Ω(le()).Should(BeFrom(conf.SaturdayDiscoEmail))
							Ω(le()).Should(BeSentTo(conf.BossEmail))
							Ω(le()).Should(HaveText(ContainSubstring("Subject: GAME ON THIS SATURDAY! " + gameDate + testConfig.NewTime)))
						})

						for _, command := range []DashboardCommandType{DashboardApprove, DashboardDeny} {
							command := command
							It("sends the game-on approval request instead when the boss answers with "+string(command), func() {
								Ω(ask(command, StateRequestedNoGameApproval)).Should(Succeed())
								Ω(disco.GetSnapshot()).Should(HaveState(StateRequestedGameOnApproval))
								Ω(outbox.Emails()).Should(HaveLen(1))
								Ω(le()).Should(HaveSubject("Can I call GAME ON?"))
								Ω(le()).Should(BeSentTo(conf.BossEmail))
							})
						}
					})
				})
			})

			Describe("a new start time", func() {
				shouts := func(email mail.Email) {
					GinkgoHelper()
					if testConfig.TimeChange == "" {
						Ω(email).Should(HaveSubject(Not(ContainSubstring("NEW TIME"))))
						Ω(email).Should(HaveText(And(Not(ContainSubstring("NEW START TIME")), ContainSubstring("Saturday "+gameDate+" at 10:00am"))))
						Ω(email).Should(HaveHTML(Not(ContainSubstring("NEW START TIME"))))
						return
					}
					Ω(email).Should(HaveSubject(HaveSuffix(gameDate + testConfig.NewTime)))
					Ω(email).Should(HaveText(ContainSubstring("⏰ NEW START TIME: 10:30am ⏰\n" + testConfig.TimeChange)))
					Ω(email).Should(HaveHTML(And(ContainSubstring("NEW START TIME"), ContainSubstring(testConfig.TimeChange))))
				}

				It("is shouted in every email about the game, but not when there's no game", func() {
					startPoll()
					shouts(le())
					Ω(dash(DashboardCommand{CommandType: DashboardBadger})).Should(Succeed())
					shouts(le())
					Ω(dash(DashboardCommand{CommandType: DashboardGameOn})).Should(Succeed())
					shouts(le())
					fire(StateReminderSent)
					shouts(le())
					Ω(dash(DashboardCommand{CommandType: DashboardNoGame})).Should(Succeed())
					Ω(le()).Should(HaveSubject("No Saturday Game This Week " + gameDate))
					Ω(le()).Should(HaveText(Not(Or(ContainSubstring("NEW START TIME"), ContainSubstring(gameTime.Format("3:04pm")), ContainSubstring("Where"), ContainSubstring("Bring")))))
				})
			})

			It("says so in the list emails when there is no forecast", func() {
				forecaster.SetError(fmt.Errorf("no forecast"))
				startPoll()
				Ω(le()).Should(HaveText(ContainSubstring("The weather forecast isn’t available yet")))
				Ω(le()).Should(HaveHTML(ContainSubstring("The weather forecast isn’t available yet")))
			})

			It("says that nobody has signed up", func() {
				startPoll()
				Ω(dash(DashboardCommand{CommandType: DashboardBadger})).Should(Succeed())
				Ω(le()).Should(HaveText(And(ContainSubstring("We need 8 more players"), ContainSubstring("No one’s signed up yet"))))
			})

			DescribeTable("naming players from their e-mail addresses, in the emails and on the web alike",
				func(address string, expected string) {
					startPoll()
					setCount(mail.EmailAddress(address), 2)
					Ω(dash(DashboardCommand{CommandType: DashboardBadger})).Should(Succeed())
					Ω(le()).Should(HaveText(ContainSubstring("2 players\n" + expected + " (2)\n")))
					Ω(le()).Should(HaveHTML(ContainSubstring(">" + html.EscapeString(expected) + " <b>(2)</b>")))
					Ω(le()).Should(HaveHTML(Not(ContainSubstring("secret.com"))))
					Ω(le()).Should(HaveText(Not(ContainSubstring("secret.com"))))

					var page map[string]any
					Ω(json.Unmarshal([]byte(disco.TemplateData().JSONForPlayer(nil)), &page)).Should(Succeed())
					Ω(page["players"]).Should(ConsistOf(HaveKeyWithValue("name", expected)))
				},
				Entry(nil, "Jane Player <jane@secret.com>", "Jane"),
				Entry(nil, "jane@secret.com", "jane"),
				Entry(nil, "<jane@secret.com>", "jane"),
				Entry(nil, "jane@secret.com <jane@secret.com>", "Jane"),
				Entry(nil, `"jane@secret.com" <jane@secret.com>`, "Jane"),
				Entry(nil, `'jane@secret.com' <jane@secret.com>`, "Jane"),
				Entry(nil, "<jane@secret.com> <jane@secret.com>", "Jane"),
				Entry(nil, "(jane@secret.com) <jane@secret.com>", "Jane"),
				Entry(nil, "Jane<jane@secret.com>", "Jane"),
				Entry(nil, `"Player, Jane" <jane@secret.com>`, "Jane"),
				Entry(nil, "@secret.com <jane@secret.com>", "jane"),
				Entry(nil, "**Jane** <jane@secret.com>", "**Jane**"),
				Entry(nil, "<b>Jane</b> <jane@secret.com>", "B>Jane"),
				Entry(nil, "[Jane](http://evil.com) <jane@secret.com>", "Jane](Http://Evil.Com"),
				Entry(nil, "Jane&copy; <jane@secret.com>", "Jane&Copy;"),
			)

			Describe("customizing the week's emails", func() {
				turkey := scoreboard.Draft{
					Emoji:    "🦃",
					Headline: "Burn off the turkey",
					Message:  "Bring the **cousins**",
					GIF:      scoreboard.GIF{URL: "https://media.example.com/turkey.gif", Alt: "a turkey dancing", Width: 480, Height: 270},
				}
				beCustomized := func() OmegaMatcher {
					return And(
						HaveText(HavePrefix("🦃 Burn off the turkey\n")),
						HaveText(ContainSubstring("[a turkey dancing]\n\nBring the cousins\n")),
						HaveHTML(ContainSubstring("Bring the <strong>cousins</strong>")),
						HaveHTML(ContainSubstring(`<img src="https://media.example.com/turkey.gif" alt="a turkey dancing"`)),
					)
				}
				beStandard := func(prefix string) OmegaMatcher {
					return And(HaveText(HavePrefix(prefix)), HaveText(Not(ContainSubstring("turkey"))), HaveHTML(Not(ContainSubstring("turkey"))))
				}
				toAsk := func(count int, state SaturdayDiscoState) {
					startPoll()
					setCount(playerEmail, count)
					fire(StateAwaitingCall)
					fire(state)
				}

				It("saves a trimmed draft without sending anything or moving the week on, and leaves the other emails alone", func() {
					before := disco.GetSnapshot()
					Ω(before.Drafts).Should(BeEmpty())
					Ω(saveDraft(EmailGameOn, scoreboard.Draft{Emoji: " 🦃 ", Headline: "  Turkey\n", Message: "\n hi "})).Should(Succeed())
					after := disco.GetSnapshot()
					Ω(after.Drafts).Should(Equal(Drafts{EmailGameOn: {Emoji: "🦃", Headline: "Turkey", Message: "hi"}}))
					Ω(outbox.Emails()).Should(BeEmpty())
					Ω(after.State).Should(Equal(before.State))
					Ω(after.NextEvent).Should(BeTemporally("==", before.NextEvent))
				})

				It("goes back to the standard email when an empty draft is saved", func() {
					Ω(saveDraft(EmailGameOn, turkey)).Should(Succeed())
					Ω(saveDraft(EmailNoGame, turkey)).Should(Succeed())
					Ω(saveDraft(EmailGameOn, scoreboard.Draft{Headline: "  "})).Should(Succeed())
					Ω(disco.GetSnapshot().Drafts).Should(Equal(Drafts{EmailNoGame: turkey}))
					Ω(dash(DashboardCommand{CommandType: DashboardGameOn})).Should(Succeed())
					Ω(le()).Should(beStandard("🎉 GAME ON!\n"))
				})

				It("refuses an unknown email or a draft that can't be sent, and keeps what was saved", func() {
					Ω(saveDraft(EmailGameOn, turkey)).Should(Succeed())
					Ω(saveDraft("floop", turkey)).Should(MatchError(`unknown email: "floop"`))
					Ω(saveDraft("", turkey)).Should(MatchError(ContainSubstring("unknown email")))
					Ω(saveDraft(EmailGameOn, scoreboard.Draft{Headline: strings.Repeat("x", 61)})).Should(MatchError(ContainSubstring("headline is too long")))
					Ω(disco.GetSnapshot().Drafts).Should(Equal(Drafts{EmailGameOn: turkey}))
				})

				It("hands out snapshots that saving another draft doesn't change", func() {
					Ω(saveDraft(EmailGameOn, turkey)).Should(Succeed())
					snapshot := disco.GetSnapshot()
					Ω(saveDraft(EmailNoGame, turkey)).Should(Succeed())
					Ω(snapshot.Drafts).Should(HaveLen(1))
				})

				It("uses the invitation's draft when a poll runs", func() {
					Ω(saveDraft(EmailInvitation, turkey)).Should(Succeed())
					startPoll()
					Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
					Ω(le()).Should(HaveSubject("Saturday Bible Park Frisbee " + gameDate + testConfig.NewTime))
					Ω(le()).Should(beCustomized())
				})

				It("uses the badger's draft in the nudge to the boss and in every badger", func() {
					Ω(saveDraft(EmailBadger, turkey)).Should(Succeed())
					startPoll()
					Ω(le()).Should(beStandard("🥏 Who’s in?\n"))
					outbox.Clear()
					fire(StateAwaitingCall)
					Ω(le()).Should(BeSentTo(conf.BossEmail))
					expectEmbedded(le(), disco.TemplateData().Previews()[EmailBadger])
					Ω(le()).Should(HaveHTML(ContainSubstring("Burn off the turkey")))
					for range 2 {
						outbox.Clear()
						Ω(dash(DashboardCommand{CommandType: DashboardBadger})).Should(Succeed())
						Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
						Ω(le()).Should(beCustomized())
					}
				})

				DescribeTable("uses the draft for game on now and no game now",
					func(command DashboardCommandType, email EmailName) {
						Ω(saveDraft(email, turkey)).Should(Succeed())
						Ω(dash(DashboardCommand{CommandType: command})).Should(Succeed())
						Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
						Ω(le()).Should(beCustomized())
					},
					Entry("game on", DashboardGameOn, EmailGameOn),
					Entry("no game", DashboardNoGame, EmailNoGame),
				)

				It("uses the drafts for the emails Disco sends on its own on Friday and Saturday, then forgets them for the new week", func() {
					Ω(saveDraft(EmailGameOn, turkey)).Should(Succeed())
					reminder := turkey
					reminder.Message = "Bring the **cousins** today"
					Ω(saveDraft(EmailReminder, reminder)).Should(Succeed())
					fire(StatePlanSent)
					outbox.Clear()

					fire(StateGameOnSent)
					Ω(clock.Time()).Should(BeOn(time.Friday, 6, testConfig.Offset))
					Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
					Ω(le()).Should(beCustomized())
					Ω(le()).Should(HaveNoCounts())

					fire(StateReminderSent)
					Ω(clock.Time()).Should(BeOn(time.Saturday, 6, testConfig.Offset))
					Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
					Ω(le()).Should(HaveSubject("Reminder: GAME ON TODAY! " + gameDate + testConfig.NewTime))
					Ω(le()).Should(HaveText(And(HavePrefix("🦃 Burn off the turkey\n"), ContainSubstring("Bring the cousins today\n"))))

					fire(StatePending)
					Ω(disco.GetSnapshot().Drafts).Should(BeEmpty())
					fire(StatePlanSent)
					fire(StateGameOnSent)
					Ω(le()).Should(beStandard("🎉 GAME ON!\n"))
				})

				It("previews both drafts when it asks to call game on, and uses them for either answer or none", func() {
					Ω(saveDraft(EmailGameOn, turkey)).Should(Succeed())
					noGame := turkey
					noGame.Headline = "Too much turkey"
					Ω(saveDraft(EmailNoGame, noGame)).Should(Succeed())
					toAsk(8, StateRequestedGameOnApproval)
					Ω(le()).Should(BeSentTo(conf.BossEmail))
					Ω(le()).Should(HaveHTML(And(ContainSubstring("Burn off the turkey"), ContainSubstring("Too much turkey"))))
					expectEmbedded(le(), disco.TemplateData().Previews()[EmailGameOn], disco.TemplateData().Previews()[EmailNoGame])

					fire(StateGameOnSent)
					Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
					Ω(le()).Should(beCustomized())
				})

				DescribeTable("uses the draft of the email an answer sends",
					func(count int, state SaturdayDiscoState, answer DashboardCommandType, email EmailName) {
						Ω(saveDraft(email, turkey)).Should(Succeed())
						toAsk(count, state)
						outbox.Clear()
						Ω(ask(answer, state)).Should(Succeed())
						Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
						Ω(le()).Should(beCustomized())
					},
					Entry("approving game on", 8, StateRequestedGameOnApproval, DashboardApprove, EmailGameOn),
					Entry("denying game on", 8, StateRequestedGameOnApproval, DashboardDeny, EmailNoGame),
					Entry("approving no game", 7, StateRequestedNoGameApproval, DashboardApprove, EmailNoGame),
				)

				It("previews the draft when it asks to call no game, and uses it when the boss doesn't answer", func() {
					Ω(saveDraft(EmailNoGame, turkey)).Should(Succeed())
					toAsk(7, StateRequestedNoGameApproval)
					Ω(le()).Should(BeSentTo(conf.BossEmail))
					Ω(le()).Should(HaveHTML(ContainSubstring("Burn off the turkey")))
					expectEmbedded(le(), disco.TemplateData().Previews()[EmailNoGame])
					fire(StateNoGameSent)
					Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
					Ω(le()).Should(beCustomized())
				})

				It("forgets the drafts when the boss resets the week", func() {
					Ω(saveDraft(EmailGameOn, turkey)).Should(Succeed())
					Ω(dash(DashboardCommand{CommandType: DashboardReset})).Should(Succeed())
					Ω(disco.GetSnapshot().Drafts).Should(BeEmpty())
				})

				It("previews a draft over the standard email, ignoring and keeping the saved one", func() {
					Ω(saveDraft(EmailGameOn, turkey)).Should(Succeed())
					preview, err := disco.TemplateData().PreviewDraft(EmailGameOn, scoreboard.Draft{Headline: " Only this "})
					Ω(err).ShouldNot(HaveOccurred())
					Ω(preview.Subject).Should(Equal("GAME ON THIS SATURDAY! " + gameDate + testConfig.NewTime))
					Ω(preview.HTML).Should(And(ContainSubstring(">Only this<"), ContainSubstring("🎉"), Not(ContainSubstring("turkey"))))
					Ω(disco.GetSnapshot().Drafts).Should(Equal(Drafts{EmailGameOn: turkey}))

					_, err = disco.TemplateData().PreviewDraft("floop", turkey)
					Ω(err).Should(MatchError(ContainSubstring("unknown email")))
					_, err = disco.TemplateData().PreviewDraft(EmailGameOn, scoreboard.Draft{GIF: scoreboard.GIF{URL: "http://example.com/x.gif"}})
					Ω(err).Should(MatchError(ContainSubstring("https://")))
				})

				It("tells the page about every email, with its standard look, and what is saved", func() {
					Ω(saveDraft(EmailGameOn, turkey)).Should(Succeed())
					var data struct {
						Emails []map[string]string
						Drafts Drafts
					}
					Ω(json.Unmarshal([]byte(disco.TemplateData().JSONForBoss()), &data)).Should(Succeed())
					Ω(data.Emails).Should(HaveExactElements(
						Equal(map[string]string{"name": "invitation", "label": "Invitation", "subject": "Saturday Bible Park Frisbee " + gameDate + testConfig.NewTime, "emoji": "🥏", "headline": "Who’s in?"}),
						Equal(map[string]string{"name": "badger", "label": "Badger", "subject": "Last Call! " + gameDate + testConfig.NewTime, "emoji": "📣", "headline": "Last call!"}),
						Equal(map[string]string{"name": "game_on", "label": "Game on", "subject": "GAME ON THIS SATURDAY! " + gameDate + testConfig.NewTime, "emoji": "🎉", "headline": "GAME ON!"}),
						Equal(map[string]string{"name": "no_game", "label": "No game", "subject": "No Saturday Game This Week " + gameDate, "emoji": "😕", "headline": "No game"}),
						Equal(map[string]string{"name": "reminder", "label": "Reminder", "subject": "Reminder: GAME ON TODAY! " + gameDate + testConfig.NewTime, "emoji": "🥏", "headline": "Game on TODAY!"}),
					))
					Ω(data.Drafts).Should(Equal(Drafts{EmailGameOn: turkey}))
				})

				Describe("the subject", func() {
					subject := func(text string) scoreboard.Draft { return scoreboard.Draft{Subject: text} }
					setSubject := func(email EmailName, text string) {
						GinkgoHelper()
						Ω(saveDraft(email, subject(text))).Should(Succeed())
					}

					DescribeTable("is the boss's in every list email, with any new start time after it when there's a game",
						func(email EmailName, aboutAGame bool, send func()) {
							setSubject(email, " Turkey\nbowl ")
							send()
							Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
							expected := "Turkey bowl"
							if aboutAGame {
								expected += testConfig.NewTime
							}
							Ω(le()).Should(HaveSubject(expected))
						},
						Entry("the invitation", EmailInvitation, true, func() { startPoll() }),
						Entry("the badger", EmailBadger, true, func() {
							startPoll()
							Ω(dash(DashboardCommand{CommandType: DashboardBadger})).Should(Succeed())
						}),
						Entry("game on now", EmailGameOn, true, func() {
							Ω(dash(DashboardCommand{CommandType: DashboardGameOn})).Should(Succeed())
						}),
						Entry("no game now", EmailNoGame, false, func() {
							Ω(dash(DashboardCommand{CommandType: DashboardNoGame})).Should(Succeed())
						}),
						Entry("the reminder", EmailReminder, true, func() {
							Ω(dash(DashboardCommand{CommandType: DashboardGameOn})).Should(Succeed())
							fire(StateReminderSent)
						}),
					)

					It("is the boss's in the game on Disco sends on its own on Friday", func() {
						setSubject(EmailGameOn, "Turkey bowl")
						fire(StatePlanSent)
						fire(StateGameOnSent)
						Ω(clock.Time()).Should(BeOn(time.Friday, 6, testConfig.Offset))
						Ω(le()).Should(BeSentTo(conf.SaturdayDiscoList))
						Ω(le()).Should(HaveSubject("Turkey bowl" + testConfig.NewTime))
					})

					It("doesn't say NEW TIME twice when the boss already ended with it", func() {
						setSubject(EmailInvitation, "Turkey bowl - NEW TIME 10:30am")
						startPoll()
						Ω(le()).Should(HaveSubject("Turkey bowl - NEW TIME 10:30am"))
						expectSignUpLinks(le(), disco.GetSnapshot().PlayerGUID, "Turkey bowl - NEW TIME 10:30am")
					})

					It("is what a reply from the invitation or the badger is addressed with", func() {
						setSubject(EmailInvitation, "Turkey bowl & pie+")
						setSubject(EmailBadger, "Hurry")
						startPoll()
						sent := le().Subject
						Ω(sent).Should(Equal("Turkey bowl & pie+" + testConfig.NewTime))
						expectSignUpLinks(le(), disco.GetSnapshot().PlayerGUID, sent)
						Ω(dash(DashboardCommand{CommandType: DashboardBadger})).Should(Succeed())
						Ω(le()).Should(HaveSubject("Hurry" + testConfig.NewTime))
						expectSignUpLinks(le(), disco.GetSnapshot().PlayerGUID, sent)
					})

					It("is shown to the boss as typed in the nudge and in an approval request", func() {
						const typed = `"Turkey" *bowl* <b> [here](http://x.com)`
						setSubject(EmailBadger, typed)
						setSubject(EmailGameOn, typed)
						startPoll()
						outbox.Clear()
						shown := func(label string) OmegaMatcher {
							heading := label + " Email - Subject: " + typed + testConfig.NewTime
							return And(
								HaveText(ContainSubstring("---\n\n"+heading+"\n\n")),
								HaveHTML(ContainSubstring("<hr>\n\n<p><strong>"+html.EscapeString(heading)+"</strong></p>\n")),
							)
						}
						fire(StateAwaitingCall)
						Ω(le()).Should(BeSentTo(conf.BossEmail))
						Ω(le()).Should(shown("Badger"))
						setCount(playerEmail, 8)
						outbox.Clear()
						fire(StateRequestedGameOnApproval)
						Ω(le()).Should(BeSentTo(conf.BossEmail))
						Ω(le()).Should(shown("Game On"))
					})

					It("is previewed as it would be sent, next to the standard one", func() {
						setSubject(EmailGameOn, "Saved")
						preview, err := disco.TemplateData().PreviewDraft(EmailGameOn, subject(" Turkey\nbowl "))
						Ω(err).ShouldNot(HaveOccurred())
						Ω(preview.Subject).Should(Equal("Turkey bowl" + testConfig.NewTime))
						Ω(preview.StandardSubject).Should(Equal("GAME ON THIS SATURDAY! " + gameDate + testConfig.NewTime))

						preview, err = disco.TemplateData().PreviewDraft(EmailGameOn, scoreboard.Draft{})
						Ω(err).ShouldNot(HaveOccurred())
						Ω(preview.Subject).Should(Equal("GAME ON THIS SATURDAY! " + gameDate + testConfig.NewTime))
						Ω(disco.GetSnapshot().Drafts).Should(Equal(Drafts{EmailGameOn: {Subject: "Saved"}}))

						_, err = disco.TemplateData().PreviewDraft(EmailGameOn, subject(strings.Repeat("x", 151)))
						Ω(err).Should(MatchError(ContainSubstring("the subject is too long")))
					})

					It("previews the reply link with the saved invitation's subject, or the one being tried", func() {
						replyWith := func(text string) OmegaMatcher {
							return ContainSubstring("?subject=" + strings.ReplaceAll(neturl.QueryEscape("Re: "+text+testConfig.NewTime), "+", "%20") + "&amp;body=in")
						}
						setSubject(EmailInvitation, "Saved")
						badger, err := disco.TemplateData().PreviewDraft(EmailBadger, scoreboard.Draft{})
						Ω(err).ShouldNot(HaveOccurred())
						Ω(badger.HTML).Should(replyWith("Saved"))
						invitation, err := disco.TemplateData().PreviewDraft(EmailInvitation, subject("Tried"))
						Ω(err).ShouldNot(HaveOccurred())
						Ω(invitation.HTML).Should(replyWith("Tried"))
					})
				})
			})

			Describe("what the boss sees", func() {
				bossJSON := func() map[string]any {
					GinkgoHelper()
					var out map[string]any
					Ω(json.Unmarshal([]byte(disco.TemplateData().JSONForBoss()), &out)).Should(Succeed())
					return out
				}

				It("describes a week with no poll, with previews that carry no counts", func() {
					fire(StatePlanSent)
					data := bossJSON()
					Ω(data).Should(HaveKeyWithValue("state", "plan_sent"))
					Ω(data).Should(HaveKeyWithValue("poll", false))
					Ω(data).Should(HaveKeyWithValue("ask", ""))
					Ω(data).Should(HaveKeyWithValue("bossUrl", bossURL()))
					Ω(data).Should(HaveKeyWithValue("gameDate", gameDate))
					Ω(data).Should(HaveKeyWithValue("whatsNext", ContainSubstring("Game on goes to the list "+fridayCall().Format("Monday 1/2 3:04pm"))))
					Ω(data).Should(HaveKeyWithValue("allowed", And(
						HaveKeyWithValue("runPoll", true),
						HaveKeyWithValue("approve", false),
						HaveKeyWithValue("gameOn", true),
						HaveKeyWithValue("setCount", false),
						HaveKeyWithValue("badger", false),
					)))
					Ω(data).Should(HaveKeyWithValue("lastBadgerAt", ""))
					Ω(data).Should(HaveKeyWithValue("recommendation", HaveKeyWithValue("text", "Looks fine, no poll needed")))
					Ω(data).Should(HaveKeyWithValue("forecast", HaveKeyWithValue("temperature", BeNumerically("==", 72))))

					previews := data["previews"].(map[string]any)
					Ω(previews).Should(HaveKey("invitation"))
					Ω(previews).Should(HaveKey("game_on"))
					Ω(previews).Should(HaveKey("no_game"))
					Ω(previews).ShouldNot(HaveKey("badger"))
					Ω(previews["invitation"]).Should(HaveKeyWithValue("subject", "Saturday Bible Park Frisbee "+gameDate+testConfig.NewTime))
					Ω(previews["game_on"]).Should(HaveKeyWithValue("subject", "GAME ON THIS SATURDAY! "+gameDate+testConfig.NewTime))
					Ω(previews["game_on"]).Should(HaveKeyWithValue("html", And(ContainSubstring("GAME ON!"), Not(MatchRegexp(`(?i)\d players?|signed up`)))))
					Ω(previews["no_game"]).Should(HaveKeyWithValue("html", And(ContainSubstring("No game"), Not(MatchRegexp(`(?i)\d players?|signed up|missed your reply`)))))
				})

				It("describes a poll week before the Thursday check, with previews that carry counts and each player's emails", func() {
					startPoll()
					interpreter.SetCommand(Command{CommandType: CommandPlayerSetCount, Count: 7})
					handleIncomingEmail(mail.E().WithFrom(playerEmail).WithTo(conf.SaturdayDiscoList).WithSubject("hey").WithBody("in +6"))
					Eventually(disco.GetSnapshot).Should(HaveCount(7))
					data := bossJSON()
					Ω(data).Should(HaveKeyWithValue("state", "invite_sent"))
					Ω(data).Should(HaveKeyWithValue("poll", true))
					Ω(data).Should(HaveKeyWithValue("ask", ""))
					Ω(data).Should(HaveKeyWithValue("total", BeNumerically("==", 7)))
					Ω(data).Should(HaveKeyWithValue("hasQuorum", false))
					Ω(data).Should(HaveKeyWithValue("whatsNext", ContainSubstring("only nudge you about a badger if we're short")))
					Ω(data).Should(HaveKeyWithValue("lastBadgerAt", ""))
					Ω(data).Should(HaveKeyWithValue("allowed", And(
						HaveKeyWithValue("runPoll", false),
						HaveKeyWithValue("approve", false),
						HaveKeyWithValue("deny", false),
						HaveKeyWithValue("delay", false),
						HaveKeyWithValue("setCount", true),
						HaveKeyWithValue("badger", true),
					)))
					Ω(data).Should(HaveKeyWithValue("participants", ConsistOf(And(
						HaveKeyWithValue("address", "player@example.com"),
						HaveKeyWithValue("count", BeNumerically("==", 7)),
						HaveKeyWithValue("emails", ConsistOf(HaveKeyWithValue("text", ContainSubstring("in +6")))),
					))))

					previews := data["previews"].(map[string]any)
					Ω(previews).ShouldNot(HaveKey("invitation"))
					Ω(previews["badger"]).Should(HaveKeyWithValue("subject", "Last Call! "+gameDate+testConfig.NewTime))
					Ω(previews["badger"]).Should(HaveKeyWithValue("html", ContainSubstring("player <b>(7)</b>")))
					Ω(previews["no_game"]).Should(HaveKeyWithValue("html", And(ContainSubstring("<b>7 players</b>"), ContainSubstring("player <b>(7)</b>"))))
					Ω(previews["game_on"]).Should(HaveKeyWithValue("html", And(ContainSubstring("GAME ON!"), ContainSubstring("<b>7 players</b>"))))
				})

				It("describes the wait for the Friday call, and then the ask", func() {
					startPoll()
					setCount(playerEmail, 8)
					fire(StateAwaitingCall)
					data := bossJSON()
					Ω(data).Should(HaveKeyWithValue("state", "awaiting_call"))
					Ω(data).Should(HaveKeyWithValue("ask", ""))
					Ω(data).Should(HaveKeyWithValue("whatsNext", ContainSubstring("then ask you to call game on or no game")))
					Ω(data).Should(HaveKeyWithValue("allowed", And(
						HaveKeyWithValue("approve", false),
						HaveKeyWithValue("badger", true),
					)))
					Ω(data["previews"]).Should(HaveKey("badger"))

					fire(StateRequestedGameOnApproval)
					data = bossJSON()
					Ω(data).Should(HaveKeyWithValue("ask", "game_on"))
					Ω(data).Should(HaveKeyWithValue("whatsNext", ContainSubstring("Waiting on you: call game on?")))
					Ω(data).Should(HaveKeyWithValue("allowed", And(
						HaveKeyWithValue("approve", true),
						HaveKeyWithValue("deny", true),
						HaveKeyWithValue("delay", true),
						HaveKeyWithValue("badger", true),
					)))
				})

				It("reports when the last badger went out, and stops offering one once the call is out", func() {
					startPoll()
					setCount(playerEmail, 7)
					Ω(dash(DashboardCommand{CommandType: DashboardBadger})).Should(Succeed())
					sent := clock.Time().In(clockpkg.Timezone).Format("Monday 1/2 3:04pm")
					Ω(bossJSON()).Should(HaveKeyWithValue("lastBadgerAt", sent))

					Ω(dash(DashboardCommand{CommandType: DashboardGameOn})).Should(Succeed())
					data := bossJSON()
					Ω(data).Should(HaveKeyWithValue("lastBadgerAt", sent))
					Ω(data).Should(HaveKeyWithValue("allowed", HaveKeyWithValue("badger", false)))
					Ω(data["previews"]).ShouldNot(HaveKey("badger"))
				})
			})
		})
	}
})

// resettingInterpreter resets the week while it is interpreting a player's email
type resettingInterpreter struct {
	disco *SaturdayDisco
}

func (r *resettingInterpreter) InterpretEmail(email mail.Email, count int) (Command, error) {
	err := r.disco.HandleDashboardCommand(DashboardCommand{CommandType: DashboardReset})
	return Command{CommandType: CommandPlayerSetCount, Email: email, EmailAddress: email.From, Count: 2}, err
}

func expectSignUpLinks(email mail.Email, guid string, invitationSubject string) {
	GinkgoHelper()
	url := "https://www.sedenverultimate.net/saturday/" + guid
	for label, link := range map[string]string{
		"🙋 I’m in!": url + "?in=1",
		"Me +1":     url + "?in=2",
		"Me +2":     url + "?in=3",
		"More…":     url,
	} {
		Ω(linksIn(email)).Should(HaveKeyWithValue(label, link))
		Ω(email).Should(HaveText(ContainSubstring("- " + label + " (" + link + ")")))
	}
	Ω(email).Should(HaveText(ContainSubstring("Or just reply “in” to this email.")))

	reply, err := neturl.Parse(linksIn(email)["reply “in”"])
	Ω(err).ShouldNot(HaveOccurred())
	Ω(reply.Scheme).Should(Equal("mailto"))
	Ω(reply.Opaque).Should(Equal("saturday-disco@sedenverultimate.net"))
	Ω(reply.RawQuery).ShouldNot(ContainSubstring("+"))
	Ω(reply.Query()).Should(Equal(neturl.Values{"subject": {"Re: " + invitationSubject}, "body": {"in"}}))
}

func linksIn(email mail.Email) map[string]string {
	links := map[string]string{}
	for _, match := range regexp.MustCompile(`<a href="([^"]*)"[^>]*>([^<]*)</a>`).FindAllStringSubmatch(email.HTML, -1) {
		links[html.UnescapeString(match[2])] = html.UnescapeString(match[1])
	}
	return links
}

func expectEmbedded(email mail.Email, previews ...scoreboard.Preview) {
	GinkgoHelper()
	Ω(email).Should(HaveHTML(HavePrefix("<p>Hey boss,</p>")))
	for _, preview := range previews {
		Ω(email).Should(HaveHTML(ContainSubstring("Subject: " + preview.Subject + "</strong></p>\n\n" + preview.HTML)))
	}
	Ω(email).Should(HaveText(Not(ContainSubstring("<"))))
}

type gate struct {
	closed atomic.Pointer[chan struct{}]
}

func (g *gate) shut() func() {
	c := make(chan struct{})
	g.closed.Store(&c)
	release := sync.OnceFunc(func() { close(c) })
	DeferCleanup(release)
	return release
}

func (g *gate) wait() {
	if c := g.closed.Load(); c != nil {
		<-*c
	}
}

type gatedDB struct {
	*s3db.FakeS3DB
	gate gate
}

func (g *gatedDB) PutObject(key string, data []byte) error {
	g.gate.wait()
	return g.FakeS3DB.PutObject(key, data)
}

type gatedOutbox struct {
	*mail.FakeOutbox
	gate gate
}

func (g *gatedOutbox) SendEmail(email mail.Email) error {
	g.gate.wait()
	return g.FakeOutbox.SendEmail(email)
}
