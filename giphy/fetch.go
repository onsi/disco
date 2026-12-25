package giphy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

var ErrRateLimited = errors.New("the hourly search limit is used up")

// Fetcher asks a service whose key is part of the address, and never lets that address into an error.
type Fetcher struct {
	service string
	http    *http.Client
}

func NewFetcher(service string, timeout time.Duration) Fetcher {
	return Fetcher{
		service: service,
		http: &http.Client{
			Timeout: timeout,
			// Following a redirect would send the key along in the Referer header.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (f Fetcher) GetJSON(ctx context.Context, address string, into any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return fmt.Errorf("could not ask %s: %w", f.service, withoutURL(err))
	}
	response, err := f.http.Do(request)
	if err != nil {
		return fmt.Errorf("could not reach %s: %w", f.service, withoutURL(err))
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusTooManyRequests {
		return fmt.Errorf("%s: %w", f.service, ErrRateLimited)
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered with status %d", f.service, response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(into); err != nil {
		return fmt.Errorf("could not read %s's answer: %w", f.service, withoutURL(err))
	}
	return nil
}

// Go's HTTP errors quote the whole URL, and the key is in it.
func withoutURL(err error) error {
	var urlError *url.Error
	if errors.As(err, &urlError) {
		return urlError.Err
	}
	return err
}
