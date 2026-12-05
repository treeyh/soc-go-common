package encrypt

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	errors2 "errors"
	"io"

	"github.com/treeyh/soc-go-common/core/errors"
)

var errInvalidCiphertext = errors2.New("密文解密失败")

func AesDecrypt(key string, encrypt string) (string, errors.AppError) {
	kbs := SHA256(key)
	decode, err := base64.StdEncoding.DecodeString(encrypt)
	if err != nil {
		return "", errors.NewAppErrorByExistError(errors.EncryptDecryptFail, err)
	}
	if len(decode) < 2*aes.BlockSize || len(decode)%aes.BlockSize != 0 {
		return "", errors.NewAppErrorByExistError(errors.EncryptDecryptFail, errInvalidCiphertext)
	}
	iv := decode[:aes.BlockSize]
	ciphertext := decode[aes.BlockSize:]
	block, err := aes.NewCipher(kbs)
	if err != nil {
		return "", errors.NewAppErrorByExistError(errors.EncryptDecryptFail, err)
	}
	blockMode := cipher.NewCBCDecrypter(block, iv)
	plantText := make([]byte, len(ciphertext))
	blockMode.CryptBlocks(plantText, ciphertext)
	unpadded, err := pkcs7UnPadding(plantText, block.BlockSize())
	if err != nil {
		return "", errors.NewAppErrorByExistError(errors.EncryptDecryptFail, err)
	}
	return string(unpadded), nil
}

func pkcs7UnPadding(plantText []byte, blockSize int) ([]byte, error) {
	length := len(plantText)
	if length == 0 || length%blockSize != 0 {
		return nil, errInvalidCiphertext
	}
	unpadding := int(plantText[length-1])
	valid := subtle.ConstantTimeLessOrEq(1, unpadding) & subtle.ConstantTimeLessOrEq(unpadding, blockSize)
	var diff byte
	for i := 0; i < blockSize; i++ {
		inPad := byte(subtle.ConstantTimeLessOrEq(i+1, unpadding))
		diff |= (plantText[length-1-i] ^ byte(unpadding)) & (0 - inPad)
	}
	if valid != 1 || diff != 0 {
		return nil, errInvalidCiphertext
	}
	return plantText[:length-unpadding], nil
}

func PKCS7UnPadding(plantText []byte) []byte {
	length := len(plantText)
	if length == 0 {
		return plantText
	}
	unpadding := int(plantText[length-1])
	if unpadding == 0 || unpadding > length {
		return plantText
	}
	for i := length - unpadding; i < length; i++ {
		if plantText[i] != byte(unpadding) {
			return plantText
		}
	}
	return plantText[:(length - unpadding)]
}

func SHA256(source string) []byte {
	mac := sha256.New()
	mac.Write([]byte(source))
	return mac.Sum(nil)
}

func SHA256String(source string) string {
	mac := sha256.New()
	mac.Write([]byte(source))
	return hex.EncodeToString(mac.Sum(nil))
}

// AesGCMEncrypt 使用 AES-256-GCM 认证加密（AEAD），输出 base64(nonce || ciphertext || tag)
func AesGCMEncrypt(key string, plaintext string) (string, errors.AppError) {
	block, err := aes.NewCipher(SHA256(key))
	if err != nil {
		return "", errors.NewAppErrorByExistError(errors.EncryptDecryptFail, err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", errors.NewAppErrorByExistError(errors.EncryptDecryptFail, err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", errors.NewAppErrorByExistError(errors.EncryptDecryptFail, err)
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// AesGCMDecrypt 解密并验证 AesGCMEncrypt 产生的密文
func AesGCMDecrypt(key string, ciphertext string) (string, errors.AppError) {
	raw, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", errors.NewAppErrorByExistError(errors.EncryptDecryptFail, err)
	}
	block, err := aes.NewCipher(SHA256(key))
	if err != nil {
		return "", errors.NewAppErrorByExistError(errors.EncryptDecryptFail, err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", errors.NewAppErrorByExistError(errors.EncryptDecryptFail, err)
	}
	nonceSize := gcm.NonceSize()
	if len(raw) < nonceSize+gcm.Overhead() {
		return "", errors.NewAppErrorByExistError(errors.EncryptDecryptFail, errors2.New("密文太短啦"))
	}
	plain, err := gcm.Open(nil, raw[:nonceSize], raw[nonceSize:], nil)
	if err != nil {
		return "", errors.NewAppErrorByExistError(errors.EncryptDecryptFail, err)
	}
	return string(plain), nil
}
