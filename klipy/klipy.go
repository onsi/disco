// Package klipy searches KLIPY for animated GIFs and still memes, in the shape the GIF picker takes.
package klipy

import (
	"context"
	"net/url"
	"strconv"
	"time"

	"github.com/onsi/disco/giphy"
)

const (
	BaseURL = "https://api.klipy.com/api/v1"
	Timeout = 8 * time.Second

	// KLIPY gives at most 50 a page, and caps requests per hour.
	pageSize = 48
	// KLIPY's levels are off, low, medium and high, and medium is the closest to GIPHY's PG.
	contentFilter = "medium"
	// Its full-size GIFs often pass 5 MB, and the GIF travels in every email.
	maxImageBytes = 3_000_000
)

// Library is one of KLIPY's collections; each search of one counts towards the hourly limit.
type Library struct {
	name     string
	path     string
	itemType string
}

var (
	GIFs  = Library{name: "KLIPY GIFs", path: "gifs", itemType: "gif"}
	Memes = Library{name: "KLIPY memes", path: "static-memes", itemType: "static_meme"}
)

type Client struct {
	url     string
	library Library
	fetcher giphy.Fetcher
}

func NewClient(key string, library Library) *Client {
	return NewClientFor(BaseURL, key, library, Timeout)
}

func NewClientFor(baseURL string, key string, library Library, timeout time.Duration) *Client {
	return &Client{
		url:     baseURL + "/" + url.PathEscape(key) + "/" + library.path + "/search",
		library: library,
		fetcher: giphy.NewFetcher(library.name, timeout),
	}
}

type rendition struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Size   int    `json:"size"`
}

// renditions holds an item's files by size (hd, md, sm, xs) and then by format.
type renditions map[string]map[string]rendition

type searchResponse struct {
	Data struct {
		Data []struct {
			Type  string     `json:"type"`
			Title string     `json:"title"`
			File  renditions `json:"file"`
		} `json:"data"`
	} `json:"data"`
}

func (c *Client) Search(ctx context.Context, query string) ([]giphy.GIF, error) {
	var found searchResponse
	if err := c.fetcher.GetJSON(ctx, c.url+"?"+url.Values{
		"q":              {query},
		"per_page":       {strconv.Itoa(pageSize)},
		"content_filter": {contentFilter},
	}.Encode(), &found); err != nil {
		return nil, err
	}

	gifs := []giphy.GIF{}
	for _, item := range found.Data.Data {
		// KLIPY can put ads among the results.
		if item.Type != c.library.itemType {
			continue
		}
		image := item.File.toSend()
		if image.URL == "" {
			continue
		}
		thumbnail := item.File.thumbnail()
		if thumbnail.URL == "" {
			thumbnail = image
		}
		gifs = append(gifs, giphy.GIF{Alt: item.Title, Thumbnail: thumbnail, Image: image})
	}
	return gifs, nil
}

// toSend leaves out WebP, which some mail programs can't show.
func (r renditions) toSend() giphy.Image {
	smallest := rendition{}
	for _, size := range []string{"hd", "md", "sm", "xs"} {
		found := r.firstOf(size, "gif", "png", "jpg")
		if found.URL == "" {
			continue
		}
		if found.Size <= maxImageBytes {
			return found.image()
		}
		if smallest.URL == "" || found.Size < smallest.Size {
			smallest = found
		}
	}
	return smallest.image()
}

func (r renditions) thumbnail() giphy.Image {
	return r.firstOf("sm", "webp", "gif", "png", "jpg").image()
}

func (r renditions) firstOf(size string, formats ...string) rendition {
	for _, format := range formats {
		if found := r[size][format]; found.URL != "" {
			return found
		}
	}
	return rendition{}
}

func (r rendition) image() giphy.Image {
	return giphy.Image{URL: r.URL, Width: r.Width, Height: r.Height}
}
