// Package giphy searches GIPHY for animated GIFs.
package giphy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const (
	SearchURL = "https://api.giphy.com/v1/gifs/search"
	Timeout   = 8 * time.Second

	searchLimit = 12
	// GIPHY refuses a longer query.
	maxQueryLength = 50
)

var ErrRateLimited = errors.New("GIPHY's hourly search limit is used up")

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
	key  string
	url  string
	http *http.Client
}

func NewClient(key string) *Client {
	return NewClientFor(SearchURL, key, Timeout)
}

func NewClientFor(searchURL string, key string, timeout time.Duration) *Client {
	return &Client{
		key: key,
		url: searchURL,
		http: &http.Client{
			Timeout: timeout,
			// Following a redirect would send the key along in the Referer header.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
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
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url+"?"+url.Values{
		"api_key": {c.key},
		"q":       {query},
		"rating":  {"pg"},
		"limit":   {strconv.Itoa(searchLimit)},
	}.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("could not ask GIPHY: %w", withoutURL(err))
	}
	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("could not reach GIPHY: %w", withoutURL(err))
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusTooManyRequests {
		return nil, ErrRateLimited
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GIPHY answered with status %d", response.StatusCode)
	}
	var found searchResponse
	if err := json.NewDecoder(response.Body).Decode(&found); err != nil {
		return nil, fmt.Errorf("could not read GIPHY's answer: %w", withoutURL(err))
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

// Go's HTTP errors quote the whole URL, and the key is in it.
func withoutURL(err error) error {
	var urlError *url.Error
	if errors.As(err, &urlError) {
		return urlError.Err
	}
	return err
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
