package json

import (
	"testing"
	"time"

	jsoniter "github.com/json-iterator/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/treeyh/soc-go-common/core/consts"
	"github.com/treeyh/soc-go-common/core/errors"
	"github.com/treeyh/soc-go-common/core/types"
)

type TA struct {
	D time.Time
	N string
	I types.Int64
}

func TestFromJson(t *testing.T) {
	str := "{\"d\":\"2019-01-01 11:11:1000\",\"n\":\"1\"}"
	ta := &TA{}

	FromJson(str, ta)

	t.Log(ta.D)
	t.Log(ToJson(ta))
}

func TestToJson(t *testing.T) {
	ta := TA{
		D: time.Now(),
		N: "abc",
		I: 3,
	}
	str, err := ToJson(ta)
	t.Log(err)
	t.Log(str)

	t.Log(consts.BlankTimeObject)
	t.Log(types.Time(consts.BlankTimeObject))

	ta2 := &TA{}

	FromJson(str, ta2)

	t.Log(ta2.I)
}

func TestJsonErrorCodesFloatPrecisionAndTimeDecode(t *testing.T) {
	// 1. 序列化失败应返回 JsonEncodeFail，而非 RedisOperationFail
	_, encodeErr := ToJson(make(chan int))
	require.NotNil(t, encodeErr)
	assert.Equal(t, errors.JsonEncodeFail.Code(), encodeErr.Code())

	// 2. 反序列化失败应返回 JsonDecodeFail，而非 RedisOperationFail
	var dst map[string]interface{}
	decodeErr := FromJson("{invalid-json", &dst)
	require.NotNil(t, decodeErr)
	assert.Equal(t, errors.JsonDecodeFail.Code(), decodeErr.Code())

	// 3. 高精度 float64 不应被 ConfigFastest 截断为 6 位
	type geo struct {
		Lat float64 `json:"lat"`
		Lng float64 `json:"lng"`
	}
	encoded, err := ToJson(geo{Lat: 31.230416789, Lng: 121.473701234})
	require.Nil(t, err)
	assert.Contains(t, encoded, "31.230416789")
	assert.Contains(t, encoded, "121.473701234")

	// 4. TimeDecoder: null 与 "" 解析为零值 time.Time{}，支持 RFC3339，非法时间报错
	type event struct {
		At time.Time `json:"at"`
	}
	var eNull event
	require.Nil(t, FromJson(`{"at":null}`, &eNull))
	assert.True(t, eNull.At.IsZero())

	var eRFC event
	require.Nil(t, FromJson(`{"at":"2024-06-01T10:20:30+08:00"}`, &eRFC))
	assert.Equal(t, int64(1717208430), eRFC.At.Unix())

	var eBad event
	badErr := FromJson(`{"at":"not-a-valid-time"}`, &eBad)
	require.NotNil(t, badErr)
	assert.Equal(t, errors.JsonDecodeFail.Code(), badErr.Code())

	// 5. 不应通过全局 jsoniter.RegisterTypeEncoder 污染其他模块使用 jsoniter.ConfigCompatibleWithStandardLibrary 的 time.Time 编码格式
	sample := time.Date(2024, 6, 1, 10, 20, 30, 0, time.FixedZone("CST", 8*3600))
	stdOut, stdErr := jsoniter.ConfigCompatibleWithStandardLibrary.Marshal(sample)
	require.NoError(t, stdErr)
	assert.Equal(t, `"2024-06-01T10:20:30+08:00"`, string(stdOut))
}
