package pinyin

import (
	"github.com/stretchr/testify/assert"
	"testing"
)

func TestConvertCode(t *testing.T) {


	str := "这是One IssueOfFirst任务"
	assert.Equal(t, ConvertCode(str), "ZSOIOFRW")

	str = "One这是OfIssue First1123456"

	assert.Equal(t, ConvertCode(str), "OZSOIF1123456")

	str = "OneOneTwoTwoThirdThirdFourFourFive"
	assert.Equal(t, ConvertCode(str), "OOTTTTFFF")
	assert.NotEqual(t, ConvertCode(str), "OOTTTTFF")

}

func TestConvertCodeWithMaxLen(t *testing.T) {
	assert.NotPanics(t, func() {
		assert.Equal(t, "C", ConvertCodeWithMaxLen("测试", 1))
		assert.Equal(t, "", ConvertCodeWithMaxLen("测试", 0))
		assert.Equal(t, "", ConvertCodeWithMaxLen("测试", -3))
	})
	assert.Equal(t, "CS", ConvertCodeWithMaxLen("测试", 5))
	assert.Equal(t, "YESSWLQBJ", ConvertCodeWithMaxLen("一二三四五六七八九十", 9))
	assert.Equal(t, "YESSWLQBJS", ConvertCodeWithMaxLen("一二三四五六七八九十", 10))
}

func TestConvertCodeWithPunctuationDoesNotStickLastCh(t *testing.T) {
	// 含连字符后，后续驼峰大写字母不应因 lastCh 永久卡在 '-' 而全部丢失
	assert.Equal(t, "OTF", ConvertCode("One-TwoThreeFour"))
	assert.Equal(t, "OZWTT", ConvertCode("One-中文TwoThree"))
	// 数字后紧跟大写字母也不应丢失大写首字母
	assert.Equal(t, "O123T", ConvertCode("One123Two"))
	assert.Equal(t, "V2O", ConvertCode("V2Order"))
}
