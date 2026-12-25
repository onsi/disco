package giphy_test

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/ghttp"

	. "github.com/onsi/disco/giphy"
)

var _ = Describe("Client", func() {
	const key = "s3cret key"

	var server *ghttp.Server
	var client *Client

	search := func(images string) []GIF {
		GinkgoHelper()
		server.AppendHandlers(ghttp.RespondWith(http.StatusOK, `{"data": [{"title": "Turkey GIF", "alt_text": "a turkey", "images": {`+images+`}}]}`))
		gifs, err := client.Search(GinkgoT().Context(), "turkey")
		Ω(err).ShouldNot(HaveOccurred())
		return gifs
	}
	rendition := func(name string) string {
		return `"` + name + `": {"url": "https://giphy.example.com/` + name + `.gif?cid=1&ct=g", "width": "480", "height": "270", "size": "1234"}`
	}
	image := func(name string) Image {
		return Image{URL: "https://giphy.example.com/" + name + ".gif?cid=1&ct=g", Width: 480, Height: 270}
	}
	expectNoKey := func(err error) {
		GinkgoHelper()
		Ω(err).Should(HaveOccurred())
		for _, spelling := range []string{key, url.QueryEscape(key), url.PathEscape(key), "api_key", "s3cret"} {
			Ω(err.Error()).ShouldNot(ContainSubstring(spelling))
		}
	}

	BeforeEach(func() {
		server = ghttp.NewServer()
		DeferCleanup(server.Close)
		client = NewClientFor(server.URL()+"/search", key, Timeout)
	})

	It("asks for plenty of PG results at once", func() {
		server.AppendHandlers(ghttp.CombineHandlers(
			ghttp.VerifyRequest(http.MethodGet, "/search"),
			ghttp.VerifyForm(url.Values{"api_key": {key}, "q": {"turkey & pie"}, "rating": {"pg"}, "limit": {"48"}}),
			ghttp.RespondWith(http.StatusOK, `{"data": []}`),
		))
		Ω(client.Search(GinkgoT().Context(), "turkey & pie")).Should(And(BeEmpty(), Not(BeNil())))
	})

	It("cuts a query that GIPHY would refuse", func() {
		server.AppendHandlers(ghttp.CombineHandlers(
			ghttp.VerifyForm(url.Values{"q": {strings.Repeat("é", 50)}}),
			ghttp.RespondWith(http.StatusOK, `{"data": []}`),
		))
		_, err := client.Search(GinkgoT().Context(), strings.Repeat("é", 51))
		Ω(err).ShouldNot(HaveOccurred())
	})

	It("picks a small thumbnail and the downsized GIF", func() {
		Ω(search(rendition("original") + "," + rendition("fixed_width_small") + "," + rendition("downsized"))).Should(Equal([]GIF{
			{Alt: "a turkey", Thumbnail: image("fixed_width_small"), Image: image("downsized")},
		}))
	})

	It("falls back to other renditions, and drops a result with none it can use", func() {
		Ω(search(rendition("original") + "," + rendition("fixed_width"))).Should(Equal([]GIF{
			{Alt: "a turkey", Thumbnail: image("fixed_width"), Image: image("fixed_width")},
		}))
		Ω(search(rendition("original") + `, "downsized": {"url": ""}`)).Should(Equal([]GIF{
			{Alt: "a turkey", Thumbnail: image("original"), Image: image("original")},
		}))
		Ω(search(`"looping": {"mp4": "https://giphy.example.com/x.mp4"}`)).Should(BeEmpty())
	})

	It("describes a GIF by its title when it has no alt text", func() {
		server.AppendHandlers(ghttp.RespondWith(http.StatusOK, `{"data": [{"title": "Turkey GIF", "images": {`+rendition("downsized")+`}}]}`))
		Ω(client.Search(GinkgoT().Context(), "turkey")).Should(HaveExactElements(HaveField("Alt", "Turkey GIF")))
	})

	It("says when the hourly limit is used up", func() {
		server.AppendHandlers(ghttp.RespondWith(http.StatusTooManyRequests, `{"message": "API rate limit exceeded"}`))
		_, err := client.Search(GinkgoT().Context(), "turkey")
		Ω(err).Should(MatchError(ErrRateLimited))
	})

	Describe("failing without giving the key away", func() {
		It("when GIPHY refuses the request, even if it echoes the key", func() {
			server.AppendHandlers(ghttp.RespondWith(http.StatusForbidden, "bad key: "+key))
			_, err := client.Search(GinkgoT().Context(), "turkey")
			expectNoKey(err)
			Ω(err).Should(MatchError(ContainSubstring("403")))
		})

		It("when the answer can't be read", func() {
			server.AppendHandlers(ghttp.RespondWith(http.StatusOK, key))
			_, err := client.Search(GinkgoT().Context(), "turkey")
			expectNoKey(err)
		})

		It("when GIPHY can't be reached", func() {
			server.Close()
			_, err := client.Search(GinkgoT().Context(), "turkey")
			expectNoKey(err)
			Ω(err).Should(MatchError(ContainSubstring("could not reach GIPHY")))
		})

		It("when GIPHY takes too long", func() {
			release := make(chan struct{})
			DeferCleanup(func() { close(release) })
			server.AppendHandlers(func(http.ResponseWriter, *http.Request) { <-release })
			client = NewClientFor(server.URL(), key, 20*time.Millisecond)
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
			_, err := NewClientFor("http://bad host", key, Timeout).Search(GinkgoT().Context(), "turkey")
			expectNoKey(err)
		})
	})
})
