package aliyun

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/treeyh/soc-go-common/core/config"
	"github.com/treeyh/soc-go-common/core/utils/file"
	"github.com/treeyh/soc-go-common/core/utils/json"
)

func initALiYunTestConfig(t *testing.T) {
	t.Helper()
	if os.Getenv("SOC_RUN_INTEGRATION_TESTS") != "1" {
		t.Skip("skip aliyun integration test; set SOC_RUN_INTEGRATION_TESTS=1 to enable")
	}

	aLiYunJson, readErr := file.ReadSmallFile(filepath.Join(file.GetCurrentPath(), "..", "..", "tests", "aliyun.log"))
	if readErr != nil || aLiYunJson == nil {
		t.Skipf("skip aliyun integration test: config file unavailable: %v", readErr)
	}

	aliConfig := &config.ALiYunConfig{}
	if err := json.FromJson(*aLiYunJson, aliConfig); err != nil {
		t.Fatalf("parse aliyun test config failed: %v", err)
	}

	alymap := map[string]config.ALiYunConfig{
		_defaultConfigName: *aliConfig,
	}
	InitALiYunConfig(alymap)
}
