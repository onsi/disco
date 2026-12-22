package lunchtimedisco_test

import (
	"encoding/json"
	"errors"
	"fmt"
	stdlibhtml "html"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	clockpkg "github.com/onsi/disco/clock"
	. "github.com/onsi/disco/lunchtimedisco"
	"github.com/onsi/disco/mail"
	"github.com/onsi/disco/scoreboard"
)

var _ = Describe("The lunchtime emails", func() {
	var web *lunchtimeWeb

	const mapLink = `<a href="https://maps.app.goo.gl/P1vm2nkZdYLGZbxb9" target="_blank"`
	const boss = mail.EmailAddress("Boss <boss@example.com>")

	send := func(commandType CommandType) mail.Email {
		GinkgoHelper()
		web.outbox.Clear()
		web.command(BossCommand{CommandType: commandType})
		Ω(web.outbox.Emails()).Should(HaveLen(1))
		return web.outbox.LastEmail()
	}
	sendAny := func(name EmailName) mail.Email {
		GinkgoHelper()
		switch name {
		case EmailInvitation:
			return send(CommandAdminInvite)
		case EmailNoInvitation:
			return send(CommandAdminNoInvite)
		case EmailBadger:
			return send(CommandAdminBadger)
		case EmailNoGame:
			return send(CommandAdminNoGame)
		}
		web.outbox.Clear()
		web.callGame("F", "")
		if name == EmailReminder {
			web.outbox.Clear()
			web.clock.Fire()
			Eventually(web.disco.GetSnapshot).Should(HaveState(StateReminderSent))
		}
		Ω(web.outbox.Emails()).Should(HaveLen(1))
		return web.outbox.LastEmail()
	}
	allSix := []any{
		Entry(nil, EmailInvitation), Entry(nil, EmailNoInvitation), Entry(nil, EmailBadger),
		Entry(nil, EmailGameOn), Entry(nil, EmailNoGame), Entry(nil, EmailReminder),
	}
	pickerURL := func() string {
		return "https://www.sedenverultimate.net/lunchtime/" + web.disco.GetSnapshot().GUID
	}

	BeforeEach(func() {
		web = serveLunchtimeDisco()
	})

	Describe("the standard emails", func() {
		BeforeEach(func() {
			web.signUp("Onsi Fakhouri <onsijoe@gmail.com>", "A", "F")
			web.signUp("Jane Player <jane@example.com>", "F")
		})

		DescribeTable("the invitation and the badger show the calendar, where to play and what to bring",
			func(name EmailName, subject string, opening string) {
				email := sendAny(name)
				Ω(email).Should(HaveSubject(subject))
				Ω(email).Should(BeFrom(boss))
				Ω(email).Should(BeSentTo(web.conf.LunchtimeDiscoList, boss))
				Ω(email).Should(HaveText(HavePrefix(opening + `- 🙋 Pick my times (` + pickerURL() + `)

Who can make it so far

Tuesday 9/26
10AM: 1 player - 🌤️ 72º - Onsi
11AM: 0 players - 🌤️ 72º
12PM: 0 players - 🌤️ 72º
1PM: 0 players - 🌤️ 72º

Wednesday 9/27
10AM: 0 players - 🌤️ 72º
11AM: 2 players - 🌤️ 72º - Onsi, Jane
`)))
				Ω(email).Should(HaveText(HaveSuffix(`1PM: 0 players - 🌤️ 72º

- 🙋 Pick my times (` + pickerURL() + `)

Where: James Bible Park (https://maps.app.goo.gl/P1vm2nkZdYLGZbxb9)
Bring: Red shirt, Blue shirt

We also play on Saturday mornings.
Disco 🪩
sedenverultimate.net (https://www.sedenverultimate.net)`)))
				Ω(email).Should(HaveText(And(ContainSubstring("Thursday 9/28\n10AM"), ContainSubstring("Friday 9/29\n10AM"))))
				Ω(strings.Count(email.HTML, `<a href="`+pickerURL()+`"`)).Should(Equal(18))
				Ω(email).Should(HaveHTML(ContainSubstring("background:#f5c542")))
				Ω(email).Should(HaveHTML(ContainSubstring(mapLink)))
			},
			Entry(nil, EmailInvitation, "Lunchtime Bible Park Frisbee - Week of 9/25", "🥗 Lunch frisbee?\nWeek of 9/25\n\n"),
			Entry(nil, EmailBadger, "Need more players for Lunchtime game - week of 9/25", "📣 We need players!\nWeek of 9/25\n\nWe're still looking for players.  Can anyone else join?\n\n"),
		)

		DescribeTable("game on and the reminder show the game, its weather, and who's in",
			func(name EmailName, subject string, opening string) {
				email := sendAny(name)
				Ω(email).Should(HaveSubject(subject))
				Ω(email).Should(BeSentTo(web.conf.LunchtimeDiscoList, boss))
				Ω(email).Should(HaveText(Equal(opening + `
Wednesday 9/27 at 11:00am

Weather Forecast: 🌤️ Partly Cloud: 😎 72ºF | 💧 10% | 💨 8 mph

Where: James Bible Park (https://maps.app.goo.gl/P1vm2nkZdYLGZbxb9)
Bring: Red shirt, Blue shirt

2 players 🎉
Onsi and Jane

- 🙋 Join us (` + pickerURL() + `)

We also play on Saturday mornings.
Disco 🪩
sedenverultimate.net (https://www.sedenverultimate.net)`)))
				Ω(email).Should(HaveHTML(ContainSubstring("background:#2dad6c")))
				Ω(email).Should(HaveHTML(ContainSubstring(mapLink)))
			},
			Entry(nil, EmailGameOn, "GAME ON! Wednesday 9/27 at 11:00am", "🎉 GAME ON!"),
			Entry(nil, EmailReminder, "Reminder: GAME ON TODAY! Wednesday 9/27 at 11:00am", "🥏 Game on TODAY!"),
		)

		DescribeTable("no game and no invitation are short",
			func(name EmailName, subject string) {
				email := sendAny(name)
				Ω(email).Should(HaveSubject(subject))
				Ω(email).Should(BeSentTo(web.conf.LunchtimeDiscoList, boss))
				Ω(email).Should(HaveText(Equal(`😕 No lunch game
Week of 9/25

We’ll try again next week!

We also play on Saturday mornings.
Disco 🪩
sedenverultimate.net (https://www.sedenverultimate.net)`)))
				Ω(email).Should(HaveHTML(ContainSubstring("background:#c73e1d")))
			},
			Entry(nil, EmailNoGame, "No Lunchtime Game This Week"),
			Entry(nil, EmailNoInvitation, "No Lunchtime Bible Park Frisbee This Week"),
		)
	})

	It("escapes players' names, and never shows a whole address", func() {
		web.signUp("Eve&Co Player <eve@example.com>", "F")
		web.signUp("weird@example.com <weird@example.com>", "F")
		web.signUp("bare@example.com", "F")
		for _, name := range []EmailName{EmailInvitation, EmailBadger, EmailGameOn, EmailReminder} {
			email := sendAny(name)
			Ω(email.HTML).Should(And(ContainSubstring("Eve&amp;Co"), ContainSubstring("Weird"), ContainSubstring("bare")), string(name))
			Ω(email.HTML).ShouldNot(MatchRegexp(`(?i)eve&co|@example`), string(name))
			Ω(email.Text).ShouldNot(MatchRegexp(`(?i)@example`), string(name))
		}
	})

	It("leaves the weather out of the calendar, and says so for the game, when there is no forecast", func() {
		web.forecaster.SetError(errors.New("weather.gov is down"))
		Ω(send(CommandAdminInvite)).Should(HaveText(And(ContainSubstring("10AM: 0 players\n11AM: 0 players\n"), Not(ContainSubstring("º")))))
		Ω(sendAny(EmailGameOn)).Should(HaveText(ContainSubstring("The weather forecast isn’t available yet")))
	})

	Describe("a full week", func() {
		BeforeEach(func() {
			for i := range 12 {
				web.signUp(mail.EmailAddress(fmt.Sprintf("Maximiliana-Josephine-Alexandra Player <p%d@example.com>", i)), GameKeys...)
			}
		})

		It("stays far below the size at which Gmail clips a message", func() {
			web.saveDraft(EmailInvitation, scoreboard.Draft{Message: strings.Repeat("Come play! ", 450)})
			email := send(CommandAdminInvite)
			Ω(strings.Count(email.HTML, "Maximiliana-Josephine-Alexandra")).Should(Equal(16 * 12))
			Ω(len(email.HTML)).Should(BeNumerically("<", 80*1024))
		})

		It("fits a narrow phone", func() {
			email := send(CommandAdminInvite)
			b.SetWindowSize(320, 700)
			b.Navigate(appURL + "/healthz")
			b.Run(fmt.Sprintf(`document.body.style.margin = 0; document.body.innerHTML = %q`, email.HTML))
			slots := b.ByCSS(`td[width="25%"]`)
			Eventually(slots).Should(b.HaveCount(16))
			Eventually(`document.documentElement.scrollWidth`).Should(b.EvaluateTo(BeNumerically("==", 320)))
			Eventually(slots.Nth(3)).Should(b.HaveBoundingBox(HaveField("Width", BeNumerically(">", 50))))
			Eventually(slots.Nth(2)).Should(b.BeLeftOf(slots.Nth(3)))
			Eventually(slots.Nth(3)).Should(b.Encloses(b.ByCSS(`td[width="25%"] a`).Nth(3)))
			Eventually(`[...document.querySelectorAll('td[width="25%"] a')].every(a => a.scrollWidth <= a.clientWidth)`).Should(b.EvaluateTo(BeTrue()))
		})
	})

	Describe("the thread", func() {
		It("replies to the captured email, and the preview says so", func() {
			web.disco.HandleIncomingEmail(send(CommandAdminInvite))
			Eventually(web.disco.GetSnapshot).Should(HaveField("ThreadEmail.IsZero()", BeFalse()))
			id := web.disco.GetSnapshot().ThreadEmail.MessageID

			email := sendAny(EmailGameOn)
			Ω(email.InReplyTo).Should(Equal(id))
			Ω(email).Should(HaveSubject("Re: Lunchtime Bible Park Frisbee - Week of 9/25"))
			preview, err := web.disco.TemplateData().PreviewDraft(EmailGameOn, scoreboard.Draft{}, GameChoice{})
			Ω(err).ShouldNot(HaveOccurred())
			Ω(preview.Subject).Should(Equal(email.Subject))
			Ω(preview.HTML).Should(Equal(email.HTML))
		})

		It("sends the boss's subject as written, still replying to it, and keeps the thread's for the rest", func() {
			web.disco.HandleIncomingEmail(send(CommandAdminInvite))
			Eventually(web.disco.GetSnapshot).Should(HaveField("ThreadEmail.IsZero()", BeFalse()))
			id := web.disco.GetSnapshot().ThreadEmail.MessageID
			web.saveDraft(EmailGameOn, scoreboard.Draft{Subject: "Turkey bowl"})

			email := sendAny(EmailGameOn)
			Ω(email).Should(HaveSubject("Turkey bowl"))
			Ω(email.InReplyTo).Should(Equal(id))
			preview, err := web.disco.TemplateData().PreviewDraft(EmailGameOn, scoreboard.Draft{Subject: "Turkey bowl"}, GameChoice{})
			Ω(err).ShouldNot(HaveOccurred())
			Ω(preview.Subject).Should(Equal("Turkey bowl"))
			Ω(preview.StandardSubject).Should(Equal("Re: Lunchtime Bible Park Frisbee - Week of 9/25"))

			email = sendAny(EmailNoGame)
			Ω(email).Should(HaveSubject("Re: Lunchtime Bible Park Frisbee - Week of 9/25"))
			Ω(email.InReplyTo).Should(Equal(id))
		})
	})

	Describe("the boss's emails", func() {
		status := func() mail.Email {
			GinkgoHelper()
			web.outbox.Clear()
			web.signUp("Onsi Fakhouri <onsijoe@gmail.com>", "A", "F")
			return web.outbox.LastEmail()
		}

		It("add the calendar, untouched by markdown, with all of the weather", func() {
			email := status()
			calendar := email.HTML[strings.Index(email.HTML, "<table"):]
			Ω(calendar).Should(HavePrefix(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="max-width:520px">`))
			Ω(calendar).ShouldNot(MatchRegexp(`<p>|&rdquo;|&ldquo;`))
			Ω(strings.Count(calendar, `<a href="`+pickerURL()+`"`)).Should(Equal(16))
			Ω(email).Should(HaveHTML(ContainSubstring(`<strong><a href="` + pickerURL() + `" target="_blank">Click here to sign up</a></strong>`)))
			Ω(email).Should(HaveText(And(
				ContainSubstring("Dashboard: https://www.sedenverultimate.net/lunchtime/"+web.disco.GetSnapshot().BossGUID),
				ContainSubstring("Signup URL: "+pickerURL()),
				ContainSubstring("Current State: pending"),
				ContainSubstring("Next Event on: Sunday 9/24 6:00am"),
				ContainSubstring("Game On sent: No"),
				ContainSubstring("Game Off sent: false"),
				ContainSubstring("Tuesday 9/26\n10AM: 1 player - 🌤️ 72ºF 💧10% 💨8 mph - Onsi\n"),
			)))
		})

		It("are the daily ping and the startup email too", func() {
			web.outbox.Clear()
			web.clock.Fire()
			Eventually(web.outbox.LastEmail).Should(HaveText(And(ContainSubstring("Here's the latest"), ContainSubstring("Friday 9/29\n10AM: 0 players"))))
			web.boot()
			Ω(web.outbox.LastEmail()).Should(HaveText(And(ContainSubstring("I'm up and running now"), ContainSubstring("Friday 9/29\n10AM: 0 players"))))
		})

		It("show the game instead once it's called", func() {
			web.callGame("F", "11:30am")
			email := status()
			Ω(email).Should(HaveHTML(Not(ContainSubstring("<table"))))
			Ω(email).Should(HaveHTML(And(ContainSubstring(mapLink), ContainSubstring(`>Click here to sign up</a>`))))
			Ω(email).Should(HaveText(And(
				ContainSubstring("Game On sent: For Wednesday 9/27 at 11:30am"),
				ContainSubstring("When: Wednesday 9/27 at 11:30am"),
				ContainSubstring("Who: Onsi"),
				ContainSubstring("Forecast: 🌤️ Partly Cloud: 😎 72ºF | 💧 10% | 💨 8 mph"),
			)))
		})
	})

	Describe("drafts", func() {
		draft := scoreboard.Draft{Emoji: "🦃", Headline: "<Turkey>", Message: "Bring the **cousins**", GIF: scoreboard.GIF{URL: "https://media.example.com/turkey.gif", Alt: "a turkey"}}
		beCustomized := func() OmegaMatcher {
			return HaveHTML(And(
				ContainSubstring("🦃"), ContainSubstring("&lt;Turkey&gt;"), ContainSubstring("Bring the <strong>cousins</strong>"),
				ContainSubstring(`<img src="https://media.example.com/turkey.gif" alt="a turkey"`),
			))
		}

		DescribeTable("customize the email they're for", append([]any{func(name EmailName) {
			web.saveDraft(name, draft)
			email := sendAny(name)
			Ω(email).Should(beCustomized())
			Ω(email).ShouldNot(HaveHTML(ContainSubstring("still looking for players")))
		}}, allSix...)...)

		DescribeTable("give the email they're for its subject, on one line", append([]any{func(name EmailName) {
			web.saveDraft(name, scoreboard.Draft{Subject: " Turkey\nbowl "})
			Ω(sendAny(name)).Should(HaveSubject("Turkey bowl"))
		}}, allSix...)...)

		DescribeTable("leave the other emails alone", append([]any{func(name EmailName) {
			for _, other := range []EmailName{EmailInvitation, EmailNoInvitation, EmailBadger, EmailGameOn, EmailNoGame, EmailReminder} {
				if other != name {
					web.saveDraft(other, draft)
				}
			}
			Ω(sendAny(name)).ShouldNot(HaveHTML(ContainSubstring("Turkey")))
		}}, allSix...)...)

		It("survive a restart, reminder included", func() {
			web.saveDraft(EmailReminder, draft)
			web.callGame("F", "11:30am")
			web.disco.Stop()
			web.clock.SetTime(web.clock.Time().Add(time.Hour))
			web.boot()
			web.outbox.Clear()
			Ω(web.disco.GetSnapshot().Drafts).Should(Equal(scoreboard.Drafts{EmailReminder: draft}))
			web.disco.TemplateData()
			web.clock.Fire()
			Eventually(web.disco.GetSnapshot).Should(HaveState(StateReminderSent))
			Ω(web.outbox.LastEmail()).Should(beCustomized())
			Ω(web.outbox.LastEmail()).Should(HaveHTML(ContainSubstring(">11:30am<")))
		})

		It("are cleared when the week resets", func() {
			web.saveDraft(EmailNoGame, draft)
			send(CommandAdminNoGame)
			web.clock.Fire()
			Eventually(web.disco.GetSnapshot).Should(HaveState(StatePending))
			Ω(web.disco.GetSnapshot().Drafts).Should(BeEmpty())
		})

		It("are copied into a snapshot", func() {
			web.saveDraft(EmailNoGame, draft)
			delete(web.disco.GetSnapshot().Drafts, EmailNoGame)
			Ω(web.disco.GetSnapshot().Drafts).Should(HaveKey(EmailNoGame))
		})

		It("start out empty for a snapshot saved before there were any", func() {
			blob, err := json.Marshal(web.disco.GetSnapshot())
			Ω(err).ShouldNot(HaveOccurred())
			var old map[string]any
			Ω(json.Unmarshal(blob, &old)).Should(Succeed())
			Ω(old).Should(HaveKey("drafts"))
			delete(old, "drafts")
			blob, err = json.Marshal(old)
			Ω(err).ShouldNot(HaveOccurred())
			Ω(web.db.PutObject(KEY, blob)).Should(Succeed())

			guid := web.disco.GetSnapshot().GUID
			web.disco.Stop()
			web.boot()
			Ω(web.disco.GetSnapshot().GUID).Should(Equal(guid))
			Ω(web.disco.GetSnapshot().Drafts).Should(BeEmpty())
			Ω(send(CommandAdminInvite)).Should(HaveHTML(ContainSubstring("Lunch frisbee?")))
			web.saveDraft(EmailBadger, draft)
			Ω(send(CommandAdminBadger)).Should(beCustomized())
		})
	})

	Describe("the boss's commands", func() {
		saved := func() LunchtimeDiscoSnapshot {
			GinkgoHelper()
			blob, err := web.db.FetchObject(KEY)
			Ω(err).ShouldNot(HaveOccurred())
			var snapshot LunchtimeDiscoSnapshot
			Ω(json.Unmarshal(blob, &snapshot)).Should(Succeed())
			return snapshot
		}

		It("are done, sent and backed up, by the time they return", func() {
			web.command(BossCommand{CommandType: CommandAdminInvite})
			Ω(web.outbox.Emails()).Should(HaveLen(1))
			Ω(saved()).Should(HaveState(StateInviteSent))
			web.signUp("Onsi Fakhouri <onsijoe@gmail.com>", "A")
			Ω(saved()).Should(HaveGameCount("A", 1))
			Ω(web.db.FetchObject(PARTICIPANTS_KEY)).Should(ContainSubstring("onsijoe@gmail.com"))
		})

		DescribeTable("refusing one, changing nothing and sending nothing",
			func(command BossCommand, reason string) {
				web.command(BossCommand{CommandType: CommandAdminInvite})
				web.outbox.Clear()
				before := web.disco.GetSnapshot()
				Ω(web.disco.HandleBossCommand(command)).Should(MatchError(ContainSubstring(reason)))
				Ω(web.disco.GetSnapshot()).Should(Equal(before))
				Ω(web.outbox.Emails()).Should(BeEmpty())
			},
			Entry("game on without a game", BossCommand{CommandType: CommandAdminGameOn}, "choose a game"),
			Entry("game on with an unknown game", BossCommand{CommandType: CommandAdminGameOn, GameChoice: GameChoice{GameOnGameKey: "Z"}}, `unknown game: "Z"`),
			Entry("an unknown email's draft", BossCommand{CommandType: CommandSaveDraft, Email: "floop"}, `unknown email: "floop"`),
			Entry("a bad draft", BossCommand{CommandType: CommandSaveDraft, Email: EmailBadger, Draft: scoreboard.Draft{Headline: strings.Repeat("x", 61)}}, "the headline is too long"),
			Entry("capturing a thread", BossCommand{CommandType: CommandCaptureThreadEmail}, "unknown command"),
			Entry("anything else", BossCommand{CommandType: "floop"}, `unknown command: "floop"`),
		)

		DescribeTable("returning the error when the send fails, and emailing the boss about it",
			func(command BossCommand) {
				web.command(BossCommand{CommandType: CommandAdminInvite})
				before := web.disco.GetSnapshot()
				web.outbox.Clear()
				web.outbox.SetError(errors.New("smtp is down"))
				Ω(web.disco.HandleBossCommand(command)).Should(MatchError("smtp is down"))
				Ω(web.outbox.LastEmail()).Should(And(HaveSubject("Help!"), BeSentTo(boss), HaveText(ContainSubstring("smtp is down"))))
				Ω(web.disco.GetSnapshot()).Should(Equal(before))
			},
			Entry(nil, BossCommand{CommandType: CommandAdminInvite}),
			Entry(nil, BossCommand{CommandType: CommandAdminNoInvite}),
			Entry(nil, BossCommand{CommandType: CommandAdminBadger}),
			Entry(nil, BossCommand{CommandType: CommandAdminGameOn, GameChoice: GameChoice{GameOnGameKey: "F", GameOnAdjustedTime: "11:30am"}}),
			Entry(nil, BossCommand{CommandType: CommandAdminNoGame}),
		)

		It("say so once Disco is shutting down", func() {
			web.disco.Stop()
			Eventually(func() error {
				return web.disco.HandleBossCommand(BossCommand{CommandType: CommandSaveDraft, Email: EmailBadger})
			}).Should(MatchError("Disco is shutting down"))
		})
	})

	Describe("previewing", func() {
		readable := func(preview scoreboard.Preview) string { return stdlibhtml.UnescapeString(preview.HTML) }
		preview := func(name EmailName, choice GameChoice) scoreboard.Preview {
			GinkgoHelper()
			preview, err := web.disco.TemplateData().PreviewDraft(name, scoreboard.Draft{Headline: "Trying"}, choice)
			Ω(err).ShouldNot(HaveOccurred())
			Ω(preview.HTML).Should(ContainSubstring("Trying"))
			return preview
		}

		BeforeEach(func() {
			web.signUp("Onsi Fakhouri <onsijoe@gmail.com>", "A", "F")
			web.signUp("Jane Player <jane@example.com>", "F")
		})

		DescribeTable("an email about a game",
			func(name EmailName, prefix string) {
				By("taking the best-attended time as an example until a game is chosen")
				example := preview(name, GameChoice{})
				Ω(example.Note).Should(ContainSubstring("This is an example"))
				Ω(example.Subject).Should(Equal(prefix + "Wednesday 9/27 at 11:00am"))
				Ω(example.StandardSubject).Should(Equal(prefix + "(the game’s day and time)"))
				Ω(readable(example)).Should(ContainSubstring("Onsi and Jane"))

				By("following the choice")
				chosen := preview(name, GameChoice{GameOnGameKey: "A", GameOnAdjustedTime: " 10:15am\n"})
				Ω(chosen.Note).Should(BeEmpty())
				Ω(chosen.Subject).Should(Equal(prefix + "Tuesday 9/26 at 10:15am"))
				Ω(chosen.StandardSubject).Should(Equal(chosen.Subject))
				Ω(readable(chosen)).Should(And(ContainSubstring(">10:15am<"), ContainSubstring("1 player"), Not(ContainSubstring("Jane"))))

				By("using the game that was called")
				web.callGame("F", "11:30am")
				called := preview(name, GameChoice{})
				Ω(called.Note).Should(BeEmpty())
				Ω(called.Subject).Should(Equal(prefix + "Wednesday 9/27 at 11:30am"))
				Ω(called.StandardSubject).Should(Equal(called.Subject))
			},
			Entry(nil, EmailGameOn, "GAME ON! "),
			Entry(nil, EmailReminder, "Reminder: GAME ON TODAY! "),
		)

		It("is never an example for the other emails", func() {
			for _, name := range []EmailName{EmailInvitation, EmailNoInvitation, EmailBadger, EmailNoGame} {
				Ω(preview(name, GameChoice{}).Note).Should(BeEmpty())
			}
		})

		It("refuses an unknown game", func() {
			_, err := web.disco.TemplateData().PreviewDraft(EmailGameOn, scoreboard.Draft{}, GameChoice{GameOnGameKey: "Z"})
			Ω(err).Should(MatchError(`unknown game: "Z"`))
		})
	})

	It("keeps the dates in the calendar right when the week crosses into winter time", func() {
		web.disco.Stop()
		web.db.PutObject(KEY, []byte(`{}`))
		web.clock.SetTime(time.Date(2023, time.November, 5, 0, 0, 0, 0, clockpkg.Timezone))
		web.boot()
		Ω(send(CommandAdminInvite)).Should(HaveText(And(ContainSubstring("Week of 11/6"), ContainSubstring("Tuesday 11/7\n10AM:"), ContainSubstring("Friday 11/10\n10AM:"))))
	})
})
