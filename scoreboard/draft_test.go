package scoreboard_test

import (
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	. "github.com/onsi/disco/scoreboard"
)

var _ = Describe("Draft", func() {
	gif := GIF{URL: "https://media.example.com/turkey.gif", Alt: "a turkey", Width: 480, Height: 270}
	standard := Email{Tone: GameOn, Emoji: "🎉", Headline: "GAME ON!", Date: "Saturday 12/26", Lede: "See you there"}

	Describe("applying one to an email", func() {
		It("changes nothing when it's empty", func() {
			Ω(standard.WithDraft(Draft{})).Should(Equal(standard))
			Ω(Draft{}.IsEmpty()).Should(BeTrue())
		})

		DescribeTable("changes only the field that is filled in",
			func(draft Draft, change func(*Email)) {
				expected := standard
				change(&expected)
				Ω(standard.WithDraft(draft)).Should(Equal(expected))
				Ω(draft.IsEmpty()).Should(BeFalse())
			},
			Entry("the emoji", Draft{Emoji: "🦃"}, func(e *Email) { e.Emoji = "🦃" }),
			Entry("the headline", Draft{Headline: "Turkey"}, func(e *Email) { e.Headline = "Turkey" }),
			Entry("the message", Draft{Message: "Come **play**"}, func(e *Email) { e.Message = "Come **play**" }),
			Entry("the GIF", Draft{GIF: gif}, func(e *Email) { e.GIF = gif }),
		)

		It("leaves the design alone for a subject, which still counts as a change", func() {
			Ω(standard.WithDraft(Draft{Subject: "Turkey bowl"})).Should(Equal(standard))
			Ω(Draft{Subject: "Turkey bowl"}.IsEmpty()).Should(BeFalse())
		})

		It("escapes everything but the message", func() {
			const evil = `<b>&"`
			html := standard.WithDraft(Draft{Emoji: evil, Headline: evil, Message: "<b>bold</b>", GIF: GIF{URL: gif.URL, Alt: evil}}).HTML()
			Ω(strings.Count(html, "&lt;b&gt;&amp;&#34;")).Should(Equal(3))
			Ω(html).Should(ContainSubstring("<b>bold</b>"))
		})
	})

	Describe("tidying", func() {
		It("trims every field", func() {
			Ω(Draft{Emoji: " 🦃 ", Headline: "\tTurkey ", Message: "\n\nhi\n", GIF: GIF{URL: " " + gif.URL + " ", Alt: " a\n turkey ", Width: 480, Height: 270}}.Tidy()).
				Should(Equal(Draft{Emoji: "🦃", Headline: "Turkey", Message: "hi", GIF: gif}))
		})

		DescribeTable("keeps a subject on one line, so it can't add headers",
			func(typed string, expected string) {
				Ω(Draft{Subject: typed}.Tidy()).Should(Equal(Draft{Subject: expected}))
			},
			Entry("spaces", "  Turkey \t  bowl  ", "Turkey bowl"),
			Entry("a new line", "Turkey\nbowl", "Turkey bowl"),
			Entry("a header smuggled in", "Turkey\r\nBcc: eve@example.com\r\n", "Turkey Bcc: eve@example.com"),
			Entry("other line breaks", "a\vb\fc\u0085d\u2028e\u2029f", "a b c d e f"),
		)

		It("is empty when there's nothing but space, or a GIF with no address", func() {
			tidied, err := Draft{Subject: " \n", Emoji: " ", Headline: " ", Message: "\n", GIF: GIF{Alt: "gone", Width: 3}}.Tidy()
			Ω(err).ShouldNot(HaveOccurred())
			Ω(tidied.IsEmpty()).Should(BeTrue())
		})

		DescribeTable("takes characters, not bytes, up to the limit",
			func(length int, draft func(string) Draft, name string) {
				_, err := draft(strings.Repeat("é", length)).Tidy()
				Ω(err).ShouldNot(HaveOccurred())
				_, err = draft(strings.Repeat("é", length+1)).Tidy()
				Ω(err).Should(MatchError(ContainSubstring("the %s is too long: %d characters, and the most is %d", name, length+1, length)))
			},
			Entry("subject", 150, func(s string) Draft { return Draft{Subject: s} }, "subject"),
			Entry("emoji", 16, func(s string) Draft { return Draft{Emoji: s} }, "emoji"),
			Entry("headline", 60, func(s string) Draft { return Draft{Headline: s} }, "headline"),
			Entry("message", 5000, func(s string) Draft { return Draft{Message: s} }, "message"),
		)

		DescribeTable("refuses a GIF address that isn't a full https link",
			func(url string) {
				_, err := Draft{GIF: GIF{URL: url}}.Tidy()
				Ω(err).Should(MatchError("the GIF's address must be a full link that starts with https://"))
			},
			Entry(nil, "http://example.com/x.gif"),
			Entry(nil, "example.com/x.gif"),
			Entry(nil, "javascript:alert(1)"),
			Entry(nil, "data:image/gif;base64,R0lG"),
			Entry(nil, "https://"),
			Entry(nil, "https:// nope"),
		)
	})
})
