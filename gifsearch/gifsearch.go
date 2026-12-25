// Package gifsearch searches several GIF services as if they were one.
package gifsearch

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"

	"github.com/onsi/disco/giphy"
	"github.com/onsi/disco/klipy"
	"github.com/onsi/say"
)

const maxResults = 96

// New searches the services that have a key, and is nil when none does.
func New(log io.Writer, giphyKey string, klipyKey string) giphy.ClientInt {
	sources := []giphy.ClientInt{}
	if giphyKey != "" {
		sources = append(sources, giphy.NewClient(giphyKey))
	}
	if klipyKey != "" {
		sources = append(sources, Combine(log, klipy.NewClient(klipyKey, klipy.GIFs), klipy.NewClient(klipyKey, klipy.Memes)))
	}
	if len(sources) == 0 {
		return nil
	}
	return Combine(log, sources...)
}

type combined struct {
	log     io.Writer
	sources []giphy.ClientInt
}

// Combine takes turns between its sources' results, and only fails when every source does.
func Combine(log io.Writer, sources ...giphy.ClientInt) giphy.ClientInt {
	return &combined{log: log, sources: sources}
}

func (c *combined) Search(ctx context.Context, query string) ([]giphy.GIF, error) {
	results := make([][]giphy.GIF, len(c.sources))
	errs := make([]error, len(c.sources))
	wg := sync.WaitGroup{}
	for i, source := range c.sources {
		wg.Go(func() { results[i], errs[i] = source.Search(ctx, query) })
	}
	wg.Wait()

	if err := allFailed(errs); err != nil {
		return nil, err
	}
	for _, err := range errs {
		if err != nil {
			say.Fplni(c.log, 0, "{{yellow}}GIF search went on without a source: %s{{/}}", err)
		}
	}
	return interleave(results), nil
}

// allFailed is a rate limit only when every source is at its limit, because otherwise trying again soon can work.
func allFailed(errs []error) error {
	limited := true
	messages := []string{}
	for _, err := range errs {
		if err == nil {
			return nil
		}
		limited = limited && errors.Is(err, giphy.ErrRateLimited)
		messages = append(messages, err.Error())
	}
	if limited {
		return errors.Join(errs...)
	}
	return errors.New(strings.Join(messages, "; "))
}

func interleave(results [][]giphy.GIF) []giphy.GIF {
	longest := 0
	for _, gifs := range results {
		longest = max(longest, len(gifs))
	}
	mixed := []giphy.GIF{}
	seen := map[string]bool{}
	for i := range longest {
		for _, gifs := range results {
			if i >= len(gifs) || seen[gifs[i].Image.URL] {
				continue
			}
			seen[gifs[i].Image.URL] = true
			mixed = append(mixed, gifs[i])
			if len(mixed) == maxResults {
				return mixed
			}
		}
	}
	return mixed
}
