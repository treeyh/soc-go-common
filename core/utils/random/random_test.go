package random

import (
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetTime0(t *testing.T) {
	fmt.Println(RandomString2(6))

	str := "0123456789"
	bytes := []byte(str)
	fmt.Println(RandomString(6, bytes))

}

func TestRandomStringSafetyAndUniqueness(t *testing.T) {
	// 1. 空 source 或 count <= 0 不应触发 Intn(0) panic
	assert.NotPanics(t, func() {
		assert.Equal(t, "", RandomString(6, nil))
		assert.Equal(t, "", RandomString(6, []byte{}))
		assert.Equal(t, "", RandomString(0, []byte("abc")))
		assert.Equal(t, "", RandomString(-1, []byte("abc")))
		assert.Equal(t, "", RandomString2(0))
		assert.Equal(t, "", RandomString2(-5))
	})

	// 2. 高频并发调用不应因同一纳秒种子产生碰撞
	const workers = 16
	const perWorker = 50
	results := make(chan string, workers*perWorker)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < perWorker; j++ {
				s := RandomString2(16)
				assert.Len(t, s, 16)
				results <- s
			}
		}()
	}
	wg.Wait()
	close(results)

	seen := make(map[string]struct{}, workers*perWorker)
	for s := range results {
		seen[s] = struct{}{}
	}
	assert.Equal(t, workers*perWorker, len(seen), "16-char random strings should not collide under concurrent calls")
}
