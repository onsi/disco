package scoreboard_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	. "github.com/onsi/disco/scoreboard"
)

var _ = Describe("ListEmails", func() {
	emails := ListEmails{
		{Name: "invitation", Label: "Invitation", Subject: "Come play", Design: Email{Emoji: "🥗", Headline: "Lunch?"}},
		{Name: "no_game", Label: "No game", Subject: "No game", Design: Email{Emoji: "😕", Headline: "No game"}},
	}

	It("lists the standard emails", func() {
		Ω(emails.Standards()).Should(Equal([]StandardEmail{
			{Name: "invitation", Label: "Invitation", Emoji: "🥗", Headline: "Lunch?"},
			{Name: "no_game", Label: "No game", Emoji: "😕", Headline: "No game"},
		}))
	})

	It("saves a tidied draft, and drops an empty one, without touching the drafts it was given", func() {
		first, err := emails.SaveDraft(nil, "invitation", Draft{Headline: " Salad "})
		Ω(err).ShouldNot(HaveOccurred())
		Ω(first).Should(Equal(Drafts{"invitation": {Headline: "Salad"}}))

		second, err := emails.SaveDraft(first, "no_game", Draft{Emoji: "🌧️"})
		Ω(err).ShouldNot(HaveOccurred())
		Ω(second).Should(HaveLen(2))

		third, err := emails.SaveDraft(second, "invitation", Draft{Headline: " "})
		Ω(err).ShouldNot(HaveOccurred())
		Ω(third).Should(Equal(Drafts{"no_game": {Emoji: "🌧️"}}))
		Ω(first).Should(HaveLen(1))
		Ω(second).Should(HaveLen(2))

		Ω(emails.SaveDraft(nil, "invitation", Draft{})).Should(BeEmpty())
	})

	It("refuses an unknown email and a bad draft, keeping the drafts", func() {
		drafts := Drafts{"no_game": {Emoji: "🌧️"}}
		kept, err := emails.SaveDraft(drafts, "floop", Draft{})
		Ω(err).Should(MatchError(`unknown email: "floop"`))
		Ω(kept).Should(Equal(drafts))
		kept, err = emails.SaveDraft(drafts, "no_game", Draft{GIF: GIF{URL: "nope"}})
		Ω(err).Should(MatchError(ContainSubstring("https://")))
		Ω(kept).Should(Equal(drafts))
	})

	It("previews a draft", func() {
		preview, err := emails.PreviewDraft("invitation", Draft{Headline: "Salad"})
		Ω(err).ShouldNot(HaveOccurred())
		Ω(preview.Subject).Should(Equal("Come play"))
		Ω(preview.HTML).Should(And(ContainSubstring("Salad"), ContainSubstring("🥗"), Not(ContainSubstring("Lunch?"))))
	})
})
