package database

import (
	"context"
	stderrors "errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/SkyAPM/go2sky"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/treeyh/soc-go-common/core/config"
	"github.com/treeyh/soc-go-common/core/consts"
	"github.com/treeyh/soc-go-common/core/logger"
	"gorm.io/gorm"
	glog "gorm.io/gorm/logger"
)

type dbCaptureReporter struct {
	mu    sync.Mutex
	spans []go2sky.ReportedSpan
}

func (r *dbCaptureReporter) Boot(service string, serviceInstance string, cdsWatchers []go2sky.AgentConfigChangeWatcher) {
}

func (r *dbCaptureReporter) Send(spans []go2sky.ReportedSpan) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.spans = append(r.spans, spans...)
}

func (r *dbCaptureReporter) Close() {}

func (r *dbCaptureReporter) allSpans() []go2sky.ReportedSpan {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]go2sky.ReportedSpan, len(r.spans))
	copy(out, r.spans)
	return out
}

func TestDatabaseLoggerWarnAndErrorLevels(t *testing.T) {
	tmpLog := t.TempDir() + "/gorm.log"
	appLog := logger.InitLogger("db_log_level_test", &config.LogConfig{
		LogPath:          tmpLog,
		Level:            "debug",
		IsSyncConsoleOut: false,
	}, true)

	// 1. Warn 级别下：Warn 和 Error 都必须输出，Info 不输出
	lWarn := NewLogger(appLog, glog.Config{LogLevel: glog.Warn})
	lWarn.Info(context.Background(), "should-not-appear-info")
	lWarn.Warn(context.Background(), "must-appear-warn")
	lWarn.Error(context.Background(), "must-appear-error")

	// 2. Error 级别下：Error 必须输出，Warn 不输出
	lErr := NewLogger(appLog, glog.Config{LogLevel: glog.Error})
	lErr.Warn(context.Background(), "should-not-appear-warn-in-error-mode")
	lErr.Error(context.Background(), "must-appear-error-in-error-mode")

	raw, err := os.ReadFile(tmpLog)
	require.NoError(t, err)
	content := string(raw)
	assert.NotContains(t, content, "should-not-appear-info")
	assert.Contains(t, content, "must-appear-warn")
	assert.Contains(t, content, "must-appear-error")
	assert.NotContains(t, content, "should-not-appear-warn-in-error-mode")
	assert.Contains(t, content, "must-appear-error-in-error-mode")
}

func TestBuildGormConfigLogModeFalseUsesDiscard(t *testing.T) {
	gcfg := buildGormConfig(config.DBConfig{
		LogMode: false,
	})
	require.NotNil(t, gcfg.Logger, "LogMode=false must set glogger.Discard instead of nil (which triggers GORM default stdout logger)")
	assert.Equal(t, glog.Discard, gcfg.Logger)
}

func TestExtractDBPeerAndBuildPostgresDSN(t *testing.T) {
	// 1. MySQL 密码含 '@' 时绝不能把密码片段泄露到 peer 中
	mysqlDSN := "root:p@ssword@tcp(10.0.0.8:3306)/orders?charset=utf8mb4&parseTime=True"
	peer := extractDBPeer(consts.DBTypeMysql, mysqlDSN)
	assert.NotContains(t, peer, "p@ssword")
	assert.NotContains(t, peer, "ssword")
	assert.Contains(t, peer, "10.0.0.8:3306")

	// 2. 无 '?' 的 MySQL DSN 也能提取地址
	mysqlNoQuery := "root:secret@tcp(10.0.0.9:3306)/orders"
	peerNoQuery := extractDBPeer(consts.DBTypeMysql, mysqlNoQuery)
	assert.Contains(t, peerNoQuery, "10.0.0.9:3306")

	// 3. PostgreSQL DSN：已带前缀不重复拼接，key=value 格式不盲拼 postgres://，裸 host:port 保持兼容
	assert.Equal(t, "postgres://u:p@127.0.0.1:5432/db?sslmode=disable",
		buildPostgresDSN("postgres://u:p@127.0.0.1:5432/db?sslmode=disable"))
	assert.Equal(t, "postgresql://u:p@127.0.0.1:5432/db",
		buildPostgresDSN("postgresql://u:p@127.0.0.1:5432/db"))
	assert.Equal(t, "user=gorm password=gorm dbname=gorm host=127.0.0.1 port=5432 sslmode=disable",
		buildPostgresDSN("user=gorm password=gorm dbname=gorm host=127.0.0.1 port=5432 sslmode=disable"))
	assert.Equal(t, "postgres://u:p@127.0.0.1:5432/db",
		buildPostgresDSN("u:p@127.0.0.1:5432/db"))

	// 4. PostgreSQL peer 提取不含密码
	pgPeer := extractDBPeer(consts.DBTypePostgresql, "postgres://user:p%40ss@10.0.0.10:5432/mydb?sslmode=disable")
	assert.NotContains(t, pgPeer, "p%40ss")
	assert.NotContains(t, pgPeer, "p@ss")
	assert.Contains(t, pgPeer, "10.0.0.10:5432")

	pgKVPeer := extractDBPeer(consts.DBTypePostgresql, "user=gorm password=mysecret host=10.0.0.11 port=5432 dbname=testdb")
	assert.NotContains(t, pgKVPeer, "mysecret")
	assert.Contains(t, pgKVPeer, "10.0.0.11:5432")
}

func TestSkyWalkingPluginSpanLifecycleKVLogsAndErrorFlag(t *testing.T) {
	rep := &dbCaptureReporter{}
	tracer, err := go2sky.NewTracer("test-gorm-plugin", go2sky.WithReporter(rep))
	require.NoError(t, err)

	p := skyWalkingPlugin{
		opt: &options{
			tracer:           tracer,
			url:              "10.0.0.8:3306/orders",
			logSqlParameters: false,
			errorTagHook:     defaultErrorTagHook,
		},
	}

	stmt := &gorm.Statement{
		Context: context.Background(),
		Table:   "users",
	}
	stmt.SQL.WriteString("SELECT * FROM users WHERE id = ?")
	db := &gorm.DB{
		Config: &gorm.Config{
			Logger: glog.Discard,
		},
		Statement:    stmt,
		Error:        stderrors.New("duplicate key"),
		RowsAffected: 2,
	}
	stmt.DB = db
	stmt.RowsAffected = 2

	// 1. 正常 before -> after，随后再次意外调用 after 不得重复 End() 导致崩溃
	p.injectBefore(db, _queryOp)
	p.extractAfter(db)
	assert.NotPanics(t, func() {
		p.extractAfter(db)
	})

	require.Eventually(t, func() bool {
		return len(rep.allSpans()) >= 1
	}, time.Second, 5*time.Millisecond)

	spans := rep.allSpans()
	require.Len(t, spans, 1)
	sp := spans[0]

	// 2. SQL 报错时必须标记 IsError = true
	assert.True(t, sp.IsError(), "error SQL span must set IsError=true via sp.Error")

	// 3. Log 必须严格按 Key/Value 成对上报，而不是把 "key: val" 塞进单个字段导致键值错位
	var foundSQL, foundRows bool
	for _, lg := range sp.Logs() {
		for _, kv := range lg.Data {
			if kv.Key == _sqlLogKey {
				foundSQL = true
				assert.Equal(t, "SELECT * FROM users WHERE id = ?", kv.Value)
			}
			if kv.Key == _rowsAffectedLogKey {
				foundRows = true
				assert.Equal(t, "2", kv.Value)
			}
		}
	}
	assert.True(t, foundSQL, "expected sql log entry with key %q", _sqlLogKey)
	assert.True(t, foundRows, "expected rowsAffected log entry with key %q", _rowsAffectedLogKey)
}

func TestDBPoolsConcurrentReadWriteSafety(t *testing.T) {
	poolMutex.Lock()
	dbPools["race_test_db"] = &gorm.DB{}
	poolMutex.Unlock()
	t.Cleanup(func() {
		poolMutex.Lock()
		delete(dbPools, "race_test_db")
		poolMutex.Unlock()
	})

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				db := GetDbByName("race_test_db")
				assert.NotNil(t, db)
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				poolMutex.Lock()
				dbPools["race_test_db"] = &gorm.DB{}
				poolMutex.Unlock()
			}
		}()
	}
	wg.Wait()
}
