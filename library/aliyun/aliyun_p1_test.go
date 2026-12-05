package aliyun

import (
	"context"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/treeyh/soc-go-common/core/config"
)

func TestAliYunConcurrentSendMailAndConfigAccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"RequestId":"req-123","EnvId":"env-123"}`))
	}))
	defer srv.Close()

	InitALiYunConfig(map[string]config.ALiYunConfig{
		"mail_race": {
			AccessKey:       "ak_test",
			AccessKeySecret: "sk_test",
			RegionId:        "cn-hangzhou",
		},
	})

	proxy := GetProxyByName("mail_race")
	require.NotNil(t, proxy)
	proxy.mailScheme = "http"
	proxy.mailDomain = strings.TrimPrefix(srv.URL, "http://")

	// 1. 并发调用 SendSingleMail 不得触发 alibaba-cloud-sdk-go 单例 Client 内部数据竞争
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 5; j++ {
				resp, err := proxy.SendSingleMail(
					context.Background(),
					"no-reply@example.com",
					[]string{"user@example.com"},
					false,
					"Alias",
					"Subject",
					"<p>hello</p>",
				)
				assert.Nil(t, err)
				if assert.NotNil(t, resp) {
					assert.True(t, resp.IsSuccess())
				}
			}
		}()
	}
	wg.Wait()

	// 2. 并发 InitALiYunConfig 与 GetProxyByName 不得触发 data race
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				InitALiYunConfig(map[string]config.ALiYunConfig{
					"default": {
						AccessKey:       "ak",
						AccessKeySecret: "sk",
						RegionId:        "cn-hangzhou",
					},
				})
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				_ = GetProxy()
			}
		}()
	}
	wg.Wait()
}

func TestAliYunSendMailFormParamsAndErrorWrap(t *testing.T) {
	var mu sync.Mutex
	var gotQuery string
	var gotFormTo, gotFormSubject string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		mu.Lock()
		gotQuery = r.URL.RawQuery
		gotFormTo = r.PostFormValue("ToAddress")
		gotFormSubject = r.PostFormValue("Subject")
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"RequestId":"ok"}`))
	}))
	defer srv.Close()

	InitALiYunConfig(map[string]config.ALiYunConfig{
		"mail_p2": {
			AccessKey:       "ak",
			AccessKeySecret: "sk",
			RegionId:        "cn-hangzhou",
		},
	})
	proxy := GetProxyByName("mail_p2")
	proxy.mailScheme = "http"
	proxy.mailDomain = strings.TrimPrefix(srv.URL, "http://")

	resp, appErr := proxy.SendSingleMail(context.Background(), "from@example.com", []string{"a@example.com", "b@example.com"}, false, "Alias", "Hello Subject", "<p>body</p>")
	require.Nil(t, appErr)
	require.True(t, resp.IsSuccess())
	mu.Lock()
	assert.NotContains(t, gotQuery, "Hello")
	assert.NotContains(t, gotQuery, "a%40example.com")
	assert.Equal(t, "a@example.com,b@example.com", gotFormTo)
	assert.Equal(t, "Hello Subject", gotFormSubject)
	mu.Unlock()

	// 失败时应保留底层 error 链
	proxy.mailDomain = "127.0.0.1:1"
	_, failErr := proxy.SendSingleMail(context.Background(), "from@example.com", []string{"a@example.com"}, false, "Alias", "Sub", "<p>body</p>")
	require.NotNil(t, failErr)
	assert.NotNil(t, failErr.GetError())
}

func TestAliYunSharedTransportReusesConnectionsAcrossGC(t *testing.T) {
	var connCount int32
	seenAddrs := sync.Map{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, loaded := seenAddrs.LoadOrStore(r.RemoteAddr, struct{}{}); !loaded {
			atomic.AddInt32(&connCount, 1)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"RequestId":"ok"}`))
	}))
	defer srv.Close()

	InitALiYunConfig(map[string]config.ALiYunConfig{
		"mail_gc_reuse": {
			AccessKey:       "ak",
			AccessKeySecret: "sk",
			RegionId:        "cn-hangzhou",
		},
	})
	proxy := GetProxyByName("mail_gc_reuse")
	require.NotNil(t, proxy)
	proxy.mailScheme = "http"
	proxy.mailDomain = strings.TrimPrefix(srv.URL, "http://")

	for i := 0; i < 3; i++ {
		resp, err := proxy.SendSingleMail(context.Background(), "from@example.com", []string{"to@example.com"}, false, "Alias", "Sub", "<p>body</p>")
		require.Nil(t, err)
		require.True(t, resp.IsSuccess())
		// 强制触发两次 GC 驱逐 sync.Pool 中的 sdk.Client；共享 Transport 应持续复用同一连接
		runtime.GC()
		runtime.GC()
	}
	assert.Equal(t, int32(1), atomic.LoadInt32(&connCount), "shared transport should reuse TCP connections even after GC evicts pooled sdk.Clients")
}
