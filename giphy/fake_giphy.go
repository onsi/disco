package giphy

import (
	"context"
	"sync"
)

type FakeClient struct {
	gifs    []GIF
	err     error
	queries []string
	lock    *sync.Mutex
}

func NewFakeClient() *FakeClient {
	return &FakeClient{lock: &sync.Mutex{}}
}

func (f *FakeClient) Search(ctx context.Context, query string) ([]GIF, error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.queries = append(f.queries, query)
	if f.err != nil {
		return nil, f.err
	}
	return append([]GIF{}, f.gifs...), nil
}

func (f *FakeClient) SetGIFs(gifs ...GIF) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.gifs = gifs
}

func (f *FakeClient) SetError(err error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	f.err = err
}

func (f *FakeClient) Queries() []string {
	f.lock.Lock()
	defer f.lock.Unlock()
	return append([]string{}, f.queries...)
}
