package gifsearch_test

import (
	"errors"
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gbytes"

	. "github.com/onsi/disco/gifsearch"
	"github.com/onsi/disco/giphy"
)

var _ = Describe("Searching several services at once", func() {
	var first, second *giphy.FakeClient
	var log *gbytes.Buffer
	var search giphy.ClientInt

	gif := func(name string) giphy.GIF {
		return giphy.GIF{Alt: name, Image: giphy.Image{URL: "https://media.example.com/" + name}}
	}
	gifs := func(prefix string, count int) []giphy.GIF {
		out := []giphy.GIF{}
		for n := range count {
			out = append(out, gif(fmt.Sprintf("%s%d", prefix, n+1)))
		}
		return out
	}
	names := func(found []giphy.GIF) []string {
		out := []string{}
		for _, gif := range found {
			out = append(out, gif.Alt)
		}
		return out
	}

	BeforeEach(func() {
		first, second = giphy.NewFakeClient(), giphy.NewFakeClient()
		log = gbytes.NewBuffer()
		search = Combine(log, first, second)
	})

	It("takes turns between the services, then finishes the longer list", func() {
		first.SetGIFs(gifs("a", 2)...)
		second.SetGIFs(gifs("b", 4)...)
		found, err := search.Search(GinkgoT().Context(), "turkey")
		Ω(err).ShouldNot(HaveOccurred())
		Ω(names(found)).Should(Equal([]string{"a1", "b1", "a2", "b2", "b3", "b4"}))
		Ω(first.Queries()).Should(Equal([]string{"turkey"}))
		Ω(second.Queries()).Should(Equal([]string{"turkey"}))
		Ω(log.Contents()).Should(BeEmpty())
	})

	It("spreads a combination inside another one evenly", func() {
		third := giphy.NewFakeClient()
		first.SetGIFs(gifs("a", 4)...)
		second.SetGIFs(gifs("b", 3)...)
		third.SetGIFs(gifs("c", 1)...)
		found, err := Combine(log, first, Combine(log, second, third)).Search(GinkgoT().Context(), "turkey")
		Ω(err).ShouldNot(HaveOccurred())
		Ω(names(found)).Should(Equal([]string{"a1", "b1", "a2", "c1", "a3", "b2", "a4", "b3"}))
	})

	It("drops a GIF it already has, and stops at 96", func() {
		first.SetGIFs(append([]giphy.GIF{gif("b1")}, gifs("a", 60)...)...)
		second.SetGIFs(gifs("b", 60)...)
		found, err := search.Search(GinkgoT().Context(), "turkey")
		Ω(err).ShouldNot(HaveOccurred())
		Ω(found).Should(HaveLen(96))
		Ω(names(found)[:4]).Should(Equal([]string{"b1", "a1", "b2", "a2"}))
	})

	It("finds nothing without failing", func() {
		Ω(search.Search(GinkgoT().Context(), "zzz")).Should(And(BeEmpty(), Not(BeNil())))
	})

	DescribeTable("carrying on with one service when the other fails, and logging why", func(err error, logged string) {
		first.SetError(err)
		second.SetGIFs(gifs("b", 2)...)
		found, searchErr := search.Search(GinkgoT().Context(), "turkey")
		Ω(searchErr).ShouldNot(HaveOccurred())
		Ω(names(found)).Should(Equal([]string{"b1", "b2"}))
		Ω(log).Should(gbytes.Say(logged))
	},
		Entry("at its hourly limit", giphy.ErrRateLimited, "hourly search limit"),
		Entry("broken", errors.New("boom"), "boom"),
	)

	It("blames the hourly limit only when every service is at its limit", func() {
		first.SetError(giphy.ErrRateLimited)
		second.SetError(giphy.ErrRateLimited)
		_, err := search.Search(GinkgoT().Context(), "turkey")
		Ω(err).Should(MatchError(giphy.ErrRateLimited))

		second.SetError(errors.New("boom"))
		_, err = search.Search(GinkgoT().Context(), "turkey")
		Ω(err).Should(And(MatchError(ContainSubstring("boom")), Not(MatchError(giphy.ErrRateLimited))))
	})

	It("works with either key, and is off with neither", func() {
		Ω(New(log, "", "")).Should(BeNil())
		Ω(New(log, "giphy", "")).ShouldNot(BeNil())
		Ω(New(log, "", "klipy")).ShouldNot(BeNil())
		Ω(New(log, "giphy", "klipy")).ShouldNot(BeNil())
	})
})
