package klipy_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/ghttp"

	"github.com/onsi/disco/giphy"
	. "github.com/onsi/disco/klipy"
)

var _ = Describe("Client", func() {
	const key = "s3cret/key"

	var server *ghttp.Server
	var client *Client

	file := func(name string, format string, size int) string {
		return fmt.Sprintf(`"%s": {"url": "https://klipy.example.com/%s.%s", "width": 480, "height": 270, "size": %d}`, format, name, format, size)
	}
	size := func(name string, files ...string) string {
		return `"` + name + `": {` + strings.Join(files, ",") + `}`
	}
	item := func(itemType string, sizes ...string) string {
		return `{"type": "` + itemType + `", "title": "a turkey", "file": {` + strings.Join(sizes, ",") + `}}`
	}
	image := func(name string) giphy.Image {
		return giphy.Image{URL: "https://klipy.example.com/" + name, Width: 480, Height: 270}
	}
	search := func(items ...string) []giphy.GIF {
		GinkgoHelper()
		server.AppendHandlers(ghttp.RespondWith(http.StatusOK, `{"result": true, "data": {"data": [`+strings.Join(items, ",")+`]}}`))
		gifs, err := client.Search(GinkgoT().Context(), "turkey")
		Ω(err).ShouldNot(HaveOccurred())
		return gifs
	}
	expectNoKey := func(err error) {
		GinkgoHelper()
		Ω(err).Should(HaveOccurred())
		for _, spelling := range []string{key, url.PathEscape(key), url.QueryEscape(key), "s3cret"} {
			Ω(err.Error()).ShouldNot(ContainSubstring(spelling))
		}
	}

	BeforeEach(func() {
		server = ghttp.NewServer()
		DeferCleanup(server.Close)
		client = NewClientFor(server.URL()+"/v1", key, GIFs, Timeout)
	})

	DescribeTable("asks a library for plenty of family-friendly results at once", func(library Library, path string) {
		client = NewClientFor(server.URL()+"/v1", key, library, Timeout)
		server.AppendHandlers(ghttp.CombineHandlers(
			func(_ http.ResponseWriter, request *http.Request) {
				Ω(request.URL.EscapedPath()).Should(Equal("/v1/s3cret%2Fkey/" + path + "/search"))
			},
			ghttp.VerifyForm(url.Values{"q": {"turkey & pie"}, "per_page": {"48"}, "content_filter": {"medium"}}),
			ghttp.RespondWith(http.StatusOK, `{"result": true, "data": {"data": []}}`),
		))
		Ω(client.Search(GinkgoT().Context(), "turkey & pie")).Should(And(BeEmpty(), Not(BeNil())))
	},
		Entry("GIFs", GIFs, "gifs"),
		Entry("memes", Memes, "static-memes"),
	)

	It("sends the full-size GIF, never WebP, and shows a small WebP in the picker", func() {
		Ω(search(item("gif",
			size("hd", file("hd", "webp", 10), file("hd", "jpg", 10), file("hd", "gif", 3_000_000)),
			size("sm", file("sm", "webp", 10), file("sm", "gif", 10)),
		))).Should(Equal([]giphy.GIF{{Alt: "a turkey", Thumbnail: image("sm.webp"), Image: image("hd.gif")}}))
	})

	It("sends a smaller size when the GIF is too heavy for an email, and the lightest when they all are", func() {
		Ω(search(item("gif",
			size("hd", file("hd", "gif", 3_000_001)),
			size("md", file("md", "gif", 2_000_000)),
			size("sm", file("sm", "gif", 10)),
		))).Should(HaveExactElements(HaveField("Image", image("md.gif"))))
		Ω(search(item("gif",
			size("hd", file("hd", "gif", 5_000_000)),
			size("md", file("md", "gif", 4_000_000)),
			size("sm", file("sm", "gif", 4_500_000)),
		))).Should(HaveExactElements(HaveField("Image", image("md.gif"))))
	})

	It("sends a meme as a still picture", func() {
		client = NewClientFor(server.URL(), key, Memes, Timeout)
		Ω(search(item("static_meme", size("hd", file("hd", "webp", 10), file("hd", "png", 10))))).Should(Equal([]giphy.GIF{
			{Alt: "a turkey", Thumbnail: image("hd.png"), Image: image("hd.png")},
		}))
	})

	It("drops ads, and results with nothing an email can show", func() {
		Ω(search(
			`{"type": "ad", "content": "<p>Buy</p>", "width": 300, "height": 250}`,
			item("ad", size("hd", file("ad", "gif", 10))),
			item("gif", size("hd", file("hd", "webp", 10))),
			item("gif", size("hd", file("hd", "gif", 10))),
		)).Should(HaveExactElements(HaveField("Image", image("hd.gif"))))
	})

	It("says when the hourly limit is used up", func() {
		server.AppendHandlers(ghttp.RespondWith(http.StatusTooManyRequests, `{}`))
		_, err := client.Search(GinkgoT().Context(), "turkey")
		Ω(err).Should(MatchError(giphy.ErrRateLimited))
		expectNoKey(err)
	})

	Describe("failing without giving the key away", func() {
		It("when KLIPY refuses the request, even if it echoes the key", func() {
			server.AppendHandlers(ghttp.RespondWith(http.StatusForbidden, "bad key: "+key))
			_, err := client.Search(GinkgoT().Context(), "turkey")
			expectNoKey(err)
			Ω(err).Should(MatchError(ContainSubstring("KLIPY GIFs answered with status 403")))
		})

		It("when the answer can't be read", func() {
			server.AppendHandlers(ghttp.RespondWith(http.StatusOK, key))
			_, err := client.Search(GinkgoT().Context(), "turkey")
			expectNoKey(err)
		})

		It("when KLIPY can't be reached", func() {
			server.Close()
			_, err := client.Search(GinkgoT().Context(), "turkey")
			expectNoKey(err)
			Ω(err).Should(MatchError(ContainSubstring("could not reach KLIPY")))
		})

		It("when KLIPY takes too long", func() {
			release := make(chan struct{})
			DeferCleanup(func() { close(release) })
			server.AppendHandlers(func(http.ResponseWriter, *http.Request) { <-release })
			client = NewClientFor(server.URL(), key, GIFs, 20*time.Millisecond)
			_, err := client.Search(GinkgoT().Context(), "turkey")
			expectNoKey(err)
			Ω(err).Should(MatchError(ContainSubstring("Timeout")))
		})

		It("when it's sent somewhere else, which it doesn't follow", func() {
			elsewhere := ghttp.NewServer()
			DeferCleanup(elsewhere.Close)
			server.AppendHandlers(ghttp.RespondWith(http.StatusFound, "", http.Header{"Location": {elsewhere.URL()}}))
			_, err := client.Search(GinkgoT().Context(), "turkey")
			expectNoKey(err)
			Ω(elsewhere.ReceivedRequests()).Should(BeEmpty())
		})

		It("when its own address is broken", func() {
			_, err := NewClientFor("http://bad host", key, GIFs, Timeout).Search(GinkgoT().Context(), "turkey")
			expectNoKey(err)
		})

		It("when the key would break the address", func() {
			server.AppendHandlers(ghttp.RespondWith(http.StatusForbidden, ""))
			_, err := NewClientFor(server.URL(), "%zz s3cret", GIFs, Timeout).Search(GinkgoT().Context(), "turkey")
			expectNoKey(err)
			Ω(server.ReceivedRequests()).Should(HaveLen(1))
		})
	})
})
