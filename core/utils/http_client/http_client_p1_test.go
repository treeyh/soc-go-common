package http_client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/treeyh/soc-go-common/core/config"
)

func TestHTTPClientReuseConnectionAndTLSVerify(t *testing.T) {
	// 1. 验证连接复用（同一 TCP 连接承载多次请求）
	var connCount int32
	seenAddrs := sync.Map{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, loaded := seenAddrs.LoadOrStore(r.RemoteAddr, struct{}{}); !loaded {
			atomic.AddInt32(&connCount, 1)
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	for i := 0; i < 5; i++ {
		body, status, err := Get(context.Background(), srv.URL+"/ping", nil, nil)
		require.Nil(t, err)
		assert.Equal(t, http.StatusOK, status)
		assert.Equal(t, "ok", body)
	}
	assert.Equal(t, int32(1), atomic.LoadInt32(&connCount), "HTTP keep-alive connection should be reused across requests")

	// 2. 默认应校验 HTTPS 证书（自签名测试证书应被拒绝，而非 InsecureSkipVerify: true 放行）
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("secret"))
	}))
	defer tlsSrv.Close()

	_, _, err := Get(context.Background(), tlsSrv.URL+"/secure", nil, nil)
	assert.NotNil(t, err, "default client must reject untrusted self-signed TLS certificate")
}

func TestHTTPClientQueryMergeContextCancelAndSanitize(t *testing.T) {
	// 1. 已有 query 参数的 URL 合并 querys 不应出现双 '?'
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	_, status, err := Get(context.Background(), srv.URL+"/api?a=1", map[string]string{"b": "2"}, nil)
	require.Nil(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "a=1&b=2", gotQuery)

	// 2. 上游 ctx 取消应能立即中断慢请求
	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(3 * time.Second):
			_, _ = w.Write([]byte("too late"))
		case <-r.Context().Done():
		}
	}))
	defer slowSrv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, _, err = Get(ctx, slowSrv.URL+"/slow", nil, nil)
	assert.NotNil(t, err)
	assert.Less(t, time.Since(start), time.Second)

	// 3. InitTraceConfig(nil) 不应引发后续 panic
	assert.NotPanics(t, func() {
		InitTraceConfig(nil)
	})

	// 4. 敏感 query 参数脱敏函数验证
	sanitized := sanitizeURLForLog("https://api.weixin.qq.com/cgi-bin/token?appid=wx1&secret=my_top_secret&access_token=tok123")
	assert.Contains(t, sanitized, "appid=wx1")
	assert.NotContains(t, sanitized, "my_top_secret")
	assert.NotContains(t, sanitized, "tok123")
}

func TestHTTPClientInitTraceConfigConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				InitTraceConfig(&config.TraceConfig{Namespace: "ns"})
				InitTraceConfig(nil)
			}
		}()
	}
	wg.Wait()
}
