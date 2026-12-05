package wechat

import (
	"github.com/stretchr/testify/assert"
	"github.com/treeyh/soc-go-common/core/utils/json"
	"github.com/treeyh/soc-go-common/tests"
	"testing"
)

func TestWechatProxy_GetAccessToken(t *testing.T) {

	initWechatTestConfig(t)

	ctx := tests.GetNewContext()

	resp, err := GetProxy().getAccessToken(ctx)
	if err != nil {
		assert.NoError(t, err, "getAccessToken error. %+v.", err)
		return
	}

	respstr := json.ToJsonIgnoreError(resp)
	assert.Equal(t, resp.ExpiresIn, 7200, "wechat getAccessToken error. %s", respstr)

	origAppID := GetProxy().wechatConfig.AppId
	t.Cleanup(func() { GetProxy().wechatConfig.AppId = origAppID })
	GetProxy().wechatConfig.AppId = origAppID + "_"

	_, err = GetProxy().getAccessToken(ctx)
	assert.NotNil(t, err, "invalid appid should return error")
}
