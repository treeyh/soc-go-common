package network

import (
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetIntranetIp(t *testing.T) {
	fmt.Println(GetIntranetIp())
}

func TestGetIntranetIpConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ip := GetIntranetIp()
			assert.NotEmpty(t, ip)
		}()
	}
	wg.Wait()
}
