package consts

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetCurrentEnvConcurrent(t *testing.T) {
	t.Setenv(EvnSocRunName, EnvTest)
	_env = ""
	_envOnce = sync.Once{}
	t.Cleanup(func() {
		_env = ""
		_envOnce = sync.Once{}
	})

	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			assert.Equal(t, EnvTest, GetCurrentEnv())
		}()
	}
	wg.Wait()
}
