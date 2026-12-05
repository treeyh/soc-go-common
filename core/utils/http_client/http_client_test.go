package http_client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/treeyh/soc-go-common/core/config"
	"github.com/treeyh/soc-go-common/core/errors"
	"github.com/treeyh/soc-go-common/library/tracing"
)

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("hello-http"))
	}))
	defer srv.Close()

	result, status, err := Get(context.Background(), srv.URL, nil, nil)

	assert.Equal(t, http.StatusOK, status)
	assert.Nil(t, err)
	assert.Equal(t, "hello-http", result)
}

func TestDoSpanInitErrorNoPanic(t *testing.T) {
	tracing.InitTracing(config.TraceConfig{
		Enable: true,
		Type:   "skywalking",
	}, "test-http-client")
	defer tracing.CloseReport()

	// nil ctx 触发 go2sky CreateExitSpan 返回错误，不应在日志记录处触发 nil pointer panic
	assert.NotPanics(t, func() {
		_, _, err := Get(nil, "http://127.0.0.1:1/test", nil, nil)
		if assert.NotNil(t, err) {
			assert.Equal(t, errors.SkyWalkingSpanNotInit.Code(), err.Code())
		}
	})
}
