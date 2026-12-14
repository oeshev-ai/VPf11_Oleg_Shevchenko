package utils

import (
	"sync"
	"testing"
)

func TestActiveUsersConcurrent(t *testing.T) {
	active := NewActive()
	var wg sync.WaitGroup
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				active.Set(int64(n*100 + i))
			}
		}(n)
	}
	wg.Wait()
	if got := active.List(); len(got) != maxActive {
		t.Fatalf("active %v", got)
	}
}
