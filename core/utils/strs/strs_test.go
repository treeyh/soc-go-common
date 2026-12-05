package strs

import (
	"math"
	"strconv"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
)

func TestStr2Bytes(t *testing.T) {
	for _, str := range []string{"abcdefg", "中文UTF8内容", ""} {
		bs := Str2Bytes(str)
		assert.Equal(t, len(str), len(bs))
		assert.Equal(t, str, string(bs))
		assert.Equal(t, str, Bytes2Str(bs))
	}
	assert.Equal(t, "", Bytes2Str(nil))
	assert.Equal(t, "", Bytes2Str([]byte{}))
}

func TestLcFirstSubstrAndUrlParseSafety(t *testing.T) {
	// LcFirst 多字节 UTF-8 不应损坏编码
	assert.Equal(t, "hello", LcFirst("Hello"))
	assert.Equal(t, "中文测试", LcFirst("中文测试"))
	assert.True(t, utf8.ValidString(LcFirst("中文测试")))
	assert.Equal(t, "éclair", LcFirst("Éclair"))
	assert.Equal(t, "", LcFirst(""))

	// Substr 负偏移/负长度超界、空串、大长度溢出均不应 panic，start >= end 返回空串
	assert.NotPanics(t, func() {
		assert.Equal(t, "ab", Substr("abc", -5, 2))
		assert.Equal(t, "", Substr("abc", 0, -5))
		assert.Equal(t, "", Substr("", -1, 1))
		assert.Equal(t, "", Substr("", 0, -1))
		assert.Equal(t, "bc", Substr("abc", 1, math.MaxInt))
		assert.Equal(t, "", Substr("abcdef", 4, -3))
		assert.Equal(t, "cd", Substr("abcdef", 2, 2))
		assert.Equal(t, "世界", Substr("你好世界", 2, 2))
	})

	// UrlParse 畸形短 URL 不应越界 panic，正常 URL 与含 query URL 解析正确
	assert.NotPanics(t, func() {
		h, p := UrlParse("http:")
		assert.Equal(t, "", h)
		assert.Equal(t, "", p)

		h, p = UrlParse("https:/")
		assert.Equal(t, "", h)
		assert.Equal(t, "", p)
	})
	h, p := UrlParse("https://example.com/a/b?k=1")
	assert.Equal(t, "https://example.com", h)
	assert.Equal(t, "/a/b?k=1", p)

	h, p = UrlParse("https://example.com?k=1")
	assert.Equal(t, "https://example.com", h)
	assert.Equal(t, "/?k=1", p)

	h, p = UrlParse("HTTP://example.com/path")
	assert.Equal(t, "HTTP://example.com", h)
	assert.Equal(t, "/path", p)
}

func TestToStringPrecisionAndUnsignedOverflow(t *testing.T) {
	assert.Equal(t, strconv.FormatUint(uint64(math.MaxUint), 10), ToString(uint(math.MaxUint)))
	assert.Equal(t, "18446744073709551615", ToString(uint64(math.MaxUint64)))
	assert.Equal(t, "4294967295", ToString(uint32(math.MaxUint32)))
	assert.Equal(t, "0.1", ToString(float32(0.1)))
	// 不可 JSON 序列化的对象不应静默返回 ""
	assert.NotEmpty(t, ToString(make(chan int)))
}
