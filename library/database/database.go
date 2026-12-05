package database

import (
	neturl "net/url"
	"strings"
	"sync"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/treeyh/soc-go-common/core/config"
	"github.com/treeyh/soc-go-common/core/consts"
	"github.com/treeyh/soc-go-common/core/errors"
	"github.com/treeyh/soc-go-common/core/logger"
	"github.com/treeyh/soc-go-common/library/tracing"
	"go.uber.org/zap"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	glogger "gorm.io/gorm/logger"
)

var (
	dbPools   = make(map[string]*gorm.DB)
	poolMutex sync.RWMutex

	_MasterConfigName = "master"

	log = logger.Logger()
)

// InitDataSource 初始化db
func InitDataSource(dbConfigs map[string]config.DBConfig) {

	poolMutex.Lock()
	defer poolMutex.Unlock()

	for k, v := range dbConfigs {
		initDataSourcePool(k, v)
	}
}

// getLogLevel 获取日志记录级别
func getLogLevel(level string) glogger.LogLevel {

	if level == "info" {
		return glogger.Info
	} else if level == "warn" {
		return glogger.Warn
	} else if level == "error" {
		return glogger.Error
	} else if level == "silent" {
		return glogger.Silent
	} else {
		return glogger.Warn
	}
}

func buildGormConfig(cfg config.DBConfig) *gorm.Config {
	slowThreshold := 1000
	if cfg.SlowThreshold > 0 {
		slowThreshold = cfg.SlowThreshold
	}

	var glog glogger.Interface
	if cfg.LogMode {
		glog = NewLogger(log, glogger.Config{
			SlowThreshold: time.Duration(slowThreshold) * time.Millisecond,
			Colorful:      false,
			LogLevel:      getLogLevel(cfg.LogLevel),
		}, zap.String("socLog", "gorm"))
	} else {
		glog = glogger.Discard
	}

	return &gorm.Config{
		SkipDefaultTransaction:                   false,
		NamingStrategy:                           nil,
		FullSaveAssociations:                     false,
		Logger:                                   glog,
		NowFunc:                                  nil,
		DryRun:                                   false,
		PrepareStmt:                              false,
		DisableAutomaticPing:                     false,
		DisableForeignKeyConstraintWhenMigrating: false,
		DisableNestedTransaction:                 false,
		AllowGlobalUpdate:                        false,
		QueryFields:                              false,
		CreateBatchSize:                          0,
		ClauseBuilders:                           nil,
		ConnPool:                                 nil,
		Dialector:                                nil,
		Plugins:                                  nil,
	}
}

func isPostgresKeyValueDSN(trimmed string) bool {
	if trimmed == "" || strings.Contains(trimmed, "://") || !strings.Contains(trimmed, "=") {
		return false
	}
	// 标准 libpq key=value 格式由空白分隔多个参数，或单个参数不含 '@' 与 '/'
	return strings.ContainsAny(trimmed, " \t\r\n") || (!strings.Contains(trimmed, "@") && !strings.Contains(trimmed, "/"))
}

func buildPostgresDSN(raw string) string {
	trimmed := strings.TrimSpace(raw)
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "postgres://") || strings.HasPrefix(lower, "postgresql://") {
		return trimmed
	}
	if isPostgresKeyValueDSN(trimmed) {
		return trimmed
	}
	return "postgres://" + trimmed
}

func extractDBPeer(dbType string, rawDSN string) string {
	trimmed := strings.TrimSpace(rawDSN)
	if trimmed == "" {
		return ""
	}
	if dbType == consts.DBTypePostgresql {
		lower := strings.ToLower(trimmed)
		if !isPostgresKeyValueDSN(trimmed) && (strings.HasPrefix(lower, "postgres://") || strings.HasPrefix(lower, "postgresql://") || strings.Contains(trimmed, "@")) {
			dsn := buildPostgresDSN(trimmed)
			if u, err := neturl.Parse(dsn); err == nil && u.Host != "" {
				if dbName := strings.TrimPrefix(u.Path, "/"); dbName != "" {
					return u.Host + "/" + dbName
				}
				return u.Host
			}
		}
		var host, port, dbName string
		for _, field := range strings.Fields(trimmed) {
			k, v, ok := strings.Cut(field, "=")
			if !ok {
				continue
			}
			v = strings.Trim(v, "'\"")
			switch strings.ToLower(k) {
			case "host":
				host = v
			case "port":
				port = v
			case "dbname":
				dbName = v
			}
		}
		if host != "" {
			peer := host
			if port != "" {
				peer += ":" + port
			}
			if dbName != "" {
				peer += "/" + dbName
			}
			return peer
		}
		return ""
	}

	if cfg, err := mysqlDriver.ParseDSN(trimmed); err == nil && cfg.Addr != "" {
		if cfg.DBName != "" {
			return cfg.Addr + "/" + cfg.DBName
		}
		return cfg.Addr
	}

	// 兜底：从最后一个 '@' 起截取，绝不将密码中的 '@' 片段作为 peer 上报
	if idx := strings.LastIndex(trimmed, "@"); idx >= 0 && idx+1 < len(trimmed) {
		rest := trimmed[idx+1:]
		if qIdx := strings.Index(rest, "?"); qIdx >= 0 {
			rest = rest[:qIdx]
		}
		return strings.ReplaceAll(strings.ReplaceAll(rest, "tcp(", ""), ")", "")
	}
	return ""
}

func resolveDBPeer(dbType string, rawDSN string) string {
	if peer := extractDBPeer(dbType, rawDSN); peer != "" {
		return peer
	}
	if dbType == consts.DBTypePostgresql {
		return consts.DBTypePostgresql
	}
	return consts.DBTypeMysql
}

func initDataSourcePool(name string, config config.DBConfig) errors.AppError {

	maxIdle := 15
	if config.MaxIdleConns > 0 {
		maxIdle = config.MaxIdleConns
	}

	maxOpenConns := 30
	if config.MaxOpenConns > 0 {
		maxOpenConns = config.MaxOpenConns
	}

	connMaxLifetime := time.Duration(3600) * time.Second
	if config.ConnMaxLifetime > 0 {
		connMaxLifetime = time.Duration(config.ConnMaxLifetime) * time.Second
	}

	gconfig := buildGormConfig(config)

	// mysql dsn := "gorm:gorm@tcp(localhost:9910)/gorm?charset=utf8&parseTime=True&loc=Local"
	// postgresql dsn := "user=gorm password=gorm dbname=gorm port=5432 sslmode=disable TimeZone=Asia/Shanghai"
	var db *gorm.DB
	var err error
	if consts.DBTypePostgresql == config.Type {
		dbUrl := buildPostgresDSN(config.DbUrl)

		db, err = gorm.Open(postgres.New(postgres.Config{
			DSN: dbUrl,
		}), gconfig)
	} else {
		db, err = gorm.Open(mysql.New(mysql.Config{
			DSN: config.DbUrl,
		}), gconfig)
	}
	if err != nil {
		panic(" db init fail. name:" + name + ". err:" + err.Error())
	}

	sqlDB, err := db.DB()
	if err != nil {
		panic(" db get db fail. name:" + name + ". " + err.Error())
	}

	sqlDB.SetMaxIdleConns(maxIdle)
	sqlDB.SetMaxOpenConns(maxOpenConns)
	sqlDB.SetConnMaxLifetime(connMaxLifetime)

	addr := resolveDBPeer(config.Type, config.DbUrl)

	if useErr := db.Use(NewSkyWalkingPlugin(WithTracer(tracing.GetTracer()), WithUrl(addr))); useErr != nil {
		log.Error("register skywalking gorm plugin fail: " + useErr.Error())
	}

	if oldDB, ok := dbPools[name]; ok && oldDB != nil {
		if oldSQLDB, oldErr := oldDB.DB(); oldErr == nil && oldSQLDB != nil {
			_ = oldSQLDB.Close()
		}
	}
	dbPools[name] = db

	return nil
}

// Close 关闭全部数据库连接池
func Close() {
	poolMutex.Lock()
	defer poolMutex.Unlock()

	for name, db := range dbPools {
		if db != nil {
			if sqlDB, err := db.DB(); err == nil && sqlDB != nil {
				_ = sqlDB.Close()
			}
		}
		delete(dbPools, name)
	}
}

// GetDb 获取默认数据库操作对象
func GetDb() *gorm.DB {
	return GetDbByName(_MasterConfigName)
}

// GetDbByName 获取数据库操作对象
func GetDbByName(name string) *gorm.DB {
	poolMutex.RLock()
	v, ok := dbPools[name]
	poolMutex.RUnlock()
	if ok && v != nil {
		return v
	}
	panic(errors.NewAppError(errors.DbInitConnFail))
}
