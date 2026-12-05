package logger

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/treeyh/soc-go-common/core/config"
	"github.com/treeyh/soc-go-common/core/errors"
)

func TestInitLogger(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "log.log")
	logconfig := config.LogConfig{
		LogPath:          logPath,
		Level:            "info",
		FileSize:         1024,
		FileNum:          20,
		IsSyncConsoleOut: false,
	}

	l := InitLogger("test_init_logger", &logconfig, true)
	t.Cleanup(func() {
		_lock.Lock()
		delete(_logger, "test_init_logger")
		_lock.Unlock()
		_ = l.Close()
	})

	l.Info("123")
	err := errors.NewAppError(errors.ParamError, "body")
	l.Error2(err, "test error")
	_ = l.Sync()

	data, readErr := os.ReadFile(logPath)
	require.NoError(t, readErr)
	assert.Contains(t, string(data), "123")
	assert.Contains(t, string(data), "test error")
}
