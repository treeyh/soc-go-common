package logger

import (
	"context"
	stderrors "errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/treeyh/soc-go-common/core/config"
	"github.com/treeyh/soc-go-common/core/consts"
	"github.com/treeyh/soc-go-common/core/errors"
	"github.com/treeyh/soc-go-common/core/utils/strs"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
)

var (
	_lock           sync.RWMutex
	_logger         = map[string]*AppLogger{}
	_logTagKey      = "tag"
	_logDefaultName = "default"
	_logTraceIdKey  = "traceId"
	_logErrorKey    = "error"
	_logStackKey    = "stack"
)

var _defaultLogConfig = config.LogConfig{
	LogPath:          "",
	Level:            "info",
	FileSize:         0,
	FileNum:          0,
	IsSyncConsoleOut: true,
}

var levelMap = map[string]zapcore.Level{
	"debug":  zapcore.DebugLevel,
	"info":   zapcore.InfoLevel,
	"warn":   zapcore.WarnLevel,
	"error":  zapcore.ErrorLevel,
	"dpanic": zapcore.DPanicLevel,
	"panic":  zapcore.PanicLevel,
	"fatal":  zapcore.FatalLevel,
}

type AppLogger struct {
	logConfig *config.LogConfig

	log              atomic.Pointer[zap.Logger]
	closer           io.Closer
	name             string
	path             string
	level            zapcore.Level
	isSyncConsoleOut bool
}

func (s *AppLogger) getZapLogger() *zap.Logger {
	return s.log.Load()
}

// Sync 刷新当前底层 zap.Logger 缓冲
func (s *AppLogger) Sync() error {
	if l := s.log.Load(); l != nil {
		return l.Sync()
	}
	return nil
}

// Close 刷新日志并关闭关联的日志文件句柄（如 lumberjack）
func (s *AppLogger) Close() error {
	_ = s.Sync()
	_lock.Lock()
	c := s.closer
	s.closer = nil
	_lock.Unlock()
	if c != nil {
		return c.Close()
	}
	return nil
}

func isNilInterfaceValue(v interface{}) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Ptr, reflect.Interface, reflect.Slice, reflect.Map, reflect.Func, reflect.Chan:
		return rv.IsNil()
	}
	return false
}

type closableWriteSyncer struct {
	mu     sync.Mutex
	closed bool
	lj     *lumberjack.Logger
}

func (c *closableWriteSyncer) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return len(p), nil
	}
	return c.lj.Write(p)
}

func (c *closableWriteSyncer) Sync() error {
	return nil
}

func (c *closableWriteSyncer) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	err := c.lj.Close()
	c.mu.Unlock()
	return err
}

func obj2String(msg interface{}) string {
	if msg == nil {
		return ""
	}
	if s, ok := msg.(string); ok {
		return s
	}
	if isNilInterfaceValue(msg) {
		return ""
	}
	switch v := msg.(type) {
	case error:
		return v.Error()
	case fmt.Stringer:
		return v.String()
	default:
		return strs.Object2String(msg)
	}
}

func GetTraceField(ctx context.Context) zap.Field {
	if ctx == nil {
		return zap.String(_logTraceIdKey, "")
	}
	val := ctx.Value(consts.ContextTracerKey)
	if val == nil {
		return zap.String(_logTraceIdKey, "")
	}
	if str, ok := val.(string); ok {
		return zap.String(_logTraceIdKey, str)
	}
	return zap.String(_logTraceIdKey, fmt.Sprint(val))
}

func GetErrorField(err error) []zap.Field {
	fs := make([]zap.Field, 0, 2)
	if isNilInterfaceValue(err) {
		return fs
	}
	fs = append(fs, zap.String(_logErrorKey, err.Error()))
	var appErr errors.AppError
	if stderrors.As(err, &appErr) && !isNilInterfaceValue(appErr) && appErr.GetError() != nil {
		fs = append(fs, zap.String(_logStackKey, fmt.Sprintf("%+v", appErr.GetError())))
	}
	return fs
}

func appendFields(fields []zap.Field, extra ...zap.Field) []zap.Field {
	return append(fields[:len(fields):len(fields)], extra...)
}

//func (s *AppLogger) addTagField(fields []zap.Field) []zap.Field {
//	for _, field := range fields {
//		if field.Key == _logTagKey {
//			return fields
//		}
//	}
//	return append(fields, zap.String(_logTagKey, s.name))
//}

func (s *AppLogger) Printf(ctx context.Context, msg string, fields ...interface{}) {
	s.getZapLogger().Info(msg, zap.Any("zapAny", fields), GetTraceField(ctx))
}

func (s *AppLogger) Info(msg interface{}, fields ...zap.Field) {
	s.getZapLogger().Info(obj2String(msg), fields...)
}

func (s *AppLogger) InfoCtx(ctx context.Context, msg interface{}, fields ...zap.Field) {
	s.getZapLogger().Info(obj2String(msg), appendFields(fields, GetTraceField(ctx))...)
}

func (s *AppLogger) Infof(fmtstr string, args ...interface{}) {
	msg := fmt.Sprintf(fmtstr, args...)
	s.getZapLogger().Info(msg)
}

func (s *AppLogger) Error(msg interface{}, fields ...zap.Field) {
	s.getZapLogger().Error(obj2String(msg), fields...)
}

func (s *AppLogger) ErrorCtx(ctx context.Context, msg interface{}, fields ...zap.Field) {
	s.getZapLogger().Error(obj2String(msg), appendFields(fields, GetTraceField(ctx))...)
}

func (s *AppLogger) Error2(err error, msg interface{}, fields ...zap.Field) {
	s.getZapLogger().Error(obj2String(msg), appendFields(fields, GetErrorField(err)...)...)
}

func (s *AppLogger) ErrorCtx2(ctx context.Context, err error, msg interface{}, fields ...zap.Field) {
	extra := append(GetErrorField(err), GetTraceField(ctx))
	s.getZapLogger().Error(obj2String(msg), appendFields(fields, extra...)...)
}

func (s *AppLogger) Errorf(fmtstr string, args ...interface{}) {
	msg := fmt.Sprintf(fmtstr, args...)
	s.getZapLogger().Error(msg)
}

func (s *AppLogger) Debug(msg interface{}, fields ...zap.Field) {
	s.getZapLogger().Debug(obj2String(msg), fields...)
}

func (s *AppLogger) DebugCtx(ctx context.Context, msg interface{}, fields ...zap.Field) {
	s.getZapLogger().Debug(obj2String(msg), appendFields(fields, GetTraceField(ctx))...)
}

func (s *AppLogger) Debugf(fmtstr string, args ...interface{}) {
	msg := fmt.Sprintf(fmtstr, args...)
	s.getZapLogger().Debug(msg)
}

func (s *AppLogger) Warn(msg interface{}, fields ...zap.Field) {
	s.getZapLogger().Warn(obj2String(msg), fields...)
}

func (s *AppLogger) WarnCtx(ctx context.Context, msg interface{}, fields ...zap.Field) {
	s.getZapLogger().Warn(obj2String(msg), appendFields(fields, GetTraceField(ctx))...)
}

func (s *AppLogger) Warnf(fmtstr string, args ...interface{}) {
	msg := fmt.Sprintf(fmtstr, args...)
	s.getZapLogger().Warn(msg)
}

func (s *AppLogger) DPanic(msg interface{}, fields ...zap.Field) {
	s.getZapLogger().DPanic(obj2String(msg), fields...)
}

func (s *AppLogger) DPanicCtx(ctx context.Context, msg interface{}, fields ...zap.Field) {
	s.getZapLogger().DPanic(obj2String(msg), appendFields(fields, GetTraceField(ctx))...)
}

func (s *AppLogger) DPanicf(fmtstr string, args ...interface{}) {
	msg := fmt.Sprintf(fmtstr, args...)
	s.getZapLogger().DPanic(msg)
}

func (s *AppLogger) Panic(msg interface{}, fields ...zap.Field) {
	s.getZapLogger().Panic(obj2String(msg), fields...)
}

func (s *AppLogger) PanicCtx(ctx context.Context, msg interface{}, fields ...zap.Field) {
	s.getZapLogger().Panic(obj2String(msg), appendFields(fields, GetTraceField(ctx))...)
}

func (s *AppLogger) Panicf(fmtstr string, args ...interface{}) {
	msg := fmt.Sprintf(fmtstr, args...)
	s.getZapLogger().Panic(msg)
}

func (s *AppLogger) Fatal(msg interface{}, fields ...zap.Field) {
	s.getZapLogger().Fatal(obj2String(msg), fields...)
}

func (s *AppLogger) FatalCtx(ctx context.Context, msg interface{}, fields ...zap.Field) {
	s.getZapLogger().Fatal(obj2String(msg), appendFields(fields, GetTraceField(ctx))...)
}

func (s *AppLogger) Fatalf(fmtstr string, args ...interface{}) {
	msg := fmt.Sprintf(fmtstr, args...)
	s.getZapLogger().Fatal(msg)
}

func getLoggerLevel(lvl string) zapcore.Level {
	if level, ok := levelMap[strings.ToLower(lvl)]; ok {
		return level
	}
	return zapcore.InfoLevel
}

// GetDefaultLogger 获得默认Logger对象
func Logger() *AppLogger {
	return LoggerByName(_logDefaultName)
}

func LoggerByName(name string) *AppLogger {
	_lock.RLock()
	if logger, ok := _logger[name]; ok {
		_lock.RUnlock()
		return logger
	}
	_lock.RUnlock()
	return InitLogger(name, &_defaultLogConfig, false)
}

// InitLogger 初始化Logger对象
func InitLogger(name string, logConfig *config.LogConfig, isReInit bool) *AppLogger {
	if !isReInit {
		_lock.RLock()
		if existing, ok := _logger[name]; ok {
			_lock.RUnlock()
			return existing
		}
		_lock.RUnlock()
	}

	cfgCopy, zapLogger, closer, level := buildZapLogger(name, logConfig)

	var (
		res       *AppLogger
		oldZap    *zap.Logger
		oldCloser io.Closer
		unused    io.Closer
	)

	_lock.Lock()
	if existing, ok := _logger[name]; ok {
		if !isReInit {
			res = existing
			unused = closer
		} else {
			oldZap = existing.log.Swap(zapLogger)
			oldCloser = existing.closer
			existing.closer = closer
			existing.logConfig = cfgCopy
			existing.path = cfgCopy.LogPath
			existing.level = level
			existing.isSyncConsoleOut = cfgCopy.IsSyncConsoleOut
			res = existing
		}
	} else {
		appLogger := &AppLogger{
			name:             name,
			logConfig:        cfgCopy,
			closer:           closer,
			path:             cfgCopy.LogPath,
			level:            level,
			isSyncConsoleOut: cfgCopy.IsSyncConsoleOut,
		}
		appLogger.log.Store(zapLogger)
		_logger[name] = appLogger
		res = appLogger
	}
	_lock.Unlock()

	if unused != nil {
		_ = unused.Close()
	}
	if oldZap != nil {
		_ = oldZap.Sync()
	}
	if oldCloser != nil {
		_ = oldCloser.Close()
	}
	return res
}

func buildZapLogger(name string, logConfig *config.LogConfig) (*config.LogConfig, *zap.Logger, io.Closer, zapcore.Level) {
	if logConfig == nil {
		panic(name + " log config not exist!")
	}
	cfgCopy := *logConfig

	level := getLoggerLevel(cfgCopy.Level)
	encoder := zap.NewProductionEncoderConfig()
	encoder.EncodeTime = zapcore.ISO8601TimeEncoder
	encoder.EncodeCaller = zapcore.FullCallerEncoder

	var core zapcore.Core

	var fileWriter zapcore.WriteSyncer
	var fileCloser io.Closer
	fileType := false
	if "" != cfgCopy.LogPath {
		lj := &lumberjack.Logger{
			Filename:   cfgCopy.LogPath,                // ⽇志⽂件路径
			MaxSize:    getFileSizeByConfig(&cfgCopy),  // megabytes
			MaxBackups: getFileNumByConfig(&cfgCopy),   //最多保留20个备份
			LocalTime:  true,
			Compress:   true, // 是否压缩 disabled by default
		}
		cw := &closableWriteSyncer{lj: lj}
		fileWriter = cw
		fileCloser = cw
		fileType = true
	}

	var consoleOut zapcore.WriteSyncer
	consoleType := false

	if cfgCopy.IsSyncConsoleOut == true {
		// High-priority output should also go to standard error, and low-priority
		// output should also go to standard out.
		consoleOut = zapcore.Lock(os.Stdout)
		consoleType = true
	}

	if consoleType && fileType {
		core = zapcore.NewCore(zapcore.NewJSONEncoder(encoder),
			zapcore.NewMultiWriteSyncer(consoleOut, fileWriter),
			zap.NewAtomicLevelAt(level))
	} else if consoleType {
		core = zapcore.NewCore(zapcore.NewJSONEncoder(encoder),
			zapcore.NewMultiWriteSyncer(consoleOut),
			zap.NewAtomicLevelAt(level))
	} else if fileType {
		core = zapcore.NewCore(zapcore.NewJSONEncoder(encoder),
			zapcore.NewMultiWriteSyncer(fileWriter),
			zap.NewAtomicLevelAt(level))
	} else {
		panic(name + " log config not exist!")
	}

	// 设置初始化字段
	filed := zap.Fields(zap.String(_logTagKey, name))
	logger := zap.New(core, zap.AddCaller(), zap.AddCallerSkip(1), filed)

	return &cfgCopy, logger, fileCloser, level
}

func getFileSizeByConfig(logConfig *config.LogConfig) int {
	if logConfig.FileSize < 1 {
		return 1024
	}

	i, _ := strconv.Atoi(strconv.FormatInt(logConfig.FileSize, 10))
	return i
}

func getFileNumByConfig(logConfig *config.LogConfig) int {
	if logConfig.FileNum < 1 {
		return 20
	}
	return logConfig.FileNum
}
