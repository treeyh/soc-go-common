package tracing

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/treeyh/soc-go-common/core/config"
)

func TestCloseReportIdempotentAndConcurrentSafe(t *testing.T) {
	// 使用 gRPC reporter（指向本地未监听端口，NewGRPCReporter 异步建连不阻塞），其 Close() 会 close(sendCh)
	InitTracing(config.TraceConfig{
		Enable: true,
		Type:   "skywalking",
		Server: "127.0.0.1:11800",
	}, "test-tracing-app")

	assert.NotNil(t, GetTracer())
	assert.NotNil(t, GetReporter())

	// 1. 重复调用 CloseReport 必须幂等，不得触发 close of closed channel panic
	assert.NotPanics(t, func() {
		CloseReport()
		CloseReport()
	})
	assert.Nil(t, GetTracer())
	assert.Nil(t, GetReporter())

	// 2. 并发 InitTracing / GetTracer / CloseReport 不应出现 data race 或 panic
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(3)
		go func() {
			defer wg.Done()
			InitTracing(config.TraceConfig{
				Enable: true,
				Type:   "skywalking",
			}, "test-tracing-concurrent")
		}()
		go func() {
			defer wg.Done()
			_ = GetTracer()
			_ = GetReporter()
		}()
		go func() {
			defer wg.Done()
			assert.NotPanics(t, func() {
				CloseReport()
			})
		}()
	}
	wg.Wait()
	CloseReport()
}
