package i18n

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/treeyh/soc-go-common/core/config"
)

func TestI18nConcurrentInitAndGet(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "zh.yaml"), []byte("hello: 你好\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "en.yaml"), []byte("hello: Hello\n"), 0644))

	cfg := &config.I18nConfig{
		Enable:      true,
		Path:        dir,
		DefaultLang: "zh",
	}
	InitI18n(cfg)
	assert.Equal(t, "你好", Get("zh", "hello"))
	assert.Equal(t, "Hello", Get("en", "hello"))
	assert.Equal(t, "zh", GetDefaultLang())

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				InitI18n(cfg)
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				assert.Equal(t, "你好", Get("zh", "hello"))
				assert.Equal(t, "zh", GetDefaultLang())
			}
		}()
	}
	wg.Wait()
}

func TestI18nDefaultLangFallbackAndSubdirSkip(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "zh.yaml"), []byte("hello: 你好\n"), 0644))
	// 名称以 .yaml 结尾的子目录不应导致 InitI18n panic
	require.NoError(t, os.Mkdir(filepath.Join(dir, "fake.yaml"), 0755))

	assert.NotPanics(t, func() {
		InitI18n(&config.I18nConfig{
			Enable:      true,
			Path:        dir,
			DefaultLang: "zh",
		})
	})

	// 空 lang 或不存在的 lang 应回退到 DefaultLang
	assert.Equal(t, "你好", Get("", "hello"))
	assert.Equal(t, "你好", Get("fr", "hello"))
	assert.Equal(t, "fallback", GetByDefault("zh", "missing.key", "fallback"))
}
