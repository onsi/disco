package saturdaydisco_test

import (
	"fmt"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/onsi/biloba"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/onsi/disco/mail"
	. "github.com/onsi/disco/saturdaydisco"
)

var _ = Describe("The Saturday sign-up page", func() {
	var web *saturdayWeb
	var playerURL string
	var down *atomic.Bool

	const jane = mail.EmailAddress("jane@example.com")

	ready := func(view string) string {
		return fmt.Sprintf(`#card[data-view="%s"][data-busy="false"]`, view)
	}
	open := func(query string, view string) {
		GinkgoHelper()
		b.Navigate(playerURL + query)
		Eventually(ready(view)).Should(b.Exist())
	}
	fillIn := func(name string, email string) {
		GinkgoHelper()
		b.SetValue("#name", name)
		b.SetValue("#email", email)
	}
	signUpAsJane := func() {
		GinkgoHelper()
		open("", "form")
		fillIn("Jane Player", "jane@example.com")
		b.Click("#count-in")
		Eventually(ready("signedIn")).Should(b.Exist())
		Eventually(web.outbox.Emails).Should(HaveLen(1))
		web.outbox.Clear()
	}
	startNewPoll := func() {
		GinkgoHelper()
		web.dash(DashboardCommand{CommandType: DashboardReset})
		web.startPoll()
		web.outbox.Clear()
	}
	janeHas := func(count int) OmegaMatcher {
		return HaveParticipantWithCount(jane, count)
	}
	posts := func() biloba.Requests {
		return b.AllRequests().Filter(b.RequestMatching(ContainSubstring("/saturday/")).WithMethod("POST"))
	}

	BeforeEach(func() {
		web = serveSaturdayDisco()
		down = &atomic.Bool{}
		web.echo.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				if down.Load() && c.Request().Method == http.MethodPost {
					return c.String(http.StatusBadGateway, "Disco is napping")
				}
				return next(c)
			}
		})
		playerURL = appURL + "/saturday/" + web.disco.GetSnapshot().PlayerGUID
	})

	Describe("in a poll week", func() {
		BeforeEach(func() {
			web.startPoll()
			web.setCount("Onsi Fakhouri <onsijoe@gmail.com>", 1)
			web.setCount("Team Player <team@example.com>", 3)
			web.setCount("sally@example.com", 1)
			web.outbox.Clear()
			playerURL = appURL + "/saturday/" + web.disco.GetSnapshot().PlayerGUID
		})

		Describe("a first visit", func() {
			It("asks who's in, and shows who is so far", func() {
				open("", "form")
				Eventually("#card h1").Should(b.HaveInnerText("🥏 Who's in?"))
				Eventually("#card .when").Should(b.HaveInnerText("Saturday 9/30 · 10:00am"))
				Eventually("#card .game-on").ShouldNot(b.Exist())
				Eventually(b.ByRole("textbox").WithName("Your name")).Should(b.HaveValue(""))
				Eventually(b.ByRole("textbox").WithName("Your email")).Should(b.HaveValue(""))
				Eventually("#count").Should(b.HaveInnerText("1"))
				Eventually(b.ByRole("button").WithName("Count me in")).Should(b.Exist())
				Eventually(b.ByRole("button").WithName("One fewer")).Should(b.HaveProperty("disabled", true))
				Eventually("#total").Should(b.HaveInnerText("5 in so far"))
				Eventually("#players").Should(b.HaveInnerText("Onsi, Team (3) and sally"))
			})

			It("signs the player up with the number they pick, and remembers them", func() {
				open("", "form")
				fillIn("Jane Player", "jane@example.com")
				b.Click(b.ByRole("button").WithName("One more"))
				Eventually("#count").Should(b.HaveInnerText("2"))
				b.Click(b.ByRole("button").WithName("Count us in"))

				Eventually("#card h1").Should(b.HaveInnerText("🎉 You're in, Jane!"))
				Eventually("#count").Should(b.HaveInnerText("2"))
				Eventually("#total").Should(b.HaveInnerText("7 in so far"))
				Eventually("#players").Should(b.HaveInnerText("Onsi, Team (3), sally and Jane (2)"))
				Eventually("#update").ShouldNot(b.Exist())
				Ω(web.disco.GetSnapshot()).Should(janeHas(2))
				Eventually(web.outbox.Emails).Should(HaveLen(1))
				Ω(web.outbox.LastEmail()).Should(HaveSubject("Jane Player: 2 for Saturday 9/30"))

				cookies := b.GetCookies()
				Ω(cookies).Should(HaveLen(1))
				Ω(cookies[0].Name).Should(Equal("saturday_player"))
				Ω(cookies[0].HTTPOnly).Should(BeTrue())
				Ω(cookies[0].SameSite).Should(Equal("Lax"))
				Ω(cookies[0].Path).Should(Equal("/saturday"))
				Ω(cookies[0].Expires).Should(BeTemporally("~", time.Now().Add(400*24*time.Hour), time.Hour))
			})

			DescribeTable("starting the stepper at the link's count, without signing anyone up",
				func(query string, expected string) {
					open(query, "form")
					Eventually("#count").Should(b.HaveInnerText(expected))
					Eventually(b.GetLocation).Should(Equal(playerURL))
					Ω(posts()).Should(BeEmpty())
					Ω(web.disco.GetSnapshot()).Should(HaveCount(5))
				},
				Entry(nil, "?in=1", "1"),
				Entry(nil, "?in=3", "3"),
				Entry(nil, "?in=20", "20"),
				Entry(nil, "?in=0", "1"),
				Entry(nil, "?in=21", "1"),
				Entry(nil, "?in=-2", "1"),
				Entry(nil, "?in=2.5", "1"),
				Entry(nil, "?in=lots", "1"),
			)

			It("stops the stepper at 20", func() {
				open("?in=19", "form")
				Eventually("#more").Should(b.HaveProperty("disabled", false))
				b.Click("#more")
				Eventually("#count").Should(b.HaveInnerText("20"))
				Eventually("#more").Should(b.HaveProperty("disabled", true))
			})
		})

		Describe("a remembered player", func() {
			BeforeEach(func() {
				signUpAsJane()
			})

			It("sees that they're in, and nothing is sent", func() {
				open("", "signedIn")
				Eventually("#card h1").Should(b.HaveInnerText("🎉 You're in, Jane!"))
				Eventually("#count").Should(b.HaveInnerText("1"))
				Eventually("#name").ShouldNot(b.Exist())
				Ω(posts()).Should(HaveLen(1))
			})

			It("is signed up by the link as the page loads", func() {
				open("?in=3", "signedIn")
				Eventually("#card h1").Should(b.HaveInnerText("🎉 You're in, Jane!"))
				Eventually("#count").Should(b.HaveInnerText("3"))
				Eventually("#total").Should(b.HaveInnerText("8 in so far"))
				Eventually(b.GetLocation).Should(Equal(playerURL))
				Ω(web.disco.GetSnapshot()).Should(janeHas(3))
				Ω(posts()).Should(HaveLen(2))
				Eventually(web.outbox.Emails).Should(HaveLen(1))
			})

			It("doesn't apply the link's count again on a reload", func() {
				open("?in=3", "signedIn")
				b.Click("#fewer")
				b.Click("#update")
				Eventually("#update").ShouldNot(b.Exist())
				Eventually(web.disco.GetSnapshot).Should(janeHas(2))

				b.Navigate(b.GetLocation())
				Eventually(ready("signedIn")).Should(b.Exist())
				Eventually("#count").Should(b.HaveInnerText("2"))
				Consistently(web.disco.GetSnapshot).Should(janeHas(2))
				Ω(posts()).Should(HaveLen(3))
			})

			It("offers Update only when the number differs from the saved one, and sends nothing until it's pressed", func() {
				open("", "signedIn")
				Eventually("#update").ShouldNot(b.Exist())
				b.Click("#more")
				b.Click("#more")
				Eventually("#count").Should(b.HaveInnerText("3"))
				Eventually("#update").Should(b.Exist())
				b.Click("#fewer")
				b.Click("#fewer")
				Eventually("#count").Should(b.HaveInnerText("1"))
				Eventually("#update").ShouldNot(b.Exist())

				b.Click("#more")
				Eventually("#update").Should(b.Exist())
				Ω(posts()).Should(HaveLen(1))
				Ω(web.disco.GetSnapshot()).Should(janeHas(1))

				b.Click(b.ByRole("button").WithName("Update"))
				Eventually("#update").ShouldNot(b.Exist())
				Eventually("#count").Should(b.HaveInnerText("2"))
				Ω(web.disco.GetSnapshot()).Should(janeHas(2))
				Ω(posts()).Should(HaveLen(2))
			})

			It("can bow out, and come back", func() {
				open("", "signedIn")
				b.Click(b.ByRole("button").WithName("I can't make it"))

				Eventually(ready("out")).Should(b.Exist())
				Eventually("#card h1").Should(b.HaveInnerText("👋 Maybe next time"))
				Eventually("#total").Should(b.HaveInnerText("5 in so far"))
				Ω(web.disco.GetSnapshot()).Should(janeHas(0))
				Eventually(web.outbox.Emails).Should(HaveLen(1))
				Ω(web.outbox.LastEmail()).Should(HaveSubject("Jane Player can't make it Saturday 9/30"))

				b.Click("#back-in")
				Eventually(ready("form")).Should(b.Exist())
				Eventually("#name").Should(b.HaveValue("Jane Player"))
				Eventually("#email").Should(b.HaveValue("jane@example.com"))
				b.Click("#count-in")
				Eventually(ready("signedIn")).Should(b.Exist())
				Ω(web.disco.GetSnapshot()).Should(janeHas(1))
			})

			It("gets the form, filled in, after bowing out and reloading", func() {
				open("", "signedIn")
				b.Click("#cant-make-it")
				Eventually(ready("out")).Should(b.Exist())

				open("", "form")
				Eventually("#name").Should(b.HaveValue("Jane Player"))
				Eventually("#email").Should(b.HaveValue("jane@example.com"))
			})

			It("gets the form, filled in, in a week they haven't signed up for, and one tap still works", func() {
				startNewPoll()

				open("", "form")
				Eventually("#name").Should(b.HaveValue("Jane Player"))
				Eventually("#email").Should(b.HaveValue("jane@example.com"))
				Ω(posts()).Should(HaveLen(1))

				open("?in=2", "signedIn")
				Eventually("#count").Should(b.HaveInnerText("2"))
				Ω(web.disco.GetSnapshot()).Should(janeHas(2))
			})

			Describe("Not Jane?", func() {
				It("empties the form and leaves Jane alone, for someone else to sign up", func() {
					open("", "signedIn")
					b.Click(b.ByRole("button").WithName("Not Jane?"))

					Eventually(ready("form")).Should(b.Exist())
					Eventually("#name").Should(b.HaveValue(""))
					Eventually("#email").Should(b.HaveValue(""))
					Eventually("#count").Should(b.HaveInnerText("1"))
					Ω(posts()).Should(HaveLen(1))

					fillIn("Bob Player", "bob@example.com")
					b.Click("#count-in")
					Eventually("#card h1").Should(b.HaveInnerText("🎉 You're in, Bob!"))
					Ω(web.disco.GetSnapshot()).Should(And(janeHas(1), HaveParticipantWithCount("bob@example.com", 1)))

					open("", "signedIn")
					Eventually("#card h1").Should(b.HaveInnerText("🎉 You're in, Bob!"))
				})

				It("first puts back the count Jane had, when opening the link had changed it", func() {
					open("?in=4", "signedIn")
					Eventually("#count").Should(b.HaveInnerText("4"))
					Ω(web.disco.GetSnapshot()).Should(janeHas(4))

					b.Click("#not-me")
					Eventually(ready("form")).Should(b.Exist())
					Eventually("#name").Should(b.HaveValue(""))
					Eventually("#count").Should(b.HaveInnerText("4"))
					Ω(web.disco.GetSnapshot()).Should(janeHas(1))
					Ω(posts()).Should(HaveLen(3))
				})

				It("takes Jane back out when she wasn't in before the link", func() {
					startNewPoll()
					open("?in=3", "signedIn")
					Ω(web.disco.GetSnapshot()).Should(janeHas(3))

					b.Click("#not-me")
					Eventually(ready("form")).Should(b.Exist())
					Eventually("#email").Should(b.HaveValue(""))
					Ω(web.disco.GetSnapshot()).Should(And(janeHas(0), HaveCount(0)))
				})

				It("leaves Jane alone once someone else has signed up on the page", func() {
					open("?in=4", "signedIn")
					b.Click("#cant-make-it")
					Eventually(ready("out")).Should(b.Exist())
					b.Click("#back-in")
					Eventually(ready("form")).Should(b.Exist())
					fillIn("Bob Player", "bob@example.com")
					b.Click("#count-in")
					Eventually("#card h1").Should(b.HaveInnerText("🎉 You're in, Bob!"))

					b.Click("#not-me")
					Eventually(ready("form")).Should(b.Exist())
					Ω(web.disco.GetSnapshot()).Should(And(janeHas(0), HaveParticipantWithCount("bob@example.com", 1)))
					Ω(posts()).Should(HaveLen(4))
				})

				It("stays on Jane, with a retry, when her count can't be put back", func() {
					open("?in=4", "signedIn")
					down.Store(true)
					b.Click("#not-me")
					Eventually("#error-text").Should(b.HaveInnerText("Disco is napping"))
					Eventually(ready("signedIn")).Should(b.Exist())
					Ω(web.disco.GetSnapshot()).Should(janeHas(4))

					down.Store(false)
					b.Click("#retry")
					Eventually(ready("form")).Should(b.Exist())
					Eventually("#name").Should(b.HaveValue(""))
					Ω(web.disco.GetSnapshot()).Should(janeHas(1))
				})
			})

			It("is told when the one tap fails, without being told they're in", func() {
				startNewPoll()
				down.Store(true)
				open("?in=3", "form")

				Eventually("#error-text").Should(b.HaveInnerText("Disco is napping"))
				Eventually("#card h1").Should(b.HaveInnerText("🥏 Who's in?"))
				Ω(web.disco.GetSnapshot()).Should(janeHas(0))

				down.Store(false)
				b.Click(b.ByRole("button").WithName("Try again"))
				Eventually(ready("signedIn")).Should(b.Exist())
				Eventually("#count").Should(b.HaveInnerText("3"))
				Eventually("#error-banner").ShouldNot(b.Exist())
				Ω(web.disco.GetSnapshot()).Should(janeHas(3))
			})

			It("never puts another player's address, or the boss' link, in the page", func() {
				open("", "signedIn")
				Eventually("#players").Should(b.HaveInnerText("Onsi, Team (3), sally and Jane"))
				source := b.Run("document.documentElement.outerHTML").(string)
				Ω(source).Should(ContainSubstring("jane@example.com"))
				Ω(source).ShouldNot(ContainSubstring("onsijoe"))
				Ω(source).ShouldNot(ContainSubstring("team@example.com"))
				Ω(source).ShouldNot(ContainSubstring("sally@example.com"))
				Ω(source).ShouldNot(ContainSubstring(web.disco.GetSnapshot().BossGUID))
			})
		})

		Describe("saving", func() {
			BeforeEach(func() {
				open("", "form")
				fillIn("Jane Player", "jane@example.com")
			})

			It("disables the buttons while the request is in flight", func() {
				hold := b.HoldResponse(ContainSubstring("/saturday/"))
				b.Click("#count-in")
				hold.Await()

				Eventually("#count-in").Should(b.HaveProperty("disabled", true))
				Eventually("#more").Should(b.HaveProperty("disabled", true))
				Eventually("#card h1").Should(b.HaveInnerText("🥏 Who's in?"))

				hold.Release()
				Eventually(ready("signedIn")).Should(b.Exist())
				Eventually("#more").Should(b.HaveProperty("disabled", false))
				Ω(hold.Count()).Should(Equal(1))
			})

			It("shows why it was refused, and keeps what was typed", func() {
				b.SetValue("#email", "jane@localhost")
				b.Click("#count-in")

				Eventually("#error-text").Should(b.HaveInnerText("That doesn't look like an e-mail address"))
				Eventually(ready("form")).Should(b.Exist())
				Eventually("#name").Should(b.HaveValue("Jane Player"))
				Eventually("#email").Should(b.HaveValue("jane@localhost"))
				Ω(web.disco.GetSnapshot()).Should(HaveCount(5))

				b.SetValue("#email", "jane@example.com")
				b.Click("#count-in")
				Eventually(ready("signedIn")).Should(b.Exist())
				Eventually("#error-banner").ShouldNot(b.Exist())
			})

			It("offers a retry when the server fails", func() {
				down.Store(true)
				b.Click("#count-in")

				Eventually("#error-text").Should(b.HaveInnerText("Disco is napping"))
				Eventually(ready("form")).Should(b.Exist())
				Eventually("#count-in").Should(b.HaveProperty("disabled", false))

				down.Store(false)
				b.Click("#retry")
				Eventually(ready("signedIn")).Should(b.Exist())
				Ω(web.disco.GetSnapshot()).Should(janeHas(1))
			})

			It("says so when Disco can't be reached", func() {
				abort := b.AbortRequest(ContainSubstring("/saturday/"))
				b.Click("#count-in")

				Eventually("#error-text").Should(b.HaveInnerText("Couldn't reach Disco. Check your connection."))
				Eventually(ready("form")).Should(b.Exist())
				Eventually("#retry").Should(b.HaveProperty("disabled", false))
				Ω(abort.Count()).Should(Equal(1))
			})
		})

		It("says game on once it's called, and still takes sign-ups", func() {
			web.dash(DashboardCommand{CommandType: DashboardGameOn})
			web.outbox.Clear()

			open("", "form")
			Eventually("#card .game-on").Should(b.HaveInnerText("Game on!"))
			fillIn("Jane Player", "jane@example.com")
			b.Click("#count-in")
			Eventually(ready("signedIn")).Should(b.Exist())
			Eventually("#card .game-on").Should(b.HaveInnerText("Game on!"))
			Ω(web.disco.GetSnapshot()).Should(janeHas(1))
		})

		It("says there's no game once it's called off, and doesn't apply a link's count", func() {
			signUpAsJane()
			web.dash(DashboardCommand{CommandType: DashboardNoGame})

			open("?in=3", "closed")
			Eventually("#card h1").Should(b.HaveInnerText("No game this week"))
			Eventually("#closed-message").Should(b.HaveInnerText("There's no game this week. See you next time!"))
			Eventually("#count-in").ShouldNot(b.Exist())
			Eventually("#update").ShouldNot(b.Exist())
			Eventually(b.GetLocation).Should(Equal(playerURL))
			Ω(posts()).Should(HaveLen(1))
			Ω(web.disco.GetSnapshot()).Should(janeHas(1))
		})
	})

	It("says no sign-up is needed in a week with no poll", func() {
		open("?in=2", "closed")
		Eventually("#card h1").Should(b.HaveInnerText("No sign-up needed"))
		Eventually("#closed-message").Should(b.HaveInnerText("No sign-up needed this week. Just show up if game on goes out."))
		Eventually("#name").ShouldNot(b.Exist())
		Eventually("#count-in").ShouldNot(b.Exist())
		Ω(posts()).Should(BeEmpty())
	})
})
