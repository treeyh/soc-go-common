package aliyun

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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
	var gotQuery string
	var gotFormTo, gotFormSubject string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_ = r.ParseForm()
		gotFormTo = r.PostFormValue("ToAddress")
		gotFormSubject = r.PostFormValue("Subject")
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
	assert.NotContains(t, gotQuery, "Hello")
	assert.NotContains(t, gotQuery, "a%40example.com")
	assert.Equal(t, "a@example.com,b@example.com", gotFormTo)
	assert.Equal(t, "Hello Subject", gotFormSubject)

	// 失败时应保留底层 error 链
	proxy.mailDomain = "127.0.0.1:1"
	_, failErr := proxy.SendSingleMail(context.Background(), "from@example.com", []string{"a@example.com"}, false, "Alias", "Sub", "<p>body</p>")
	require.NotNil(t, failErr)
	assert.NotNil(t, failErr.GetError())
}
