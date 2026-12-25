// Package giphy searches GIPHY for animated GIFs.
package giphy

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

const (
	SearchURL = "https://api.giphy.com/v1/gifs/search"
	Timeout   = 8 * time.Second

	// GIPHY caps searches per hour, not results, so one search asks for nearly the 50 it allows.
	searchLimit = 48
	// GIPHY refuses a longer query.
	maxQueryLength = 50
)

type ClientInt interface {
	Search(ctx context.Context, query string) ([]GIF, error)
}

type GIF struct {
	Alt string `json:"alt"`
	// Thumbnail is a small animated version for the picker, and Image the one to send.
	Thumbnail Image `json:"thumbnail"`
	Image     Image `json:"image"`
}

type Image struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type Client struct {
	key     string
	url     string
	fetcher Fetcher
}

func NewClient(key string) *Client {
	return NewClientFor(SearchURL, key, Timeout)
}

func NewClientFor(searchURL string, key string, timeout time.Duration) *Client {
	return &Client{key: key, url: searchURL, fetcher: NewFetcher("GIPHY", timeout)}
}

type rendition struct {
	URL    string `json:"url"`
	Width  string `json:"width"`
	Height string `json:"height"`
}

type searchResponse struct {
	Data []struct {
		Title   string               `json:"title"`
		AltText string               `json:"alt_text"`
		Images  map[string]rendition `json:"images"`
	} `json:"data"`
}

func (c *Client) Search(ctx context.Context, query string) ([]GIF, error) {
	if runes := []rune(query); len(runes) > maxQueryLength {
		query = string(runes[:maxQueryLength])
	}
	var found searchResponse
	if err := c.fetcher.GetJSON(ctx, c.url+"?"+url.Values{
		"api_key": {c.key},
		"q":       {query},
		"rating":  {"pg"},
		"limit":   {strconv.Itoa(searchLimit)},
	}.Encode(), &found); err != nil {
		return nil, err
	}

	gifs := []GIF{}
	for _, result := range found.Data {
		gif := GIF{
			Alt:       result.AltText,
			Thumbnail: firstOf(result.Images, "fixed_width_small", "fixed_width", "downsized"),
			// Lightest first, because the GIF travels in every email.
			Image: firstOf(result.Images, "downsized", "fixed_width", "downsized_medium", "original"),
		}
		if gif.Alt == "" {
			gif.Alt = result.Title
		}
		if gif.Image.URL == "" {
			continue
		}
		if gif.Thumbnail.URL == "" {
			gif.Thumbnail = gif.Image
		}
		gifs = append(gifs, gif)
	}
	return gifs, nil
}

func firstOf(renditions map[string]rendition, names ...string) Image {
	for _, name := range names {
		if found := renditions[name]; found.URL != "" {
			width, _ := strconv.Atoi(found.Width)
			height, _ := strconv.Atoi(found.Height)
			return Image{URL: found.URL, Width: width, Height: height}
		}
	}
	return Image{}
}
