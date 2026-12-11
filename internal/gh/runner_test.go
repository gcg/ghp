package gh

import (
	"context"
	"sync"
)

type fakeRunner struct {
	mu   sync.Mutex
	runs []fakeRunCall
	fn   func(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error)
}

type fakeRunCall struct {
	Dir  string
	Name string
	Args []string
}

func (f *fakeRunner) Run(ctx context.Context, dir, name string, args ...string) ([]byte, []byte, error) {
	f.mu.Lock()
	f.runs = append(f.runs, fakeRunCall{Dir: dir, Name: name, Args: args})
	fn := f.fn
	f.mu.Unlock()

	if fn != nil {
		return fn(ctx, dir, name, args...)
	}
	return nil, nil, nil
}
