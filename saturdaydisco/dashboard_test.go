package saturdaydisco_test

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	clockpkg "github.com/onsi/disco/clock"
	. "github.com/onsi/disco/saturdaydisco"
	"github.com/onsi/disco/weather"
)

var _ = Describe("TemplateData for the boss", func() {
	gameTime := time.Date(2026, time.December, 19, 10, 0, 0, 0, clockpkg.Timezone) // a Saturday

	data := func(state SaturdayDiscoState, poll bool) TemplateData {
		return TemplateData{
			NextEvent: "Thursday 12/17 6:00pm",
			SaturdayDiscoSnapshot: SaturdayDiscoSnapshot{
				State:    state,
				Poll:     poll,
				T:        gameTime,
				BossGUID: "the-guid",
			},
		}
	}

	It("links to the dashboard", func() {
		Ω(data(StatePending, false).BossURL()).Should(Equal("https://www.sedenverultimate.net/saturday/the-guid"))
	})

	It("recommends from its forecast", func() {
		d := data(StatePending, false)
		Ω(d.Recommendation().Text).Should(Equal("No forecast yet"))
		d.Forecast = weather.Forecast{StartTime: gameTime, EndTime: gameTime.Add(time.Hour), Temperature: 20, TemperatureUnit: "F"}
		Ω(d.Recommendation().Text).Should(Equal("Consider a poll: 20°F"))
	})

	DescribeTable("what's next",
		func(state SaturdayDiscoState, poll bool, expected string) {
			Ω(data(state, poll).WhatsNext()).Should(Equal(expected))
		},
		Entry("pending", StatePending, false,
			"The plan comes to you Thursday 12/17 6:00pm.  With no poll, game on goes to the list Friday 12/18 6:00am"),
		Entry("plan sent", StatePlanSent, false, "Game on goes to the list Thursday 12/17 6:00pm"),
		Entry("invite sent", StateInviteSent, true,
			"The poll is running.  I'll check for quorum Thursday 12/17 6:00pm, and only nudge you about a badger if we're short"),
		Entry("game on ask", StateRequestedGameOnApproval, true,
			"Waiting on you: call game on?  It sends on its own Thursday 12/17 6:00pm"),
		Entry("no game ask", StateRequestedNoGameApproval, true,
			"Waiting on you: call no game?  It sends on its own Thursday 12/17 6:00pm"),
		Entry("awaiting call", StateAwaitingCall, true,
			"I'll check for quorum Thursday 12/17 6:00pm, then ask you to call game on or no game"),
		Entry("game on sent in a week with no poll", StateGameOnSent, false,
			"Game on is out.  The reminder goes to the list Thursday 12/17 6:00pm"),
		Entry("game on sent in a poll week", StateGameOnSent, true,
			"Game on is out.  The reminder goes to the list Thursday 12/17 6:00pm"),
		Entry("reminder sent", StateReminderSent, false, "The reminder is out.  Disco resets Thursday 12/17 6:00pm"),
		Entry("no game sent", StateNoGameSent, true, "No game is out.  Disco resets Thursday 12/17 6:00pm"),
		Entry("paused", StateAbort, true, "Paused.  Nothing more goes out automatically this week"),
		Entry("paused with no poll", StateAbort, false, "Paused.  Nothing more goes out automatically this week"),
		Entry("invalid", StateInvalid, false, "Starting up"),
	)

	It("says when the last badger went out, or nothing if none has", func() {
		d := data(StateAwaitingCall, true)
		Ω(d.LastBadger()).Should(BeEmpty())
		d.LastBadgerAt = time.Date(2026, time.December, 17, 15, 4, 0, 0, clockpkg.Timezone)
		Ω(d.LastBadger()).Should(Equal("Thursday 12/17 3:04pm"))
	})

	DescribeTable("allowed actions",
		func(state SaturdayDiscoState, poll bool, expected Allowed) {
			Ω(data(state, poll).Allowed()).Should(Equal(expected))
		},
		Entry("pending", StatePending, false, Allowed{RunPoll: true, GameOn: true, NoGame: true, Pause: true, Reset: true}),
		Entry("plan sent", StatePlanSent, false, Allowed{RunPoll: true, GameOn: true, NoGame: true, Pause: true, Reset: true}),
		Entry("invite sent", StateInviteSent, true, Allowed{GameOn: true, NoGame: true, Pause: true, Reset: true, SetCount: true, Badger: true}),
		Entry("game on ask", StateRequestedGameOnApproval, true,
			Allowed{Approve: true, Deny: true, Delay: true, GameOn: true, NoGame: true, Pause: true, Reset: true, SetCount: true, Badger: true}),
		Entry("no game ask", StateRequestedNoGameApproval, true,
			Allowed{Approve: true, Deny: true, Delay: true, GameOn: true, NoGame: true, Pause: true, Reset: true, SetCount: true, Badger: true}),
		Entry("awaiting call", StateAwaitingCall, true, Allowed{GameOn: true, NoGame: true, Pause: true, Reset: true, SetCount: true, Badger: true}),
		Entry("game on sent with no poll", StateGameOnSent, false, Allowed{GameOn: true, NoGame: true, Pause: true, Reset: true}),
		Entry("game on sent in a poll week", StateGameOnSent, true, Allowed{GameOn: true, NoGame: true, Pause: true, Reset: true, SetCount: true}),
		Entry("reminder sent in a poll week", StateReminderSent, true, Allowed{GameOn: true, NoGame: true, Pause: true, Reset: true, SetCount: true}),
		Entry("no game sent in a poll week", StateNoGameSent, true, Allowed{GameOn: true, NoGame: true, Pause: true, Reset: true, SetCount: true}),
		Entry("paused in a poll week", StateAbort, true, Allowed{GameOn: true, NoGame: true, Reset: true, SetCount: true, Badger: true}),
		Entry("paused with no poll", StateAbort, false, Allowed{GameOn: true, NoGame: true, Reset: true}),
	)
})
