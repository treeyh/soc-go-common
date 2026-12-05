package i18n

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/treeyh/soc-go-common/core/config"
)

func TestInitI18n(t *testing.T) {
	dir := t.TempDir()
	yamlContent := "aaa:\n  aaa: \"%s 4 3\"\n  bbb: \"5 %s 41\"\n  ccc: \"61 13\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "zh.yaml"), []byte(yamlContent), 0644))

	InitI18n(&config.I18nConfig{
		Enable: true,
		Path:   dir,
	})

	assert.Equal(t, "%s 4 3", Get("zh", "aaa.aaa"))
	assert.Equal(t, "5 %s 41", Get("zh", "aaa.bbb"))
	assert.Equal(t, "61 13", Get("zh", "aaa.ccc"))
	assert.Equal(t, "default", GetByDefault("zh", "aaa.ddd", "default"))
}
