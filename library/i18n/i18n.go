package i18n

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/spf13/viper"
	"github.com/treeyh/soc-go-common/core/config"
	"github.com/treeyh/soc-go-common/core/logger"
)

var (
	log = logger.Logger()

	mu sync.RWMutex

	// langMaps 语言map
	langMaps = make(map[string]*viper.Viper)

	defaultLang = ""
)

// InitI18n 初始化i18n
func InitI18n(i18nConf *config.I18nConfig) {
	if i18nConf == nil || !i18nConf.Enable {
		return
	}
	files, err := os.ReadDir(i18nConf.Path)
	if err != nil {
		panic(fmt.Sprintf("init i18n fail. err: %+v", err))
	}
	maps := make(map[string]*viper.Viper)
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(f.Name()))
		if ext != ".yaml" && ext != ".yml" {
			continue
		}
		index := strings.LastIndex(f.Name(), ".")
		if index < 1 {
			continue
		}
		langKey := strings.ToLower(f.Name()[0:index])
		filePath := filepath.Join(i18nConf.Path, f.Name())
		maps[langKey] = loadLangMap(filePath)
	}
	mu.Lock()
	defaultLang = i18nConf.DefaultLang
	langMaps = maps
	mu.Unlock()
}

func GetDefaultLang() string {
	mu.RLock()
	defer mu.RUnlock()
	return defaultLang
}

func loadLangMap(filePath string) *viper.Viper {
	conf := viper.New()
	conf.SetConfigFile(filePath)
	conf.SetConfigType("yaml")
	// 尝试进行配置读取
	if err := conf.ReadInConfig(); err != nil {
		panic(fmt.Sprintf("init i18n fail. path: %s; err: %+v", filePath, err))
	}
	return conf
}

func Get(lang, key string) string {
	lang = strings.ToLower(lang)
	mu.RLock()
	v, ok := langMaps[lang]
	if (!ok || v == nil) && defaultLang != "" {
		v, ok = langMaps[strings.ToLower(defaultLang)]
	}
	mu.RUnlock()
	if ok && v != nil {
		return v.GetString(key)
	}
	return ""
}

func GetByDefault(lang, key, defaultValue string) string {
	value := Get(lang, key)
	if value == "" {
		value = defaultValue
	}
	return value
}
