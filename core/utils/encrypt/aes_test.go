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

	// 5. 导出 PKCS7UnPadding 异常/伪造填充字节不应越界 panic 或静默截断正文
	assert.NotPanics(t, func() {
		assert.Empty(t, PKCS7UnPadding([]byte{}))
		assert.Equal(t, []byte{1, 2, 0}, PKCS7UnPadding([]byte{1, 2, 0}))
		assert.Equal(t, []byte{1, 2, 255}, PKCS7UnPadding([]byte{1, 2, 255}))
		assert.Equal(t, []byte{1, 2, 3, 2}, PKCS7UnPadding([]byte{1, 2, 3, 2}))
		assert.Equal(t, []byte{1, 2}, PKCS7UnPadding([]byte{1, 2, 2, 2}))
		jsonLike := append(make([]byte, 129), '}')
		assert.Equal(t, jsonLike, PKCS7UnPadding(jsonLike))
	})

	// 6. 不同填充错误原因应返回统一错误文案，避免 Padding Oracle 区分
	_, errBadVal := pkcs7UnPadding(make([]byte, 16), 16) // 末字节 0 -> 非法填充值
	badBytes := make([]byte, 16)
	badBytes[15] = 2
	badBytes[14] = 9
	_, errBadBytes := pkcs7UnPadding(badBytes, 16) // 填充字节不一致
	if assert.Error(t, errBadVal) && assert.Error(t, errBadBytes) {
		assert.Equal(t, errBadVal.Error(), errBadBytes.Error())
	}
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

	// 空明文、非法 base64、篡改 nonce 与临界长度边界
	cEmpty, err := AesGCMEncrypt(key, "")
	assert.Nil(t, err)
	decEmpty, err := AesGCMDecrypt(key, cEmpty)
	assert.Nil(t, err)
	assert.Equal(t, "", decEmpty)

	_, err = AesGCMDecrypt(key, "!!!not-base64!!!")
	assert.NotNil(t, err)

	rawNonce, _ := base64.StdEncoding.DecodeString(c1)
	rawNonce[0] ^= 0xFF
	_, err = AesGCMDecrypt(key, base64.StdEncoding.EncodeToString(rawNonce))
	assert.NotNil(t, err)

	_, err = AesGCMDecrypt(key, base64.StdEncoding.EncodeToString(make([]byte, 27)))
	assert.NotNil(t, err)
}
