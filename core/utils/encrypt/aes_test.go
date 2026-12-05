package encrypt

import (
	"encoding/base64"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/treeyh/soc-go-common/core/errors"
)

func TestAesDecrypt(t *testing.T) {

	key := "test key"
	encrypt := "P37w+VZImNgPEO1RBhJ6RtKl7n6zymIbEG1pReEzghk="

	d, e := AesDecrypt(key, encrypt)
	assert.Nil(t, e)
	assert.Equal(t, "hello world", d)

	str1 := SHA256String("hello world")
	assert.Equal(t, "b94d27b9934d3e08a52e52d7da7dabfac484efe37a5380ee9088f7ace2efcde9", str1)
}

func TestMd5V(t *testing.T) {
	assert.Equal(t, "5eb63bbbe01eeed093cb22bb8f5acdc3", Md5V("hello world"))
	assert.Equal(t, "d41d8cd98f00b204e9800998ecf8427e", Md5V(""))
}

func TestAesDecryptInvalidInputsNoPanic(t *testing.T) {
	validKey := "test key"
	validCipher := "P37w+VZImNgPEO1RBhJ6RtKl7n6zymIbEG1pReEzghk="

	// 1. 非 16 字节对齐的密文不应触发 CryptBlocks panic
	nonAligned := base64.StdEncoding.EncodeToString([]byte("12345678901234567"))
	assert.NotPanics(t, func() {
		_, err := AesDecrypt(validKey, nonAligned)
		if assert.NotNil(t, err) {
			assert.Equal(t, errors.EncryptDecryptFail.Code(), err.Code())
		}
	})

	// 2. 仅包含 16 字节 IV、无密文块不应 panic
	onlyIV := base64.StdEncoding.EncodeToString([]byte("1234567890123456"))
	assert.NotPanics(t, func() {
		_, err := AesDecrypt(validKey, onlyIV)
		if assert.NotNil(t, err) {
			assert.Equal(t, errors.EncryptDecryptFail.Code(), err.Code())
		}
	})

	// 3. 错密钥解密不应 panic，且必须返回错误而非静默返回乱码
	for i := 0; i < 20; i++ {
		wrongKey := fmt.Sprintf("wrong-key-%d", i)
		assert.NotPanics(t, func() {
			_, err := AesDecrypt(wrongKey, validCipher)
			if assert.NotNil(t, err) {
				assert.Equal(t, errors.EncryptDecryptFail.Code(), err.Code())
			}
		})
	}

	// 4. 篡改密文末字节破坏 PKCS7 填充应返回错误
	raw, err := base64.StdEncoding.DecodeString(validCipher)
	assert.NoError(t, err)
	raw[len(raw)-1] ^= 0x01
	tampered := base64.StdEncoding.EncodeToString(raw)
	assert.NotPanics(t, func() {
		_, decErr := AesDecrypt(validKey, tampered)
		if assert.NotNil(t, decErr) {
			assert.Equal(t, errors.EncryptDecryptFail.Code(), decErr.Code())
		}
	})

	// 5. 导出 PKCS7UnPadding 异常输入不应越界 panic
	assert.NotPanics(t, func() {
		assert.Empty(t, PKCS7UnPadding([]byte{}))
		assert.Equal(t, []byte{1, 2, 0}, PKCS7UnPadding([]byte{1, 2, 0}))
		assert.Equal(t, []byte{1, 2, 255}, PKCS7UnPadding([]byte{1, 2, 255}))
	})
}

func TestAesGCMEncryptDecrypt(t *testing.T) {
	key := "my-secret-key"
	plain := "sensitive payload 中文 123"

	c1, err := AesGCMEncrypt(key, plain)
	assert.Nil(t, err)
	assert.NotEmpty(t, c1)

	// 随机 nonce 确保同明文同密钥产生不同密文
	c2, err := AesGCMEncrypt(key, plain)
	assert.Nil(t, err)
	assert.NotEqual(t, c1, c2)

	dec, err := AesGCMDecrypt(key, c1)
	assert.Nil(t, err)
	assert.Equal(t, plain, dec)

	// 错误密钥被认证标签拒绝
	_, err = AesGCMDecrypt("wrong-key", c1)
	if assert.NotNil(t, err) {
		assert.Equal(t, errors.EncryptDecryptFail.Code(), err.Code())
	}

	// 篡改密文任意字节被认证标签拒绝
	raw, rawErr := base64.StdEncoding.DecodeString(c1)
	assert.NoError(t, rawErr)
	raw[len(raw)-1] ^= 0x01
	_, err = AesGCMDecrypt(key, base64.StdEncoding.EncodeToString(raw))
	assert.NotNil(t, err)

	// 过短密文返回错误不 panic
	_, err = AesGCMDecrypt(key, base64.StdEncoding.EncodeToString([]byte("short")))
	assert.NotNil(t, err)
}
