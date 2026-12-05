package tracing

import (
	"sync"

	"github.com/SkyAPM/go2sky"
	"github.com/SkyAPM/go2sky/reporter"
	"github.com/treeyh/soc-go-common/core/config"
	"github.com/treeyh/soc-go-common/core/errors"
	"github.com/treeyh/soc-go-common/core/logger"
)

const (
	HttpComponent int32 = 2

	GormComponent  int32 = 700001
	RadixComponent int32 = 700002
)

var (
	log    = logger.Logger()
	mu     sync.RWMutex
	tracer *go2sky.Tracer
	report go2sky.Reporter
)

// InitTracing 初始化sky walking , 其他中间件依赖，需要优先初始化
func InitTracing(traceConfig config.TraceConfig, appName string) {
	if !traceConfig.Enable {
		return
	}

	var newReport go2sky.Reporter
	var err error
	if traceConfig.Server != "" {
		newReport, err = reporter.NewGRPCReporter(traceConfig.Server)
		if err != nil {
			log.Error("SkyWalking init fail." + err.Error())
			panic(errors.NewAppErrorByExistError(errors.SkyWalkingNotInit, err))
		}
	} else {
		newReport, err = reporter.NewLogReporter()
		if err != nil {
			log.Error("SkyWalking init fail." + err.Error())
			panic(errors.NewAppErrorByExistError(errors.SkyWalkingNotInit, err))
		}
	}

	newTracer, err := go2sky.NewTracer(appName, go2sky.WithReporter(newReport))
	if err != nil {
		newReport.Close()
		log.Error("SkyWalking init tracer fail." + err.Error())
		panic(errors.NewAppErrorByExistError(errors.SkyWalkingNotInit, err))
	}

	mu.Lock()
	oldReport := report
	report = newReport
	tracer = newTracer
	mu.Unlock()

	if oldReport != nil {
		oldReport.Close()
	}
}

// CloseReport 关闭report
func CloseReport() {
	mu.Lock()
	oldReport := report
	report = nil
	tracer = nil
	mu.Unlock()

	if oldReport != nil {
		oldReport.Close()
	}
}

// GetReporter 获取Reporter对象
func GetReporter() go2sky.Reporter {
	mu.RLock()
	defer mu.RUnlock()
	return report
}

// GetTracer 获取tracer对象
func GetTracer() *go2sky.Tracer {
	mu.RLock()
	defer mu.RUnlock()
	return tracer
}
