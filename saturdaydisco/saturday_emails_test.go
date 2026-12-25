package saturdaydisco_test

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/onsi/biloba"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/onsi/disco/giphy"
	. "github.com/onsi/disco/saturdaydisco"
	"github.com/onsi/disco/scoreboard"
)

var _ = Describe("Editing the week's emails on the Saturday dashboard", func() {
	var web *saturdayWeb
	var dashboardURL string

	const previewFrame = "#editor-preview iframe"
	const previewSubject = "#editor-preview .preview-subject"
	const subjectHint = `[data-test="subject-hint"]`

	haveHTML := func(matcher OmegaMatcher) OmegaMatcher {
		return b.HaveAttribute("srcdoc", matcher)
	}
	tab := func(email EmailName) string {
		return `.editor-tab[data-email="` + string(email) + `"]`
	}
	selectTab := func(email EmailName) {
		GinkgoHelper()
		b.Click(tab(email))
		Eventually(tab(email)).Should(b.HaveAttribute("aria-pressed", "true"))
	}
	openEditor := func() {
		GinkgoHelper()
		b.Navigate(dashboardURL)
		Eventually(previewFrame).Should(haveHTML(ContainSubstring("Who’s in?")))
	}
	saved := func() Drafts {
		return web.disco.GetSnapshot().Drafts
	}
	previewRequests := func() biloba.Requests {
		return b.AllRequests().Filter(b.RequestMatching(HaveSuffix("/preview")))
	}
	turkey := func(n int) giphy.GIF {
		return giphy.GIF{
			Alt:       fmt.Sprintf("turkey %d", n),
			Thumbnail: giphy.Image{URL: fmt.Sprintf("https://media.example.com/small-%d.gif", n), Width: 100, Height: 56},
			Image:     giphy.Image{URL: fmt.Sprintf("https://media.example.com/turkey-%d.gif", n), Width: 480, Height: 270},
		}
	}

	stubMemegen := func() {
		b.StubRequest(HaveSuffix("api.memegen.link/templates/"), biloba.StubResponse{
			Body: `[
				{"id": "db", "name": "Distracted Boyfriend", "lines": 3, "keywords": [], "example": {"text": ["shiny new", "me", "old"]}},
				{"id": "fry", "name": "Futurama Fry", "lines": 2, "keywords": ["Not Sure If"], "example": {"text": ["not sure if trolling", "or just stupid"]}},
				{"id": "wallet", "name": "Patrick Star's Wallet", "lines": 8, "keywords": ["SpongeBob"], "example": {"text": []}}
			]`,
			Headers: map[string]string{"Content-Type": "application/json", "Access-Control-Allow-Origin": "*"},
		})
		b.StubRequest(HavePrefix("https://api.memegen.link/images/"), biloba.StubResponse{
			Body:    `<svg xmlns="http://www.w3.org/2000/svg" width="600" height="449"><rect width="600" height="449" fill="teal"/></svg>`,
			Headers: map[string]string{"Content-Type": "image/svg+xml"},
		})
	}
	memeTemplate := func(name string) string {
		return `.meme-template[aria-label="` + name + `"]`
	}

	BeforeEach(func() {
		web = serveSaturdayDisco()
		dashboardURL = appURL + "/saturday/" + web.disco.GetSnapshot().BossGUID
		b.StubRequest(ContainSubstring("media.example.com"), biloba.StubResponse{
			Body:    `<svg xmlns="http://www.w3.org/2000/svg" width="480" height="270"><rect width="480" height="270" fill="orange"/></svg>`,
			Headers: map[string]string{"Content-Type": "image/svg+xml"},
		})
	})

	It("starts from the standard emails, with nothing to save", func() {
		openEditor()
		Eventually(".editor-tab").Should(b.EachHaveInnerText(Equal([]string{"Invitation", "Badger", "Game on", "No game", "Reminder"})))
		Eventually(tab(EmailInvitation)).Should(b.HaveAttribute("aria-pressed", "true"))
		Eventually("#editor-subject").Should(And(b.HaveValue(""), b.HaveAttribute("placeholder", "Saturday Bible Park Frisbee 9/30")))
		Eventually("#editor-subject").Should(b.BeAbove("#editor-headline"))
		Eventually(subjectHint).ShouldNot(b.Exist())
		Eventually("#editor-emoji").Should(And(b.HaveValue(""), b.HaveAttribute("placeholder", "🥏")))
		Eventually("#editor-headline").Should(And(b.HaveValue(""), b.HaveAttribute("placeholder", "Who’s in?")))
		Eventually("#editor-status").Should(b.HaveInnerText("This is the standard email"))
		Eventually("#editor-save").Should(b.HaveProperty("disabled", true))
		Eventually("#editor-standard").Should(b.HaveProperty("disabled", true))
		Eventually("#sends-poll").Should(b.HaveInnerText(ContainSubstring("Sends the Invitation email: standard")))

		selectTab(EmailReminder)
		Eventually("#editor-headline").Should(b.HaveAttribute("placeholder", "Game on TODAY!"))
		Eventually(previewSubject).Should(b.HaveInnerText("Subject: Reminder: GAME ON TODAY! 9/30"))
		Eventually("#editor-subject").Should(b.HaveAttribute("placeholder", "Reminder: GAME ON TODAY! 9/30"))
	})

	It("previews the real email as the boss types, in a sandbox, without saving", func() {
		openEditor()
		Eventually(previewFrame).Should(b.HaveAttribute("sandbox", ""))
		b.SetValue("#editor-headline", "Burn off the turkey")
		b.Click(`#editor-quick-emoji [data-emoji="🦃"]`)
		b.SetValue("#editor-message", "Bring the **cousins**")

		Eventually("#editor-emoji").Should(b.HaveValue("🦃"))
		Eventually(previewFrame).Should(haveHTML(And(
			ContainSubstring("🦃"), ContainSubstring("Burn off the turkey"), ContainSubstring("Bring the <strong>cousins</strong>"), ContainSubstring("I’m in!"),
		)))
		email := b.Frame(b.FrameMatching().WithTitle("Preview of the Invitation email").WithDOMElement(b.ByText("Burn off the turkey")))
		Eventually(b.ByText("Burn off the turkey")).Should(email.HaveComputedStyle("font-size", "40px"))

		Eventually("#editor-status").Should(b.HaveInnerText("Unsaved changes"))
		Eventually(tab(EmailInvitation) + " .unsaved-mark").Should(b.Exist())
		Eventually("#sends-poll").Should(b.HaveInnerText(ContainSubstring("unsaved changes")))
		Ω(saved()).Should(BeEmpty())
		Ω(web.outbox.Emails()).Should(BeEmpty())
	})

	It("waits for a pause in the typing before it asks for a preview", func() {
		start := time.Date(2023, time.September, 24, 12, 0, 0, 0, time.UTC)
		clock := b.InstallClock(start)
		clock.PauseAt(start)
		b.Navigate(dashboardURL)
		Eventually("#editor-headline").Should(b.Exist())
		clock.RunFor(50 * time.Millisecond)
		Eventually(previewRequests).Should(HaveLen(1))

		for _, headline := range []string{"B", "Bu", "Burn"} {
			b.SetValue("#editor-headline", headline)
			clock.RunFor(200 * time.Millisecond)
		}
		Consistently(previewRequests).Should(HaveLen(1))

		clock.RunFor(200 * time.Millisecond)
		Eventually(previewRequests).Should(HaveLen(2))
		Eventually(func(g Gomega) {
			clock.RunFor(50 * time.Millisecond)
			g.Expect(previewFrame).To(b.HaveAttribute("srcdoc", ContainSubstring(">Burn<")))
		}).Should(Succeed())
	})

	It("ignores a preview that arrives after a newer one", func() {
		openEditor()
		hold := b.HoldResponse(HaveSuffix("/preview")).Limit(1)
		b.SetValue("#editor-headline", "Older")
		hold.Await()
		b.SetValue("#editor-headline", "Newer")
		Eventually(hold.PassedThrough).Should(Equal(1))
		Eventually(previewFrame).Should(haveHTML(ContainSubstring("Newer")))

		hold.Release()
		Consistently(previewFrame, "300ms").Should(haveHTML(ContainSubstring("Newer")))
	})

	It("says why a draft can't be previewed or saved, and keeps what the boss typed", func() {
		openEditor()
		b.SetValue("#gif-address", "http://example.com/x.gif")
		Eventually("#editor-preview-error").Should(b.HaveInnerText(ContainSubstring("starts with https://")))
		b.Click("#editor-save")
		Eventually("#error-text").Should(b.HaveInnerText(ContainSubstring("starts with https://")))
		Eventually("#gif-address").Should(b.HaveValue("http://example.com/x.gif"))
		Eventually("#editor-status").Should(b.HaveInnerText("Unsaved changes"))
		Ω(saved()).Should(BeEmpty())

		b.SetValue("#gif-address", "")
		Eventually("#editor-preview-error").ShouldNot(b.Exist())
		Eventually("#editor-status").Should(b.HaveInnerText("This is the standard email"))
	})

	Describe("saving", func() {
		It("saves the selected email, marks it, and shows it again after a reload", func() {
			openEditor()
			b.SetValue("#editor-headline", " Burn off the turkey ")
			b.Click("#editor-save")

			Eventually("#editor-status").Should(b.HaveInnerText("Customized and saved"))
			Ω(saved()).Should(Equal(Drafts{EmailInvitation: {Headline: "Burn off the turkey"}}))
			Eventually("#editor-headline").Should(b.HaveValue("Burn off the turkey"))
			Eventually(tab(EmailInvitation) + " .customized-mark").Should(b.Exist())
			Eventually(tab(EmailBadger) + " .customized-mark").ShouldNot(b.Exist())
			Eventually("#sends-poll").Should(b.HaveInnerText(ContainSubstring("✏️ customized")))
			Eventually("#editor-save").Should(b.HaveProperty("disabled", true))

			b.Navigate(dashboardURL)
			Eventually("#editor-headline").Should(b.HaveValue("Burn off the turkey"))
			Eventually(previewFrame).Should(haveHTML(ContainSubstring("Burn off the turkey")))
		})

		It("previews, saves and shows again a subject of the boss's own, and goes back to the standard one", func() {
			openEditor()
			b.SetValue("#editor-subject", "Turkey bowl")
			Eventually(previewSubject).Should(b.HaveInnerText("Subject: Turkey bowl"))
			Eventually("#editor-status").Should(b.HaveInnerText("Unsaved changes"))
			Ω(saved()).Should(BeEmpty())

			b.Click("#editor-save")
			Eventually("#editor-status").Should(b.HaveInnerText("Customized and saved"))
			Ω(saved()).Should(Equal(Drafts{EmailInvitation: {Subject: "Turkey bowl"}}))
			Eventually(tab(EmailInvitation) + " .customized-mark").Should(b.Exist())
			Eventually("#sends-poll").Should(b.HaveInnerText(ContainSubstring("✏️ customized")))

			b.Navigate(dashboardURL)
			Eventually("#editor-subject").Should(And(b.HaveValue("Turkey bowl"), b.HaveAttribute("placeholder", "Saturday Bible Park Frisbee 9/30")))
			Eventually(previewSubject).Should(b.HaveInnerText("Subject: Turkey bowl"))
			b.Click("#toggle-preview-poll")
			Eventually("#preview-poll .preview-subject").Should(b.HaveInnerText("Subject: Turkey bowl"))

			b.Click("#editor-standard")
			Eventually("#editor-status").Should(b.HaveInnerText("This is the standard email"))
			Eventually("#editor-subject").Should(b.HaveValue(""))
			Eventually(previewSubject).Should(b.HaveInnerText("Subject: Saturday Bible Park Frisbee 9/30"))
			Eventually("#preview-poll .preview-subject").Should(b.HaveInnerText("Subject: Saturday Bible Park Frisbee 9/30"))
			Ω(saved()).Should(BeEmpty())
		})

		It("keeps what the boss types while the save is in flight", func() {
			openEditor()
			b.SetValue("#editor-headline", "First")
			hold := b.HoldResponse(Equal(dashboardURL))
			b.Click("#editor-save")
			hold.Await()
			b.SetValue("#editor-headline", "Second")
			hold.Release()

			Eventually(tab(EmailInvitation) + " .customized-mark").Should(b.Exist())
			Eventually("#editor-headline").Should(b.HaveValue("Second"))
			Eventually("#editor-status").Should(b.HaveInnerText("Unsaved changes"))
			Ω(saved()).Should(HaveKeyWithValue(EmailInvitation, HaveField("Headline", "First")))
		})

		It("goes back to the standard email", func() {
			web.saveDraft(EmailInvitation, scoreboard.Draft{Headline: "Burn off the turkey", Message: "hi"})
			b.Navigate(dashboardURL)
			Eventually("#editor-headline").Should(b.HaveValue("Burn off the turkey"))
			b.SetValue("#editor-headline", "Something else")
			b.Click("#editor-standard")

			Eventually("#editor-status").Should(b.HaveInnerText("This is the standard email"))
			Eventually("#editor-headline").Should(b.HaveValue(""))
			Eventually("#editor-message").Should(b.HaveValue(""))
			Eventually(tab(EmailInvitation) + " .customized-mark").ShouldNot(b.Exist())
			Eventually(previewFrame).Should(haveHTML(ContainSubstring("Who’s in?")))
			Ω(saved()).Should(BeEmpty())
		})

		It("forgets saved drafts and unsaved changes when the boss resets the week", func() {
			web.saveDraft(EmailBadger, scoreboard.Draft{Headline: "Hurry"})
			openEditor()
			b.SetValue("#editor-headline", "Never saved")
			Eventually("#editor-status").Should(b.HaveInnerText("Unsaved changes"))
			b.Click("#reset")
			b.Click("#reset-confirm-yes")
			Eventually("#editor-headline").Should(b.HaveValue(""))
			Eventually(tab(EmailBadger) + " .customized-mark").ShouldNot(b.Exist())
			Eventually("#editor-status").Should(b.HaveInnerText("This is the standard email"))
		})
	})

	It("keeps each email's unsaved changes when switching tabs, and warns before leaving the page", func() {
		leaving := `window.dispatchEvent(new Event("beforeunload", {cancelable: true}))`
		openEditor()
		Eventually(leaving).Should(b.EvaluateTo(BeTrue()))

		b.SetValue("#editor-message", "For the invitation")
		selectTab(EmailGameOn)
		Eventually("#editor-message").Should(b.HaveValue(""))
		b.SetValue("#editor-message", "For game on")
		selectTab(EmailInvitation)
		Eventually("#editor-message").Should(b.HaveValue("For the invitation"))
		Eventually(previewFrame).Should(haveHTML(ContainSubstring("For the invitation")))
		selectTab(EmailGameOn)
		Eventually("#editor-message").Should(b.HaveValue("For game on"))
		Eventually(leaving).Should(b.EvaluateTo(BeFalse()))

		b.Click("#editor-save")
		Eventually("#editor-status").Should(b.HaveInnerText("Customized and saved"))
		Ω(saved()).Should(Equal(Drafts{EmailGameOn: {Message: "For game on"}}))
		Eventually(leaving).Should(b.EvaluateTo(BeFalse()))
		selectTab(EmailInvitation)
		b.Click("#editor-save")
		Eventually(leaving).Should(b.EvaluateTo(BeTrue()))
	})

	DescribeTable("opening an email from the place that sends it",
		func(place string, email EmailName) {
			web.startPoll()
			openEditor()
			b.Click("#edit-" + place)
			Eventually(tab(email)).Should(b.HaveAttribute("aria-pressed", "true"))
			Eventually("#emails-section h2").Should(b.BeInViewport())
		},
		Entry("the badger", "badger", EmailBadger),
		Entry("game on now", "game-on", EmailGameOn),
		Entry("no game now", "no-game", EmailNoGame),
	)

	Describe("the message's toolbar", func() {
		area := `document.querySelector("#editor-message")`
		selected := area + `.value.slice(` + area + `.selectionStart, ` + area + `.selectionEnd)`

		DescribeTable("acts on the selection",
			func(tool string, text string, start int, end int, expected string, expectedSelection string) {
				openEditor()
				b.SetValue("#editor-message", text)
				b.Run(fmt.Sprintf(`%s.setSelectionRange(%d, %d)`, area, start, end))
				b.Click(`[data-tool="` + tool + `"]`)
				Eventually("#editor-message").Should(b.HaveValue(expected))
				Eventually(selected).Should(b.EvaluateTo(expectedSelection))
				Eventually("#editor-message").Should(b.BeFocused())
				Eventually("#editor-status").Should(b.HaveInnerText("Unsaved changes"))
			},
			Entry("bold", "bold", "come play now", 5, 9, "come **play** now", "play"),
			Entry("bold, leaving the spaces outside", "bold", "come play now", 4, 10, "come **play** now", "play"),
			Entry("bold again takes it off", "bold", "come **play** now", 7, 11, "come play now", "play"),
			Entry("bold with nothing selected", "bold", "come ", 5, 5, "come **bold text**", "bold text"),
			Entry("italic", "italic", "come play now", 5, 9, "come _play_ now", "play"),
			Entry("italic inside bold", "italic", "come **play** now", 7, 11, "come **_play_** now", "play"),
			Entry("link", "link", "see the map", 8, 11, "see the [map](https://)", "https://"),
			Entry("link from an address", "link", "see https://x.com now", 4, 17, "see [link text](https://x.com) now", "link text"),
			Entry("link with nothing selected", "link", "", 0, 0, "[link text](https://)", "https://"),
			Entry("list, set apart from the text around it", "list", "bring\na disc\ncleats\nsee you", 8, 16, "bring\n\n- a disc\n- cleats\n\nsee you", "- a disc\n- cleats"),
			Entry("list again takes it off", "list", "- a disc\n- cleats", 0, 17, "a disc\ncleats", "a disc\ncleats"),
			Entry("list, on the line with the cursor", "list", "a disc", 3, 3, "- a disc", ""),
			Entry("list, one more line", "list", "- a disc\ncleats", 12, 12, "- a disc\n- cleats", ""),
			Entry("list, in an empty message", "list", "", 0, 0, "- ", ""),
		)

		It("puts an emoji in at the cursor", func() {
			openEditor()
			b.SetValue("#editor-message", "come play")
			b.Run(area + `.setSelectionRange(5, 9)`)
			b.Click(`[data-tool="emoji"]`)
			b.Click(`#message-emoji [data-emoji="🔥"]`)
			b.Click(`#message-emoji [data-emoji="🥏"]`)
			Eventually("#editor-message").Should(b.HaveValue("come 🔥🥏"))
			Eventually("#editor-emoji").Should(b.HaveValue(""))
		})

		It("writes a list that the email shows as one", func() {
			openEditor()
			b.SetValue("#editor-message", "bring\na disc\ncleats\nsee you")
			b.Run(area + `.setSelectionRange(8, 16)`)
			b.Click(`[data-tool="list"]`)
			Eventually(previewFrame).Should(haveHTML(MatchRegexp(`(?s)bring</p>\s*<ul[^>]*>\s*<li[^>]*>a disc</li>\s*<li[^>]*>cleats</li>\s*</ul>\s*<p[^>]*>see you</p>`)))
		})
	})

	Describe("choosing a GIF", func() {
		It("searches when the boss presses Enter, and never while typing", func() {
			web.gifs.SetGIFs(turkey(1))
			openEditor()
			b.SetValue("#gif-query", "tur")
			b.SetValue("#gif-query", "turkey")
			b.Type("#gif-query", biloba.Keys.Enter)
			Eventually(".gif-result").Should(b.HaveCount(1))
			Ω(web.gifs.Queries()).Should(Equal([]string{"turkey"}))
		})

		It("searches, credits the services it searches, and puts the chosen GIF in the email until it's removed", func() {
			web.gifs.SetGIFs(turkey(1), turkey(2), turkey(3))
			openEditor()
			Eventually(`.giphy-mark img[alt="Powered by GIPHY"]`).Should(b.Exist())
			Eventually(".klipy-mark").Should(b.HaveInnerText("Powered by KLIPY"))
			b.SetValue("#gif-query", "turkey")
			b.Click("#gif-go")
			Eventually(".gif-result img").Should(b.HaveCount(3))
			Eventually(".gif-result img").Should(b.HaveAttribute("src", "https://media.example.com/small-1.gif"))

			second := `.gif-result[aria-label="turkey 2"]`
			b.Click(second)
			Eventually(second).Should(b.HaveAttribute("aria-pressed", "true"))
			Eventually("#chosen-gif").Should(b.HaveInnerText(ContainSubstring("turkey 2")))
			Eventually("#gif-address").Should(b.HaveValue("https://media.example.com/turkey-2.gif"))
			Eventually(previewFrame).Should(haveHTML(ContainSubstring(`<img src="https://media.example.com/turkey-2.gif" alt="turkey 2"`)))

			b.Click("#editor-save")
			Eventually("#editor-status").Should(b.HaveInnerText("Customized and saved"))
			Ω(saved()).Should(Equal(Drafts{EmailInvitation: {GIF: scoreboard.GIF{URL: "https://media.example.com/turkey-2.gif", Alt: "turkey 2", Width: 480, Height: 270}}}))

			b.Click("#gif-remove")
			Eventually("#chosen-gif").ShouldNot(b.Exist())
			Eventually(previewFrame).Should(haveHTML(Not(ContainSubstring("<img"))))
			b.Click("#editor-save")
			Eventually("#editor-status").Should(b.HaveInnerText("This is the standard email"))
			Ω(saved()).Should(BeEmpty())
		})

		It("scrolls through all the results in place, and starts a new search from the top", func() {
			gifs := []giphy.GIF{}
			for n := range 48 {
				gifs = append(gifs, turkey(n+1))
			}
			web.gifs.SetGIFs(gifs...)
			openEditor()
			b.SetValue("#gif-query", "turkey")
			b.Click("#gif-go")
			Eventually(".gif-result").Should(b.HaveCount(48))

			first, last := `.gif-result[aria-label="turkey 1"]`, `.gif-result[aria-label="turkey 48"]`
			Eventually("#gif-results").Should(b.Encloses(first))
			Eventually("#gif-results").ShouldNot(b.Overlaps(last))
			b.ScrollIntoView(last, b.WithinScroller("#gif-results"))
			Eventually("#gif-results").Should(b.Encloses(last))
			b.Realistic().Click(last)
			Eventually("#chosen-gif").Should(b.HaveInnerText(ContainSubstring("turkey 48")))
			Eventually("#gif-results").Should(b.Encloses(last))

			web.gifs.SetGIFs(gifs[:47]...)
			b.Click("#gif-go")
			Eventually(".gif-result").Should(b.HaveCount(47))
			Eventually("#gif-results").Should(b.HaveScrollOffset(HaveField("Top", BeNumerically("==", 0))))
		})

		It("says so when nothing is found, when the hourly limit is used up, and when the search fails, and works again after", func() {
			openEditor()
			b.SetValue("#gif-query", "zzz")
			b.Click("#gif-go")
			Eventually("#gif-none").Should(b.HaveInnerText(ContainSubstring("No GIFs for “zzz”")))

			web.gifs.SetError(giphy.ErrRateLimited)
			b.Click("#gif-go")
			Eventually("#gif-error").Should(b.HaveInnerText(ContainSubstring("Try again in an hour")))
			Eventually("#gif-none").ShouldNot(b.Exist())

			web.gifs.SetError(errors.New("boom"))
			b.Click("#gif-go")
			Eventually("#gif-error").Should(b.HaveInnerText(ContainSubstring("isn't working right now")))

			web.gifs.SetError(nil)
			web.gifs.SetGIFs(turkey(1))
			b.Click("#gif-go")
			Eventually(".gif-result").Should(b.HaveCount(1))
			Eventually("#gif-error").ShouldNot(b.Exist())
		})

		It("takes a pasted address, and offers memes without any tabs when there is no search", func() {
			stubMemegen()
			web.serve(nil)
			openEditor()
			Eventually("#gif-address").Should(b.Exist())
			Eventually(".meme-template").Should(b.HaveCount(3))
			Eventually(".gif-tabs").ShouldNot(b.Exist())
			Eventually("#gif-search").ShouldNot(b.Exist())
			b.SetValue("#gif-address", "https://media.example.com/pasted.gif")
			Eventually(previewFrame).Should(haveHTML(ContainSubstring(`<img src="https://media.example.com/pasted.gif" alt="Animated GIF"`)))
			b.Click("#editor-save")
			Eventually("#editor-status").Should(b.HaveInnerText("Customized and saved"))
			Ω(saved()).Should(Equal(Drafts{EmailInvitation: {GIF: scoreboard.GIF{URL: "https://media.example.com/pasted.gif"}}}))
		})
	})

	Describe("making a meme", func() {
		const preview = "#meme-preview"
		const drawnMeme = "https://api.memegen.link/images/fry/not_sure_if_cloudy/_.jpg?width=600"
		line := func(n int) string {
			return fmt.Sprintf(`.meme-line[aria-label^="Line %d of"]`, n)
		}
		openMemes := func() {
			GinkgoHelper()
			openEditor()
			b.Click("#gif-tab-meme")
			Eventually(".meme-template").Should(b.HaveCount(3))
		}
		memeRequests := func() []string {
			urls := []string{}
			for _, request := range b.AllRequests().Filter(b.RequestMatching(ContainSubstring("memegen.link/images/fry/"))) {
				urls = append(urls, request.URL)
			}
			return urls
		}

		It("has a tab of its own that loads nothing until it's opened, and each tab keeps what's in it", func() {
			stubMemegen()
			web.gifs.SetGIFs(turkey(1))
			openEditor()
			Eventually("#gif-tab-search").Should(b.HaveAttribute("aria-selected", "true"))
			Eventually("#gif-panel-meme").Should(b.Exist())
			Eventually("#gif-panel-meme").ShouldNot(b.BeVisible())
			b.SetValue("#gif-query", "turkey")
			b.Click("#gif-go")
			Eventually(".gif-result").Should(b.HaveCount(1))
			Ω(b.AllRequests().Filter(b.RequestMatching(ContainSubstring("memegen.link")))).Should(BeEmpty())

			b.Click("#gif-tab-meme")
			Eventually("#gif-tab-meme").Should(b.HaveAttribute("aria-selected", "true"))
			Eventually("#gif-panel-search").ShouldNot(b.BeVisible())
			Eventually(".meme-credit").Should(b.HaveProperty("href", "https://memegen.link/"))
			b.Click(memeTemplate("Futurama Fry"))
			b.SetValue(line(1), "not sure if cloudy")

			b.Type("#gif-tab-meme", biloba.Keys.ArrowLeft)
			Eventually("#gif-tab-search").Should(And(b.BeFocused(), b.HaveAttribute("aria-selected", "true")))
			Eventually("#gif-panel-meme").ShouldNot(b.BeVisible())
			Eventually("#gif-query").Should(b.HaveValue("turkey"))
			Eventually("#gif-results").Should(b.BeVisible())

			b.Type("#gif-tab-search", biloba.Keys.ArrowRight)
			Eventually("#gif-tab-meme").Should(b.BeFocused())
			Eventually(line(1)).Should(And(b.BeVisible(), b.HaveValue("not sure if cloudy")))
			Ω(b.AllRequests().Filter(b.RequestMatching(HaveSuffix("memegen.link/templates/")))).Should(HaveLen(1))
		})

		It("finds memes by name or by what they're known for", func() {
			stubMemegen()
			openMemes()
			b.SetValue("#meme-filter", "boyfriend DIST")
			Eventually(".meme-template").Should(And(b.HaveCount(1), b.HaveAttribute("aria-label", "Distracted Boyfriend")))
			b.SetValue("#meme-filter", "not sure")
			Eventually(".meme-template").Should(And(b.HaveCount(1), b.HaveAttribute("aria-label", "Futurama Fry")))
			b.SetValue("#meme-filter", "zzz")
			Eventually("#meme-none").Should(b.HaveInnerText(ContainSubstring("No memes called “zzz”")))
			Eventually(".meme-template").ShouldNot(b.Exist())
			b.SetValue("#meme-filter", "")
			Eventually(".meme-template").Should(b.HaveCount(3))
		})

		It("shows more memes as the boss scrolls, and starts a new filter from the top", func() {
			memes := []string{}
			for n := range 70 {
				memes = append(memes, fmt.Sprintf(`{"id": "m%d", "name": "Meme %d", "lines": 1, "keywords": [], "example": {"text": []}}`, n+1, n+1))
			}
			b.StubRequest(HaveSuffix("api.memegen.link/templates/"), biloba.StubResponse{
				Body:    "[" + strings.Join(memes, ",") + "]",
				Headers: map[string]string{"Content-Type": "application/json", "Access-Control-Allow-Origin": "*"},
			})
			stubMemegen()
			openEditor()
			b.Click("#gif-tab-meme")
			Eventually(".meme-template").Should(b.HaveCount(30))
			b.ScrollIntoView(memeTemplate("Meme 30"), b.WithinScroller("#meme-templates"))
			Eventually(".meme-template").Should(b.HaveCount(60))
			b.ScrollIntoView(memeTemplate("Meme 60"), b.WithinScroller("#meme-templates"))
			Eventually(".meme-template").Should(b.HaveCount(70))

			b.SetValue("#meme-filter", "meme")
			Eventually(".meme-template").Should(b.HaveCount(30))
			Eventually("#meme-templates").Should(b.HaveScrollOffset(HaveField("Top", BeNumerically("==", 0))))
		})

		It("asks for each line of the meme, and keeps the words when the boss tries another", func() {
			stubMemegen()
			openMemes()
			b.Click(memeTemplate("Futurama Fry"))
			Eventually(memeTemplate("Futurama Fry")).Should(b.HaveAttribute("aria-pressed", "true"))
			Eventually(".meme-line").Should(b.HaveCount(2))
			Eventually(line(2)).Should(b.HaveAttribute("placeholder", "Such as: or just stupid"))
			b.SetValue(line(1), "sun")

			b.Click(memeTemplate("Distracted Boyfriend"))
			Eventually(".meme-line").Should(b.HaveCount(3))
			Eventually(line(1)).Should(b.HaveValue("sun"))
			Eventually(preview).Should(b.HaveAttribute("src", "https://api.memegen.link/images/db/sun/_/_.jpg?width=600"))
		})

		It("spells every character the way Memegen reads it", func() {
			clock := b.InstallClock(time.Now())
			stubMemegen()
			openMemes()
			b.Click(memeTemplate("Patrick Star's Wallet"))
			spelled := []string{}
			for i, caption := range []struct{ text, spelling string }{
				{`a_b c-d`, `a__b_c--d`},
				{`why? me & 5%`, `why~q_me_~a_5~p`},
				{`#1 and/or \`, `~h1_and~sor_~b`},
				{`<3 > "it's"`, `~l3_~g_''it's''`},
				{`  `, `_`},
				{`..`, `.._`},
				{`🥏 café+`, `%F0%9F%A5%8F_caf%C3%A9%2B`},
				{`wow...`, `wow...`},
			} {
				b.SetValue(line(i+1), caption.text)
				spelled = append(spelled, caption.spelling)
			}
			clock.FastForward(time.Second)
			Eventually(preview).Should(b.HaveAttribute("src", "https://api.memegen.link/images/wallet/"+strings.Join(spelled, "/")+".jpg?width=600"))
		})

		It("draws the meme once the boss stops typing, and won't use one it hasn't shown", func() {
			start := time.Now()
			clock := b.InstallClock(start)
			stubMemegen()
			openMemes()
			b.Click(memeTemplate("Futurama Fry"))
			Eventually("#meme-use").Should(b.BeEnabled())
			Eventually(memeRequests).Should(HaveLen(1))

			clock.PauseAt(start.Add(time.Hour))
			for _, words := range []string{"n", "not", "not sure if cloudy"} {
				b.SetValue(line(1), words)
				clock.RunFor(400 * time.Millisecond)
			}
			Eventually("#meme-use").Should(b.HaveProperty("disabled", true))
			Consistently(memeRequests).Should(HaveLen(1))

			clock.Resume()
			Eventually(memeRequests).Should(HaveExactElements(HaveSuffix("/fry/_/_.jpg?width=600"), Equal(drawnMeme)))
			Eventually("#meme-use").Should(b.BeEnabled())
		})

		It("puts the meme in the email, still or animated, until it's removed", func() {
			clock := b.InstallClock(time.Now())
			stubMemegen()
			openMemes()
			b.Click(memeTemplate("Futurama Fry"))
			b.SetValue(line(1), "not sure if cloudy")
			clock.FastForward(time.Second)
			Eventually(preview).Should(b.HaveAttribute("src", drawnMeme))
			b.Click("#meme-use")
			Eventually("#meme-use").Should(b.HaveProperty("disabled", true))
			Eventually("#chosen-gif").Should(b.HaveInnerText(ContainSubstring("Futurama Fry: not sure if cloudy")))
			Eventually("#gif-address").Should(b.HaveValue(drawnMeme))
			Eventually(previewFrame).Should(haveHTML(ContainSubstring(`<img src="` + drawnMeme + `" alt="Futurama Fry: not sure if cloudy"`)))
			b.Click("#editor-save")
			Eventually("#editor-status").Should(b.HaveInnerText("Customized and saved"))
			Ω(saved()).Should(Equal(Drafts{EmailInvitation: {GIF: scoreboard.GIF{URL: drawnMeme, Alt: "Futurama Fry: not sure if cloudy", Width: 600, Height: 449}}}))

			b.Click("#meme-animated")
			animated := "https://api.memegen.link/images/fry/not_sure_if_cloudy/_.gif?width=480"
			Eventually(preview).Should(b.HaveAttribute("src", animated))
			b.Click("#meme-use")
			Eventually(previewFrame).Should(haveHTML(ContainSubstring(animated)))

			b.Click("#gif-remove")
			Eventually("#chosen-gif").ShouldNot(b.Exist())
			Eventually("#meme-use").Should(b.BeEnabled())
		})

		It("says when the memes can't be loaded, and tries again", func() {
			var down atomic.Bool
			down.Store(true)
			b.StubRequest(Satisfy(func(url string) bool {
				return down.Load() && strings.HasSuffix(url, "memegen.link/templates/")
			}), biloba.StubResponse{Status: 503, Headers: map[string]string{"Access-Control-Allow-Origin": "*"}})
			stubMemegen()
			openEditor()
			b.Click("#gif-tab-meme")
			Eventually("#meme-failed").Should(b.HaveInnerText(ContainSubstring("couldn't be loaded")))
			Eventually(".meme-template").ShouldNot(b.Exist())

			down.Store(false)
			b.Click("#meme-retry")
			Eventually(".meme-template").Should(b.HaveCount(3))
			Eventually("#meme-failed").ShouldNot(b.Exist())
		})

		It("says when a meme can't be drawn, and doesn't offer to use it", func() {
			b.StubRequest(ContainSubstring("memegen.link/images/fry/"), biloba.StubResponse{Status: 500})
			stubMemegen()
			openMemes()
			b.Click(memeTemplate("Futurama Fry"))
			Eventually("#meme-undrawable").Should(b.Exist())
			Eventually("#meme-use").Should(b.HaveProperty("disabled", true))

			b.Click(memeTemplate("Distracted Boyfriend"))
			Eventually("#meme-undrawable").ShouldNot(b.Exist())
			Eventually("#meme-use").Should(b.BeEnabled())
		})
	})

	Describe("sending an email that has unsaved changes", func() {
		It("saves them first, then sends, leaving another email's unsaved changes alone", func() {
			openEditor()
			selectTab(EmailNoGame)
			b.SetValue("#editor-message", "Not yet")
			selectTab(EmailGameOn)
			b.SetValue("#editor-message", "See you **there**")
			Eventually("#sends-game-on").Should(b.HaveInnerText(ContainSubstring("They're saved when you send.")))
			b.Click("#game-on")

			Eventually("#whats-next").Should(b.HaveInnerText(ContainSubstring("Game on is out")))
			Ω(web.outbox.Emails()).Should(HaveLen(1))
			Ω(web.outbox.LastEmail()).Should(HaveHTML(ContainSubstring("See you <strong>there</strong>")))
			Ω(saved()).Should(Equal(Drafts{EmailGameOn: {Message: "See you **there**"}}))
			Eventually(tab(EmailNoGame) + " .unsaved-mark").Should(b.Exist())
		})

		It("sends nothing when they can't be saved", func() {
			openEditor()
			b.SetValue("#editor-headline", "a headline that is far too long to fit in the header of an email")
			b.Click("#run-poll")

			Eventually("#error-text").Should(b.HaveInnerText(ContainSubstring("the headline is too long")))
			Eventually("#run-poll").Should(b.HaveProperty("disabled", false))
			Consistently(web.outbox.Emails).Should(BeEmpty())
			Ω(web.disco.GetSnapshot()).Should(And(HaveState(StatePending), HavePoll(false)))
			Eventually("#editor-headline").Should(b.HaveValue(HavePrefix("a headline")))
		})
	})

	It("fits a phone, with the preview below the form, and sits side by side on a desktop", func() {
		stubMemegen()
		web.gifs.SetGIFs(turkey(1), turkey(2), turkey(3))
		b.SetWindowSize(375, 800, b.Mobile(), b.TouchScreen())
		openEditor()
		b.SetValue("#gif-query", "turkey")
		b.Click("#gif-go")
		Eventually(".gif-result").Should(b.HaveCount(3))
		Eventually(`document.documentElement.scrollWidth`).Should(b.EvaluateTo(BeNumerically("==", 375)))
		for _, inside := range []string{".editor-tabs", "#editor-subject", ".editor-heading", ".toolbar", ".gif-results", ".editor-actions", "#editor-preview"} {
			Eventually("#emails-section").Should(b.Encloses(inside))
		}
		Eventually("#editor-preview").Should(b.BeBelow(".editor-form"))

		b.Click("#gif-tab-meme")
		b.Click(memeTemplate("Patrick Star's Wallet"))
		Eventually("#meme-use").Should(b.BeEnabled())
		Eventually(`document.documentElement.scrollWidth`).Should(b.EvaluateTo(BeNumerically("==", 375)))
		for _, inside := range []string{".gif-tabs", "#meme-templates", "#meme-editor", "#meme-preview", "#meme-use"} {
			Eventually("#emails-section").Should(b.Encloses(inside))
		}

		b.SetWindowSize(1280, 900)
		Eventually("#editor-preview").Should(b.BeRightOf(".editor-form"))
	})
})
