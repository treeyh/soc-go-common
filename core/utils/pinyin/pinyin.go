package pinyin

import (
	"regexp"
	"strings"

	"github.com/mozillazg/go-pinyin"
)

var args = pinyin.NewArgs()
var hzRegexp = regexp.MustCompile("^[\u4e00-\u9fa5]$")

func ConvertCode(name string) string {
	target := ""

	var needAppend = true
	var lastCh = 'a'
	for _, ch := range name {
		if ch == ' ' {
			needAppend = true
			lastCh = ch
			continue
		}

		switch {
		case matchPinyin(&target, &ch):
		case matchASCII(&target, &ch):
		case dealAppend(&target, &ch, &lastCh, &needAppend):
		}

		lastCh = ch
	}

	return target
}

//判断是否是汉字,转拼音
func matchPinyin(target *string, ch *int32) (isContinue bool) {

	if hzRegexp.MatchString(string(*ch)) {
		strs := pinyin.Pinyin(string(*ch), args)
		if len(strs) > 0 {
			if len(strs[0]) > 0 {
				py := strs[0][0]
				*target += strings.ToUpper(string(py[0]))
			}
		}
		isContinue = true
	}

	return isContinue
}

//判断是否是
func matchASCII(target *string, ch *int32) (isContinue bool) {
	if *ch >= '0' && *ch <= '9' {
		*target += string(*ch)
		isContinue = true
	}
	return isContinue
}

//处理append标识和字符串拼接
func dealAppend(target *string, ch *int32, lastCh *int32, needAppend *bool) (isContinue bool) {

	if (*ch >= 'a' && *ch <= 'z') || (*ch >= 'A' && *ch <= 'Z') {
		if *needAppend {
			*needAppend = false
			*target += strings.ToUpper(string(*ch))
		} else if ((*lastCh >= 'a' && *lastCh <= 'z') || (*lastCh >= 'A' && *lastCh <= 'Z') || (*lastCh >= '0' && *lastCh <= '9') || (hzRegexp.MatchString(string(*lastCh)))) && *ch >= 'A' && *ch <= 'Z' {
			*target += strings.ToUpper(string(*ch))
		}
		isContinue = true
	}
	return isContinue
}

func ConvertCodeWithMaxLen(name string, maxLen int) string {
	if maxLen <= 0 {
		return ""
	}
	target := ConvertCode(name)
	if len(target) > maxLen {
		return target[:maxLen]
	}
	return target
}
