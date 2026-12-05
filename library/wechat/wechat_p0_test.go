package wechat

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/treeyh/soc-go-common/core/config"
	"github.com/treeyh/soc-go-common/core/errors"
)

func encryptWechatTestPayload(t *testing.T, plaintext []byte, key, iv []byte) string {
	t.Helper()
	block, err := aes.NewCipher(key)
	require.NoError(t, err)
	pad := block.BlockSize() - (len(plaintext) % block.BlockSize())
	padded := append(append([]byte{}, plaintext...), bytes.Repeat([]byte{byte(pad)}, pad)...)
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, padded)
	return base64.StdEncoding.EncodeToString(out)
}

func TestGetAccessTokenInvalidJSONNoPanic(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html>gateway error</html>"))
	}))
	defer srv.Close()

	InitWeChatConfig(map[string]config.WeChatConfig{
		"invalid_json_app": {
			AppId:     "app_bad_json",
			AppSecret: "sec",
			Host:      srv.URL,
		},
	})

	proxy := GetProxyByName("invalid_json_app")
	require.NotNil(t, proxy)

	assert.NotPanics(t, func() {
		token, err := proxy.GetAccessToken(context.Background(), true)
		assert.Empty(t, token)
		if assert.NotNil(t, err) {
			assert.Equal(t, errors.WechatRequestFail.Code(), err.Code())
		}
	})
}

func TestGetAccessTokenMultiAppIsolationAndConcurrent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		appID := r.URL.Query().Get("appid")
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"access_token":"token_%s","expires_in":7200}`, appID)
	}))
	defer srv.Close()

	InitWeChatConfig(map[string]config.WeChatConfig{
		"app1": {
			AppId:     "wx_app_1",
			AppSecret: "sec_1",
			Host:      srv.URL,
		},
		"app2": {
			AppId:     "wx_app_2",
			AppSecret: "sec_2",
			Host:      srv.URL,
		},
	})

	p1 := GetProxyByName("app1")
	p2 := GetProxyByName("app2")
	require.NotNil(t, p1)
	require.NotNil(t, p2)

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				tok, err := p1.GetAccessToken(context.Background(), false)
				assert.Nil(t, err)
				assert.Equal(t, "token_wx_app_1", tok)
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				tok, err := p2.GetAccessToken(context.Background(), false)
				assert.Nil(t, err)
				assert.Equal(t, "token_wx_app_2", tok)
			}
		}()
	}
	wg.Wait()
}

func TestGetAccessTokenShortExpiresInCached(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"short_tok","expires_in":300}`))
	}))
	defer srv.Close()

	InitWeChatConfig(map[string]config.WeChatConfig{
		"short_ttl_app": {
			AppId:     "wx_short",
			AppSecret: "sec",
			Host:      srv.URL,
		},
	})

	proxy := GetProxyByName("short_ttl_app")
	for i := 0; i < 3; i++ {
		tok, err := proxy.GetAccessToken(context.Background(), false)
		assert.Nil(t, err)
		assert.Equal(t, "short_tok", tok)
	}
	assert.Equal(t, int32(1), atomic.LoadInt32(&hits))
}

func TestWechatDecryptAndPKCS7Safety(t *testing.T) {
	InitWeChatConfig(map[string]config.WeChatConfig{
		"decrypt_app": {
			AppId: "wx1234567890",
		},
	})
	proxy := GetProxyByName("decrypt_app")
	key := []byte("0123456789abcdef") // 16 bytes
	iv := []byte("fedcba9876543210")  // 16 bytes
	sessionKeyB64 := base64.StdEncoding.EncodeToString(key)
	ivB64 := base64.StdEncoding.EncodeToString(iv)

	// 1. 合法数据解密
	validJSON := `{"phoneNumber":"13800138000","watermark":{"appid":"wx1234567890","timestamp":1700000000}}`
	encryptedValid := encryptWechatTestPayload(t, []byte(validJSON), key, iv)
	resJSON, err := proxy.DecryptEncryptedData(context.Background(), sessionKeyB64, encryptedValid, ivB64, true)
	assert.Nil(t, err)
	assert.Equal(t, validJSON, resJSON)

	resMap, err := proxy.DecryptEncryptedData(context.Background(), sessionKeyB64, encryptedValid, ivB64, false)
	assert.Nil(t, err)
	assert.Equal(t, "13800138000", resMap.(map[string]interface{})["phoneNumber"])

	// 2. 24 字符无 '=' base64 解码为 18 字节 IV，不应 panic
	assert.NotPanics(t, func() {
		_, decErr := proxy.DecryptEncryptedData(context.Background(), sessionKeyB64, encryptedValid, "AAAAAAAAAAAAAAAAAAAAAAAA", true)
		assert.NotNil(t, decErr)
	})

	// 3. 非 16 字节倍数密文，不应 panic
	nonAlignedCipher := base64.StdEncoding.EncodeToString([]byte("12345678901234567"))
	assert.NotPanics(t, func() {
		_, decErr := proxy.DecryptEncryptedData(context.Background(), sessionKeyB64, nonAlignedCipher, ivB64, true)
		assert.NotNil(t, decErr)
	})

	// 4. 缺失 watermark 字段，不应 panic
	noWatermark := encryptWechatTestPayload(t, []byte(`{"phoneNumber":"13800138000"}`), key, iv)
	assert.NotPanics(t, func() {
		_, decErr := proxy.DecryptEncryptedData(context.Background(), sessionKeyB64, noWatermark, ivB64, true)
		assert.NotNil(t, decErr)
	})

	// 5. 错误密钥 / 篡改密文触发非法填充，应返回错误且不 panic
	wrongKeyB64 := base64.StdEncoding.EncodeToString([]byte("fedcba9876543210"))
	assert.NotPanics(t, func() {
		_, decErr := proxy.DecryptEncryptedData(context.Background(), wrongKeyB64, encryptedValid, ivB64, true)
		assert.NotNil(t, decErr)
	})

	// 6. 导出 PKCS7UnPadding 异常边界与非一致填充字节不应越界 panic 或误截断正文
	assert.NotPanics(t, func() {
		assert.Empty(t, PKCS7UnPadding([]byte{}))
		out := PKCS7UnPadding([]byte{1, 2, 255})
		assert.Equal(t, []byte{1, 2, 255}, out)
		assert.Equal(t, []byte{1, 2, 3, 2}, PKCS7UnPadding([]byte{1, 2, 3, 2}))
		assert.Equal(t, []byte{1, 2}, PKCS7UnPadding([]byte{1, 2, 2, 2}))
		jsonLike := append(make([]byte, 129), '}')
		assert.Equal(t, jsonLike, PKCS7UnPadding(jsonLike))
	})
}
