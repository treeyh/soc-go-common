package http_client

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/treeyh/soc-go-common/core/config"
	"github.com/treeyh/soc-go-common/library/tracing"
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
	var mu sync.Mutex
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		gotQuery = r.URL.RawQuery
		mu.Unlock()
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	_, status, err := Get(context.Background(), srv.URL+"/api?a=1", map[string]string{"b": "2"}, nil)
	require.Nil(t, err)
	assert.Equal(t, http.StatusOK, status)
	mu.Lock()
	assert.Equal(t, "a=1&b=2", gotQuery)
	mu.Unlock()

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

func TestHTTPClientSanitizeErrorUserinfoAndTracingNilCtx(t *testing.T) {
	// 1. userinfo 密码（含无 query 场景）与非法 URL 中的敏感参数均应脱敏
	noQuery := sanitizeURLForLog("https://alice:top_pwd@api.example.com/v1")
	assert.NotContains(t, noQuery, "top_pwd")
	assert.Contains(t, noQuery, "alice")

	withQuery := sanitizeURLForLog("https://alice:top_pwd@api.example.com/v1?secret=s1&ok=1")
	assert.NotContains(t, withQuery, "top_pwd")
	assert.NotContains(t, withQuery, "s1")
	assert.Contains(t, withQuery, "ok=1")

	malformed := sanitizeURLForLog("://bad url?secret=leak_me")
	assert.NotContains(t, malformed, "leak_me")

	// 2. HTTP 请求失败路径（*net/url.Error）不应泄露 secret/access_token
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, reqErr := Get(canceledCtx, "http://127.0.0.1:1/cgi-bin/token", map[string]string{
		"appid":        "wx_pub",
		"secret":       "super_secret_val",
		"access_token": "tok_secret_val",
	}, nil)
	require.NotNil(t, reqErr)
	assert.NotContains(t, reqErr.Error(), "super_secret_val")
	assert.NotContains(t, reqErr.Error(), "tok_secret_val")
	assert.NotContains(t, reqErr.Message(), "super_secret_val")
	assert.NotContains(t, reqErr.Message(), "tok_secret_val")

	// 3. 开启 SkyWalking 后：nil ctx 不应失败；出站 sw8 header peer 不得包含敏感 query
	tracing.InitTracing(config.TraceConfig{Enable: true}, "http-client-test")
	InitTraceConfig(&config.TraceConfig{Enable: true, Namespace: ""})
	t.Cleanup(func() {
		tracing.CloseReport()
		InitTraceConfig(nil)
	})

	var headerMu sync.Mutex
	var gotSW8 string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headerMu.Lock()
		gotSW8 = r.Header.Get("sw8")
		headerMu.Unlock()
		_, _ = w.Write([]byte("traced-ok"))
	}))
	defer srv.Close()

	body, status, err := Get(nil, srv.URL+"/nil-ctx", nil, nil)
	require.Nil(t, err, "nil context should not fail when SkyWalking tracer is active")
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "traced-ok", body)

	body, status, err = Get(context.Background(), srv.URL+"/api?secret=url_raw_secret", nil, nil)
	require.Nil(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "traced-ok", body)
	headerMu.Lock()
	sw8Val := gotSW8
	headerMu.Unlock()
	require.NotEmpty(t, sw8Val)
	parts := strings.Split(sw8Val, "-")
	for _, p := range parts {
		if decoded, decErr := base64.StdEncoding.DecodeString(p); decErr == nil {
			assert.NotContains(t, string(decoded), "url_raw_secret")
		}
	}
}
