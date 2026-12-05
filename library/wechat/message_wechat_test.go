package wechat

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/treeyh/soc-go-common/core/utils/json"
	"github.com/treeyh/soc-go-common/tests"
)

func TestWechatProxy_SendTemplateMessage(t *testing.T) {
	initWechatTestConfig(t)

	templateMessageId := os.Getenv("SOC_TEST_WECHAT_TEMPLATE_ID")
	toUser := os.Getenv("SOC_TEST_WECHAT_OPENID")
	if templateMessageId == "" || toUser == "" {
		t.Skip("skip TestWechatProxy_SendTemplateMessage: set SOC_TEST_WECHAT_TEMPLATE_ID and SOC_TEST_WECHAT_OPENID")
	}

	ctx := tests.GetNewContext()

	data := make(map[string]WechatTemplateMessageParamReq)
	data["first"] = WechatTemplateMessageParamReq{
		Value: "你好：",
		Color: "#173177",
	}
	data["keyword1"] = WechatTemplateMessageParamReq{
		Value: "keyword1",
		Color: "#173177",
	}
	data["keyword2"] = WechatTemplateMessageParamReq{
		Value: "keyword2",
		Color: "#173177",
	}
	data["remark"] = WechatTemplateMessageParamReq{
		Value: "remark",
		Color: "#173177",
	}

	req := &WechatTemplateMessageReq{
		ToUser:     toUser,
		TemplateId: templateMessageId,
		TopColor:   "#FF0000",
		Data:       data,
	}

	resp, err := GetProxy().SendTemplateMessage(ctx, req)

	assert.NoError(t, err)
	assert.True(t, resp.MsgId > 0)

	log.InfoCtx(ctx, json.ToJsonIgnoreError(resp))
}
