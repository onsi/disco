package lunchtimedisco_test

import (
	"errors"

	"github.com/onsi/biloba"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/onsi/disco/giphy"
	. "github.com/onsi/disco/lunchtimedisco"
	"github.com/onsi/disco/scoreboard"
)

var _ = Describe("Editing the week's emails on the lunchtime boss page", func() {
	var web *lunchtimeWeb

	const editorPreview = "#editor-preview iframe"
	const previewSubject = "#editor-preview .preview-subject"
	const subjectHint = `[data-test="subject-hint"]`
	const sendPreview = "#preview-message iframe"
	const confirm = "button.confirm-message"
	const sent = ".message.success"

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
	openPage := func() {
		GinkgoHelper()
		b.Navigate(web.bossURL)
		Eventually(editorPreview).Should(haveHTML(ContainSubstring("Lunch frisbee?")))
	}
	choose := func(message string) {
		GinkgoHelper()
		b.Click(message)
		Eventually("#sends-message").Should(b.Exist())
	}
	state := func() LunchtimeDiscoState {
		return web.disco.GetSnapshot().State
	}

	BeforeEach(func() {
		web = serveLunchtimeDisco()
		web.signUp("Onsi Fakhouri <onsijoe@gmail.com>", "A", "F")
		web.signUp("Jane Player <jane@example.com>", "F")
		web.command(BossCommand{CommandType: CommandAdminInvite})
		web.outbox.Clear()
	})

	It("starts from the six standard emails", func() {
		openPage()
		Eventually(".editor-tab").Should(b.EachHaveInnerText(Equal([]string{"Invitation", "No invitation", "Badger", "Game on", "No game", "Reminder"})))
		for email, standard := range map[EmailName][3]string{
			EmailInvitation:   {"🥗", "Lunch frisbee?", "Lunchtime Bible Park Frisbee - Week of 9/25"},
			EmailNoInvitation: {"😕", "No lunch game", "No Lunchtime Bible Park Frisbee This Week"},
			EmailBadger:       {"📣", "We need players!", "Need more players for Lunchtime game - week of 9/25"},
			EmailGameOn:       {"🎉", "GAME ON!", "GAME ON! (the game’s day and time)"},
			EmailNoGame:       {"😕", "No lunch game", "No Lunchtime Game This Week"},
			EmailReminder:     {"🥏", "Game on TODAY!", "Reminder: GAME ON TODAY! (the game’s day and time)"},
		} {
			selectTab(email)
			Eventually("#editor-subject").Should(b.HaveAttribute("placeholder", standard[2]))
			Eventually("#editor-emoji").Should(b.HaveAttribute("placeholder", standard[0]))
			Eventually("#editor-headline").Should(b.HaveAttribute("placeholder", standard[1]))
			Eventually(editorPreview).Should(haveHTML(ContainSubstring(standard[1])))
			Eventually("#editor-status").Should(b.HaveInnerText("This is the standard email"))
		}
	})

	It("previews as the boss types, saves, shows it again after a reload, and goes back to standard", func() {
		openPage()
		selectTab(EmailBadger)
		b.SetValue("#editor-headline", "Burn off the turkey")
		b.SetValue("#editor-message", "Bring the **cousins**")
		Eventually(editorPreview).Should(haveHTML(And(ContainSubstring("Burn off the turkey"), ContainSubstring("Bring the <strong>cousins</strong>"))))
		Ω(web.disco.GetSnapshot().Drafts).Should(BeEmpty())

		b.Click("#editor-save")
		Eventually("#editor-status").Should(b.HaveInnerText("Customized and saved"))
		Ω(web.disco.GetSnapshot().Drafts).Should(Equal(scoreboard.Drafts{EmailBadger: {Headline: "Burn off the turkey", Message: "Bring the **cousins**"}}))

		openPage()
		Eventually(tab(EmailBadger) + " .customized-mark").Should(b.Exist())
		selectTab(EmailBadger)
		Eventually("#editor-headline").Should(b.HaveValue("Burn off the turkey"))
		b.Click("#editor-standard")
		Eventually("#editor-status").Should(b.HaveInnerText("This is the standard email"))
		Ω(web.disco.GetSnapshot().Drafts).Should(BeEmpty())
		Ω(web.outbox.Emails()).Should(BeEmpty())
	})

	It("previews, saves and shows again a subject of the boss's own, warning that it starts a new conversation", func() {
		openPage()
		Eventually(subjectHint).Should(b.HaveInnerText("A new subject starts a new conversation in Gmail."))
		b.SetValue("#editor-subject", "Turkey bowl")
		Eventually(previewSubject).Should(b.HaveInnerText("Subject: Turkey bowl"))
		b.Click("#editor-save")
		Eventually("#editor-status").Should(b.HaveInnerText("Customized and saved"))
		Ω(web.disco.GetSnapshot().Drafts).Should(Equal(scoreboard.Drafts{EmailInvitation: {Subject: "Turkey bowl"}}))

		openPage()
		Eventually("#editor-subject").Should(b.HaveValue("Turkey bowl"))
		Eventually(previewSubject).Should(b.HaveInnerText("Subject: Turkey bowl"))
		b.Click("#editor-standard")
		Eventually("#editor-status").Should(b.HaveInnerText("This is the standard email"))
		Eventually("#editor-subject").Should(b.HaveValue(""))
		Eventually(previewSubject).Should(b.HaveInnerText("Subject: Lunchtime Bible Park Frisbee - Week of 9/25"))
		Ω(web.disco.GetSnapshot().Drafts).Should(BeEmpty())
	})

	It("offers the thread's subject as the standard one once there's a thread", func() {
		web.command(BossCommand{CommandType: CommandAdminBadger})
		web.disco.HandleIncomingEmail(web.outbox.LastEmail())
		Eventually(web.disco.GetSnapshot).Should(HaveField("ThreadEmail.IsZero()", BeFalse()))
		openPage()
		Eventually("#editor-subject").Should(b.HaveAttribute("placeholder", "Re: Need more players for Lunchtime game - week of 9/25"))
		b.SetValue("#editor-subject", "Turkey bowl")
		Eventually(previewSubject).Should(b.HaveInnerText("Subject: Turkey bowl"))
	})

	It("finds GIFs", func() {
		b.StubRequest(ContainSubstring("media.example.com"), biloba.StubResponse{
			Body:    `<svg xmlns="http://www.w3.org/2000/svg" width="480" height="270"/>`,
			Headers: map[string]string{"Content-Type": "image/svg+xml"},
		})
		image := giphy.Image{URL: "https://media.example.com/turkey.gif", Width: 480, Height: 270}
		web.gifs.SetGIFs(giphy.GIF{Alt: "a turkey", Thumbnail: image, Image: image})
		openPage()
		b.SetValue("#gif-query", "turkey")
		b.Click("#gif-go")
		b.Click(".gif-result")
		Eventually(editorPreview).Should(haveHTML(ContainSubstring(`<img src="https://media.example.com/turkey.gif" alt="a turkey"`)))
		Ω(web.gifs.Queries()).Should(Equal([]string{"turkey"}))
	})

	It("makes memes", func() {
		b.StubRequest(HaveSuffix("api.memegen.link/templates/"), biloba.StubResponse{
			Body:    `[{"id": "fry", "name": "Futurama Fry", "lines": 1, "keywords": [], "example": {"text": []}}]`,
			Headers: map[string]string{"Content-Type": "application/json", "Access-Control-Allow-Origin": "*"},
		})
		b.StubRequest(HavePrefix("https://api.memegen.link/images/"), biloba.StubResponse{
			Body:    `<svg xmlns="http://www.w3.org/2000/svg" width="600" height="449"/>`,
			Headers: map[string]string{"Content-Type": "image/svg+xml"},
		})
		openPage()
		b.Click("#gif-tab-meme")
		b.Click(".meme-template")
		b.Click("#meme-use")
		Eventually(editorPreview).Should(haveHTML(ContainSubstring(`<img src="https://api.memegen.link/images/fry/_.jpg?width=600" alt="Futurama Fry"`)))
	})

	Describe("the email a send button sends", func() {
		It("is named, says whether it's customized, and opens in the editor", func() {
			web.saveDraft(EmailNoGame, scoreboard.Draft{Message: "Too **cold**"})
			openPage()
			choose("#badger")
			Eventually("#sends-message").Should(b.HaveInnerText(ContainSubstring("Sends the Badger email: standard")))
			b.Click("#toggle-preview-message")
			Eventually(sendPreview).Should(And(haveHTML(ContainSubstring("We need players!")), b.HaveAttribute("sandbox", "")))
			Eventually("#preview-message").Should(b.HaveInnerText(ContainSubstring("Subject: Need more players for Lunchtime game - week of 9/25")))

			b.Click("#no-game")
			Eventually("#sends-message").Should(b.HaveInnerText(ContainSubstring("Sends the No game email: ✏️ customized")))
			Eventually(sendPreview).Should(haveHTML(ContainSubstring("Too <strong>cold</strong>")))
			b.Click("#edit-message")
			Eventually(tab(EmailNoGame)).Should(b.HaveAttribute("aria-pressed", "true"))
			Eventually("#emails-section h2").Should(b.BeInViewport())
		})

		It("follows the chosen game and time, in both previews, after an example", func() {
			openPage()
			choose("#game-on")
			b.Click("#toggle-preview-message")
			selectTab(EmailGameOn)
			for _, preview := range []string{"#preview-message", "#editor-preview"} {
				Eventually(preview + ` [data-test="preview-note"]`).Should(b.HaveInnerText(ContainSubstring("This is an example")))
				Eventually(preview + " .preview-subject").Should(b.HaveInnerText("Subject: GAME ON! Wednesday 9/27 at 11:00am"))
			}
			Eventually("#editor-subject").Should(b.HaveAttribute("placeholder", "GAME ON! (the game’s day and time)"))
			Eventually(confirm).Should(b.HaveProperty("disabled", true))

			b.Click("#game-option-A")
			for _, preview := range []string{"#preview-message", "#editor-preview"} {
				Eventually(preview + " .preview-subject").Should(b.HaveInnerText("Subject: GAME ON! Tuesday 9/26 at 10:00am"))
				Eventually(preview + ` [data-test="preview-note"]`).ShouldNot(b.Exist())
			}
			Eventually("#editor-subject").Should(b.HaveAttribute("placeholder", "GAME ON! Tuesday 9/26 at 10:00am"))

			b.SetValue("#override-start-time", "10:15am")
			for _, preview := range []string{"#preview-message", "#editor-preview"} {
				Eventually(preview + " .preview-subject").Should(b.HaveInnerText("Subject: GAME ON! Tuesday 9/26 at 10:15am"))
				Eventually(preview + " iframe").Should(haveHTML(And(ContainSubstring(">10:15am<"), ContainSubstring("1 player"))))
			}
			Eventually("#editor-subject").Should(b.HaveAttribute("placeholder", "GAME ON! Tuesday 9/26 at 10:15am"))
			Ω(web.disco.GetSnapshot().GameOnGameKey).Should(BeEmpty())

			b.Click(confirm)
			Eventually(sent).Should(b.HaveInnerText("Got it, thanks!"))
			Ω(web.outbox.LastEmail()).Should(HaveSubject("GAME ON! Tuesday 9/26 at 10:15am"))
			Ω(web.disco.GetSnapshot()).Should(HaveField("GameOnGameKey", "A"))
		})
	})

	Describe("sending", func() {
		It("saves unsaved changes first, keeping the chosen game and another email's changes", func() {
			openPage()
			selectTab(EmailNoGame)
			b.SetValue("#editor-message", "Not yet")
			selectTab(EmailGameOn)
			b.SetValue("#editor-message", "See you **there**")
			choose("#game-on")
			b.Click("#game-option-F")
			Eventually("#sends-message").Should(b.HaveInnerText(ContainSubstring("They're saved when you send.")))
			b.Click(confirm)

			Eventually(sent).Should(b.HaveInnerText("Got it, thanks!"))
			Ω(web.outbox.Emails()).Should(HaveLen(1))
			Ω(web.outbox.LastEmail()).Should(And(HaveSubject("GAME ON! Wednesday 9/27 at 11:00am"), HaveHTML(ContainSubstring("See you <strong>there</strong>"))))
			Ω(web.disco.GetSnapshot().Drafts).Should(Equal(scoreboard.Drafts{EmailGameOn: {Message: "See you **there**"}}))
			Eventually(tab(EmailNoGame) + " .unsaved-mark").Should(b.Exist())
			Eventually("#game-on").ShouldNot(b.Exist())
			Eventually("#no-game").Should(b.Exist())
		})

		It("sends nothing when the changes can't be saved", func() {
			openPage()
			selectTab(EmailNoGame)
			b.SetValue("#editor-headline", "a headline that is far too long to fit in the header of an email")
			choose("#no-game")
			b.Click(confirm)

			Eventually("#error-text").Should(b.HaveInnerText(ContainSubstring("the headline is too long")))
			Eventually(confirm).Should(b.HaveProperty("disabled", false))
			Consistently(web.outbox.Emails).Should(BeEmpty())
			Ω(state()).Should(Equal(StateInviteSent))
			Eventually("#editor-headline").Should(b.HaveValue(HavePrefix("a headline")))
			Eventually(sent).ShouldNot(b.Exist())
		})

		It("says why a send failed, and works once the problem is gone", func() {
			openPage()
			web.outbox.SetError(errors.New("smtp is down"))
			choose("#no-game")
			b.Click(confirm)
			Eventually("#error-text").Should(b.HaveInnerText("smtp is down"))
			Eventually(sent).ShouldNot(b.Exist())
			Ω(state()).Should(Equal(StateInviteSent))

			web.outbox.SetError(nil)
			b.Click(confirm)
			Eventually(sent).Should(b.HaveInnerText("Got it, thanks!"))
			Eventually("#error-banner").ShouldNot(b.Exist())
			Ω(state()).Should(Equal(StateNoGameSent))
		})

		It("can't be done twice at once", func() {
			openPage()
			hold := b.HoldResponse(Equal(web.bossURL))
			choose("#badger")
			b.Click(confirm)
			hold.Await()
			Eventually(confirm).Should(b.HaveProperty("disabled", true))
			Eventually(sent).ShouldNot(b.Exist())
			hold.Release()
			Eventually(sent).Should(b.Exist())
			Ω(hold.Count()).Should(Equal(1))
			Ω(web.outbox.Emails()).Should(HaveLen(1))
		})
	})

	It("keeps the games picked for a player while an email is saved, and submits them", func() {
		openPage()
		b.Click(b.ByCSS(".pc-name").ContainingText("Jane Player"))
		Eventually("#F").Should(b.HaveClass("selected"))
		b.Click("#G")
		Eventually("#G").Should(b.HaveClass("selected"))
		b.SetValue("#editor-headline", "Salad")
		b.Click("#editor-save")
		Eventually("#editor-status").Should(b.HaveInnerText("Customized and saved"))
		Eventually("#G").Should(b.HaveClass("selected"))
		Ω(web.disco.GetSnapshot()).Should(HaveGameCount("G", 0))

		b.Click("button.submit")
		Eventually(".message.set-games.success").Should(b.HaveInnerText("Got it, thanks!"))
		Ω(web.disco.GetSnapshot()).Should(HaveGameCount("G", 1))
		Eventually("td.game.selected").Should(b.HaveCount(0))
	})

	It("fits a phone, with the preview below the form, and sits side by side on a desktop", func() {
		b.SetWindowSize(390, 800, b.Mobile(), b.TouchScreen())
		openPage()
		choose("#game-on")
		b.Click("#toggle-preview-message")
		Eventually(sendPreview).Should(b.Exist())
		Eventually(`document.documentElement.scrollWidth`).Should(b.EvaluateTo(BeNumerically("==", 390)))
		for _, inside := range []string{".editor-tabs", "#editor-subject", ".toolbar", ".editor-actions", "#editor-preview"} {
			Eventually("#emails-section").Should(b.Encloses(inside))
		}
		Eventually("#page").Should(b.Encloses("#preview-message"))
		Eventually("#editor-preview").Should(b.BeBelow(".editor-form"))

		b.SetWindowSize(1280, 900)
		Eventually("#editor-preview").Should(b.BeRightOf(".editor-form"))
	})
})
