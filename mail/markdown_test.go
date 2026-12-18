package mail_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	. "github.com/onsi/disco/mail"
)

var _ = Describe("Markdown bodies", func() {
	DescribeTable("the plain-text alternative",
		func(markdown string, expected string) {
			Ω(E().WithBody(Markdown(markdown)).Text).Should(Equal(expected))
		},
		Entry("emphasis markers are dropped", "This is *em*, _em_, **strong**, __strong__ and ~~gone~~.", "This is em, em, strong, strong and gone."),
		Entry("paragraphs stay separated by a blank line", "One\n\nTwo\n\n\n\nThree", "One\n\nTwo\n\nThree"),
		Entry("a trailing newline is not kept", "Hello\n", "Hello"),
		Entry("a soft line break stays a line break", "First line\nSecond line", "First line\nSecond line"),
		Entry("a <br> is a line break", "**Where**: the park<br>\n**When**: noon<br>\n**What**: shirts<br>", "Where: the park\nWhen: noon\nWhat: shirts"),
		Entry("a signature's <br> is a line break", "Disco 🪩<br>[sedenverultimate.net](https://www.sedenverultimate.net)", "Disco 🪩\nsedenverultimate.net (https://www.sedenverultimate.net)"),
		Entry("headings are plain lines", "# Hello\n\n## There\n\nBody", "Hello\n\nThere\n\nBody"),
		Entry("a code span keeps its text", "Run `make test` now", "Run make test now"),
		Entry("a code span keeps its underscores", "Use `a_b_c` here", "Use a_b_c here"),
		Entry("a fenced code block keeps its text", "Before\n\n```\nfunc main() {}\n```\n\nAfter", "Before\n\nfunc main() {}\n\nAfter"),
		Entry("backslash escapes are resolved", `Escaped \_underscores\_ and \*stars\* and \# hash`, "Escaped _underscores_ and *stars* and # hash"),
		Entry("an address with several underscores is intact", "Write to a_b_c@example.com or d\\_e\\_f@example.com", "Write to a_b_c@example.com or d_e_f@example.com"),
		Entry("HTML entities are decoded", "It&rsquo;s &amp; &lt;b&gt; &#169; &copy; &#x41;", "It’s & <b> © © A"),
		Entry("a bare ampersand is untouched", "Fish & chips &copy chips", "Fish & chips &copy chips"),
		Entry("bullets are lines", "- one\n- two\n- three", "- one\n- two\n- three"),
		Entry("a boss status list reads as lines", "- Current State: Waiting\n- Next Event on: Friday 1/2\n- a_b@example.com: 2", "- Current State: Waiting\n- Next Event on: Friday 1/2\n- a_b@example.com: 2"),
		Entry("numbered items are numbered lines", "1. one\n1. two\n1. three", "1. one\n2. two\n3. three"),
		Entry("nested lists are indented", "- one\n  - inner a\n  - inner b\n- two", "- one\n  - inner a\n  - inner b\n- two"),
		Entry("a list between paragraphs is separated from them", "Before:\n\n- one\n- two\n\nAfter", "Before:\n\n- one\n- two\n\nAfter"),
		Entry("a horizontal rule is kept as a rule", "Above\n\n---\n\nBelow", "Above\n\n---\n\nBelow"),
		Entry("a block quote is quoted", "> quoted *text*\n> more", "> quoted text\n> more"),
		Entry("a link is its text then its url", `Visit [the site](https://example.com/page?a=1&b=2) now`, "Visit the site (https://example.com/page?a=1&b=2) now"),
		Entry("a link whose text is its url is just the url", "Dashboard: [https://example.com/boss/123](https://example.com/boss/123)", "Dashboard: https://example.com/boss/123"),
		Entry("a bare url is just the url", "Dashboard: https://example.com/boss/123", "Dashboard: https://example.com/boss/123"),
		Entry("a bold link is its text then its url", "**[Click here to sign up](https://example.com/lunchtime/abc)**", "Click here to sign up (https://example.com/lunchtime/abc)"),
		Entry("a mailto link is its text then the address", `Just [reply and say "in"](mailto:disco@example.com?subject=Re:Saturday Frisbee 1/2&body=in) .`, `Just reply and say "in" (disco@example.com) .`),
		Entry("a mailto link whose text is the address is the bracketed address", "[disco@example.com](mailto:disco@example.com)", "<disco@example.com>"),
		Entry("an autolinked address stays bracketed", "I've set games for John Player <john@example.com> : A,E", "I've set games for John Player <john@example.com> : A,E"),
		Entry("an image is its alt text", "![the grass](https://example.com/grass.jpg)", "the grass"),
		Entry("a table is a line per row", "| a | b |\n|---|---|\n| 1 | 2 |\n| 3 | 4 |", "a | b\n1 | 2\n3 | 4"),
		Entry("an HTML table of games is a line per game", "Hey boss,\n\n"+gamesTable+"\n\nDone", "Hey boss,\n\nFriday 1/2\n12PM, 2\n1PM, 0\nSaturday 1/3\n12PM, 1\n\nDone"),
		Entry("an HTML block is its text", "<div>\n<p>Hello <b>there</b></p>\n</div>", "Hello there"),
	)

	DescribeTable("the HTML alternative",
		func(markdown string, expected string) {
			Ω(E().WithBody(Markdown(markdown)).HTML).Should(Equal(expected))
		},
		Entry("a date in a paragraph is not turned into a fraction", "The game is Friday 1/2 at 9", "<p>The game is Friday 1/2 at 9</p>\n"),
		Entry("quarters and halves in a list are not turned into fractions", "- 1/2\n- 1/4\n- 3/4\n- 1/4th and 3/4ths", "<ul>\n<li>1/2</li>\n<li>1/4</li>\n<li>3/4</li>\n<li>1/4th and 3/4ths</li>\n</ul>\n"),
		Entry("a bold date is not turned into a fraction", "**Saturday 1/2**", "<p><strong>Saturday 1/2</strong></p>\n"),
		Entry("other smart punctuation still applies", `She said "hi" -- it's fine...`, "<p>She said &ldquo;hi&rdquo; &ndash; it&rsquo;s fine&hellip;</p>\n"),
		Entry("links open in a new tab", "[x](https://example.com)", "<p><a href=\"https://example.com\" target=\"_blank\">x</a></p>\n"),
		Entry("an address with several underscores is intact", "a_b_c@example.com and d_e_f@example.com", "<p>a_b_c@example.com and d_e_f@example.com</p>\n"),
		Entry("an escaped underscore is intact", `a\_b\_c@example.com`, "<p>a_b_c@example.com</p>\n"),
	)
})

const gamesTable = `<table border="0" style="max-width:600px;">
<tr>
    <th colspan="2">Friday 1/2</th>
</tr>
<tr>
    <td><table border="0"><tr><td><a href="https://example.com/p">12PM</a></td></tr><tr><td><a href="https://example.com/p">2</a></td></tr></table></td>
    <td><table border="0"><tr><td><a href="https://example.com/p">1PM</a></td></tr><tr><td><a href="https://example.com/p">0</a></td></tr></table></td>
</tr>
<tr>
    <th colspan="2">Saturday 1/3</th>
</tr>
<tr>
    <td><table border="0"><tr><td><a href="https://example.com/p">12PM</a></td></tr><tr><td><a href="https://example.com/p">1</a></td></tr></table></td>
</tr>
</table></a>`
