package wechat

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/treeyh/soc-go-common/core/config"
	"github.com/treeyh/soc-go-common/core/utils/file"
	"github.com/treeyh/soc-go-common/core/utils/json"
	"github.com/treeyh/soc-go-common/tests"
)

func initWechatTestConfig(t *testing.T) {
	t.Helper()
	if os.Getenv("SOC_RUN_INTEGRATION_TESTS") != "1" {
		t.Skip("skip wechat integration test; set SOC_RUN_INTEGRATION_TESTS=1 to enable")
	}

	wechatJson, readErr := file.ReadSmallFile(filepath.Join(file.GetCurrentPath(), "..", "..", "tests", "wechat.log"))
	if readErr != nil || wechatJson == nil {
		t.Skipf("skip wechat integration test: config file unavailable: %v", readErr)
	}

	wechatConfig := &config.WeChatConfig{}
	if err := json.FromJson(*wechatJson, wechatConfig); err != nil {
		t.Fatalf("parse wechat test config failed: %v", err)
	}

	wecmap := map[string]config.WeChatConfig{
		_defaultConfigName: *wechatConfig,
	}
	InitWeChatConfig(wecmap)
}

func TestDecrypt(t *testing.T) {
	initWechatTestConfig(t)

	jsCode := os.Getenv("SOC_TEST_WECHAT_JSCODE")
	encryptedData := os.Getenv("SOC_TEST_WECHAT_ENCRYPTED_DATA")
	iv := os.Getenv("SOC_TEST_WECHAT_IV")
	if jsCode == "" || encryptedData == "" || iv == "" {
		t.Skip("skip TestDecrypt: set SOC_TEST_WECHAT_JSCODE, SOC_TEST_WECHAT_ENCRYPTED_DATA and SOC_TEST_WECHAT_IV")
	}

	ctx := tests.GetNewContext()
	resp, err := GetProxy().JsCode2Session(ctx, jsCode)
	if err != nil {
		assert.NoError(t, err)
		return
	}

	assert.True(t, CheckErrCodeSucceed(200, resp.ErrCode))

	result, err2 := GetProxy().DecryptEncryptedData(ctx, resp.SessionKey, encryptedData, iv, true)
	assert.NoError(t, err2)
	assert.NotNil(t, result)
}

func TestAppLogin(t *testing.T) {
	ctx := tests.GetNewContext()
	initWechatTestConfig(t)

	code := os.Getenv("SOC_TEST_WECHAT_OAUTH_CODE")
	if code == "" {
		t.Skip("skip TestAppLogin: set SOC_TEST_WECHAT_OAUTH_CODE")
	}

	resp, err := GetProxy().GetAccessTokenByCode(ctx, code)
	if err != nil {
		assert.NoError(t, err)
		return
	}

	assert.True(t, CheckErrCodeSucceed(200, resp.ErrCode))

	result, err2 := GetProxy().GetSnsUserInfo(ctx, resp.AccessToken, resp.Openid, "zh_CN")
	assert.NoError(t, err2)
	assert.NotNil(t, result)
}
