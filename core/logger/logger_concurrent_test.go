package logger

import (
	"context"
	stderrors "errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/treeyh/soc-go-common/core/config"
	"github.com/treeyh/soc-go-common/core/consts"
	"github.com/treeyh/soc-go-common/core/errors"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func TestLoggerConcurrentAccessAndReInit(t *testing.T) {
	tmpDir := t.TempDir()
	targetName := "concurrent_reinit_target"

	cfgA := config.LogConfig{
		LogPath:          filepath.Join(tmpDir, "a.log"),
		Level:            "info",
		FileSize:         10,
		FileNum:          2,
		IsSyncConsoleOut: false,
	}
	cfgB := config.LogConfig{
		LogPath:          filepath.Join(tmpDir, "b.log"),
		Level:            "debug",
		FileSize:         10,
		FileNum:          2,
		IsSyncConsoleOut: false,
	}

	target := InitLogger(targetName, &cfgA, true)

	var wg sync.WaitGroup
	// 并发首次创建/读取不同名称的 logger，验证全局 _logger map 线程安全
	for i := 0; i < 16; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				name := fmt.Sprintf("concurrent_worker_%d_%d", i, j)
				l := LoggerByName(name)
				assert.NotNil(t, l)
			}
		}()
	}

	// 并发对同一 logger 热重载与打日志，验证 AppLogger.log 无数据竞争
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 30; i++ {
			if i%2 == 0 {
				InitLogger(targetName, &cfgA, true)
			} else {
				InitLogger(targetName, &cfgB, true)
			}
		}
	}()

	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				target.InfoCtx(context.Background(), "concurrent log message")
			}
		}()
	}

	wg.Wait()
}

func TestInitLoggerReInitBehavior(t *testing.T) {
	tmpDir := t.TempDir()
	name := "reinit_behavior_logger"
	t.Cleanup(func() {
		_lock.Lock()
		l := _logger[name]
		delete(_logger, name)
		_lock.Unlock()
		if l != nil {
			_ = l.Close()
		}
	})

	cfgA := config.LogConfig{
		LogPath:          filepath.Join(tmpDir, "first.log"),
		Level:            "debug",
		FileSize:         10,
		FileNum:          2,
		IsSyncConsoleOut: false,
	}
	cfgB := config.LogConfig{
		LogPath:          filepath.Join(tmpDir, "second.log"),
		Level:            "error",
		FileSize:         10,
		FileNum:          2,
		IsSyncConsoleOut: false,
	}

	l1 := InitLogger(name, &cfgA, false)
	// isReInit == false 不应覆盖已有 logger
	l2 := InitLogger(name, &cfgB, false)
	assert.Same(t, l1, l2)
	assert.Equal(t, zapcore.DebugLevel, l1.level)
	assert.Equal(t, cfgA.LogPath, l1.path)

	// isReInit == true 应原地更新同一个 AppLogger 实例
	l3 := InitLogger(name, &cfgB, true)
	assert.Same(t, l1, l3)
	assert.Equal(t, zapcore.ErrorLevel, l1.level)
	assert.Equal(t, cfgB.LogPath, l1.path)

	// 非法配置（nil）panic 后不应污染已有 logger
	assert.Panics(t, func() {
		InitLogger(name, nil, true)
	})
	assert.Equal(t, zapcore.ErrorLevel, l1.level)
	assert.Equal(t, cfgB.LogPath, l1.path)
	assert.NotPanics(t, func() {
		l1.Error("logger remains usable")
	})
}

func TestGetTraceFieldNonStringNoPanic(t *testing.T) {
	ctx := context.WithValue(context.Background(), consts.ContextTracerKey, int64(123456))
	assert.NotPanics(t, func() {
		f := GetTraceField(ctx)
		assert.Equal(t, _logTraceIdKey, f.Key)
		assert.Equal(t, "123456", f.String)
	})

	ctxStr := context.WithValue(context.Background(), consts.ContextTracerKey, "trace-abc")
	assert.Equal(t, "trace-abc", GetTraceField(ctxStr).String)
	assert.Equal(t, "", GetTraceField(nil).String)
}

func TestGetErrorFieldReadableAndWrappedAppError(t *testing.T) {
	// 1. 普通 error 应输出可读错误消息，而非 Go 内部结构体/指针地址
	plainErr := stderrors.New("connection refused")
	fields := GetErrorField(plainErr)
	if assert.Len(t, fields, 1) {
		assert.Equal(t, _logErrorKey, fields[0].Key)
		assert.Equal(t, "connection refused", fields[0].String)
	}

	// 2. 被 fmt.Errorf("%w", appErr) 包装的 AppError 也应提取 stack 字段
	appErr := errors.NewAppError(errors.ParamError, "userId")
	wrapped := fmt.Errorf("handler failed: %w", appErr)
	wFields := GetErrorField(wrapped)
	assert.Len(t, wFields, 2)
	assert.Equal(t, wrapped.Error(), wFields[0].String)
	assert.Equal(t, _logStackKey, wFields[1].Key)
	assert.NotEmpty(t, wFields[1].String)

	// 3. typed-nil *errors.ResultCode 不应 panic
	var typedNil *errors.ResultCode
	assert.NotPanics(t, func() {
		_ = GetErrorField(typedNil)
	})
}

func TestLoggerCtxDoesNotMutateCallerFieldsSlice(t *testing.T) {
	tmpLog := filepath.Join(t.TempDir(), "slice.log")
	l := InitLogger("slice_no_mutate", &config.LogConfig{
		LogPath:          tmpLog,
		Level:            "info",
		IsSyncConsoleOut: false,
	}, true)
	defer func() { _ = l.Close() }()

	backing := make([]zap.Field, 1, 4)
	backing[0] = zap.String("k", "v")
	sentinel := backing[:2]
	sentinel[1] = zap.String("sentinel", "keep-me")

	ctx := context.WithValue(context.Background(), consts.ContextTracerKey, "trace-999")
	l.InfoCtx(ctx, "hello", backing...)
	l.ErrorCtx2(ctx, stderrors.New("boom"), "failed", backing...)

	// 调用方切片剩余容量位置不应被 append 覆写
	assert.Equal(t, "sentinel", sentinel[1].Key)
	assert.Equal(t, "keep-me", sentinel[1].String)
}
