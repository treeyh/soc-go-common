package strs

import (
	"encoding/json"
	"fmt"
	neturl "net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
	"unsafe"
)

func LengthUnicode(str string) int {
	return utf8.RuneCountInString(str)
}

func Object2String(obj interface{}) string {

	return fmt.Sprintf("%#v", obj)
}

func LcFirst(str string) string {
	if str == "" {
		return ""
	}
	r, size := utf8.DecodeRuneInString(str)
	return string(unicode.ToLower(r)) + str[size:]
}

//start：正数 - 在字符串的指定位置开始,超出字符串长度强制把start变为字符串长度
//       负数 - 在从字符串结尾的指定位置开始
//       0 - 在字符串中的第一个字符处开始
//length:正数 - 从 start 参数所在的位置返回
//       负数 - 从字符串末端返回
func Substr(str string, start, length int) string {
	if length == 0 {
		return ""
	}
	runeStr := []rune(str)
	lenStr := len(runeStr)

	if start < 0 {
		start = lenStr + start
	}
	if start < 0 {
		start = 0
	}
	if start > lenStr {
		start = lenStr
	}

	var end int
	if length > 0 {
		if length > lenStr-start {
			end = lenStr
		} else {
			end = start + length
		}
	} else {
		end = lenStr + length
		if end < 0 {
			end = 0
		}
	}

	if start >= end {
		return ""
	}
	return string(runeStr[start:end])
}

func UrlParse(rawURL string) (string, string) {
	u, err := neturl.Parse(rawURL)
	if err != nil {
		return "", ""
	}
	schemeLower := strings.ToLower(u.Scheme)
	if (schemeLower != "http" && schemeLower != "https") || u.Host == "" {
		return "", ""
	}
	// 保留输入中的原始 scheme 大小写
	origScheme := rawURL[:len(u.Scheme)]
	host := origScheme + "://" + u.Host
	path := u.RequestURI()
	return host, path
}

// ToString 将interface转成string
func ToString(value interface{}) string {
	var key string
	if value == nil {
		return key
	}

	switch v := value.(type) {
	case float64:
		key = strconv.FormatFloat(v, 'f', -1, 64)
	case float32:
		key = strconv.FormatFloat(float64(v), 'f', -1, 32)
	case int:
		key = strconv.Itoa(v)
	case uint:
		key = strconv.FormatUint(uint64(v), 10)
	case int8:
		key = strconv.Itoa(int(v))
	case uint8:
		key = strconv.FormatUint(uint64(v), 10)
	case int16:
		key = strconv.Itoa(int(v))
	case uint16:
		key = strconv.FormatUint(uint64(v), 10)
	case int32:
		key = strconv.Itoa(int(v))
	case uint32:
		key = strconv.FormatUint(uint64(v), 10)
	case int64:
		key = strconv.FormatInt(v, 10)
	case uint64:
		key = strconv.FormatUint(v, 10)
	case string:
		key = v
	case []byte:
		key = string(v)
	default:
		newValue, err := json.Marshal(value)
		if err != nil {
			key = fmt.Sprint(value)
		} else {
			key = string(newValue)
		}
	}

	return key
}

// Str2Bytes 零拷贝将 string 转为只读 []byte，调用方不得修改返回切片内容
func Str2Bytes(s string) []byte {
	if len(s) == 0 {
		return []byte{}
	}
	return unsafe.Slice(unsafe.StringData(s), len(s))
}

// Bytes2Str 零拷贝将 []byte 转为 string
func Bytes2Str(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	return unsafe.String(unsafe.SliceData(b), len(b))
}
