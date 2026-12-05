package aliyun

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/treeyh/soc-go-common/tests"
)

func TestAliYunProxy_SendSingleMail(t *testing.T) {
	initALiYunTestConfig(t)

	ctx := tests.GetNewContext()

	accountName := os.Getenv("SOC_TEST_MAIL_FROM")
	if accountName == "" {
		accountName = "no-reply@example.com"
	}
	replyToAddress := false
	toRaw := os.Getenv("SOC_TEST_MAIL_TO")
	toAddress := []string{"user1@example.com", "user2@example.com"}
	if toRaw != "" {
		toAddress = strings.Split(toRaw, ",")
	}
	fromAlias := "FromAlias"
	subject := "subject"
	htmlBody := "htmlBody-test"

	resp, err := GetProxy().SendSingleMail(ctx, accountName, toAddress, replyToAddress, fromAlias, subject, htmlBody)

	assert.NoError(t, err)
	assert.True(t, resp.IsSuccess())

	log.InfoCtx(ctx, resp.IsSuccess())
	log.InfoCtx(ctx, resp.GetHttpContentString())
	log.InfoCtx(ctx, resp.GetHttpStatus())
	log.InfoCtx(ctx, resp.GetHttpHeaders())
}
