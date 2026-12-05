package database

import (
	"context"
	"testing"

	"github.com/SkyAPM/go2sky"
	"github.com/SkyAPM/go2sky/reporter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	glog "gorm.io/gorm/logger"
)

func TestSkyWalkingPluginInjectBeforeSpanErrorNoPanic(t *testing.T) {
	r, err := reporter.NewLogReporter()
	require.NoError(t, err)
	defer r.Close()

	tracer, err := go2sky.NewTracer("test-db-service", go2sky.WithReporter(r))
	require.NoError(t, err)

	p := skyWalkingPlugin{
		opt: &options{
			tracer: tracer,
			url:    "127.0.0.1:3306",
		},
	}

	db := &gorm.DB{
		Config: &gorm.Config{
			Logger: glog.Discard,
		},
		Statement: &gorm.Statement{
			Context: context.Background(),
		},
	}

	// 空操作名会触发 go2sky CreateExitSpan 返回 errParameter，不应因调用 ResultCode.Error() 而 panic
	assert.NotPanics(t, func() {
		p.injectBefore(db, operationName(""))
	})
}
