package types

import (
	"database/sql"
	"database/sql/driver"
	stdjson "encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type gqlUnmarshaler interface {
	UnmarshalGQL(v interface{}) error
}

func TestTypesImplementGQLUnmarshaler(t *testing.T) {
	var _ gqlUnmarshaler = (*Int64)(nil)
	var _ gqlUnmarshaler = (*Time)(nil)
	var _ gqlUnmarshaler = (*UtcTime)(nil)
}

func TestInt64UnmarshalJSONAndGQL(t *testing.T) {
	// JSON null 应作为 no-op，返回 nil 且保留原值
	val := Int64(42)
	require.NoError(t, stdjson.Unmarshal([]byte("null"), &val))
	assert.Equal(t, Int64(42), val)

	// 结构体中 null 字段不应报错
	type payload struct {
		ID Int64 `json:"id"`
	}
	var p payload
	require.NoError(t, stdjson.Unmarshal([]byte(`{"id":null}`), &p))
	assert.Equal(t, Int64(0), p.ID)

	// 非法 JSON 应报错且不破坏原值
	val = Int64(99)
	assert.Error(t, stdjson.Unmarshal([]byte(`"not-a-number"`), &val))
	assert.Equal(t, Int64(99), val)

	// UnmarshalGQL 正常与错误输入
	var g Int64 = 7
	require.NoError(t, g.UnmarshalGQL("12345"))
	assert.Equal(t, Int64(12345), g)
	assert.Error(t, g.UnmarshalGQL("invalid"))
	assert.Equal(t, Int64(12345), g)
}

func TestTimeIsNullAcrossTimeZonesAndNil(t *testing.T) {
	var nilTime *Time
	assert.NotPanics(t, func() {
		assert.True(t, nilTime.IsNull())
		assert.False(t, nilTime.IsNotNull())
	})

	t0 := Time0()
	assert.True(t, t0.IsNull())

	// 东八区
	east8 := time.FixedZone("CST", 8*3600)
	origLocal := time.Local
	t.Cleanup(func() { time.Local = origLocal })

	time.Local = east8
	var tEastAfter Time
	require.NoError(t, stdjson.Unmarshal([]byte(`"1970-01-01 00:00:01"`), &tEastAfter))
	assert.True(t, tEastAfter.IsNotNull())

	var tEastBlank Time
	require.NoError(t, stdjson.Unmarshal([]byte(`"1970-01-01 00:00:00"`), &tEastBlank))
	assert.True(t, tEastBlank.IsNull())

	// 西五区
	west5 := time.FixedZone("EST", -5*3600)
	time.Local = west5
	var tWestBlank Time
	require.NoError(t, stdjson.Unmarshal([]byte(`"1970-01-01 00:00:00"`), &tWestBlank))
	assert.True(t, tWestBlank.IsNull())

	var tWestAfter Time
	require.NoError(t, stdjson.Unmarshal([]byte(`"1970-01-01 00:00:01"`), &tWestAfter))
	assert.True(t, tWestAfter.IsNotNull())
}

func TestTimeAndUtcTimeUnmarshalJSONAndGQL(t *testing.T) {
	origLocal := time.Local
	east8 := time.FixedZone("CST", 8*3600)
	time.Local = east8
	t.Cleanup(func() { time.Local = origLocal })

	// 1. 标准 RFC3339（带冒号 +08:00 与微秒）不应静默变成 1970
	var tm Time
	require.NoError(t, stdjson.Unmarshal([]byte(`"2024-06-01T10:20:30+08:00"`), &tm))
	assert.Equal(t, 2024, tm.ToTime().Year())
	assert.Equal(t, int64(1717208430), tm.ToTime().Unix())

	var tmNano Time
	require.NoError(t, stdjson.Unmarshal([]byte(`"2024-06-01T02:20:30.123456Z"`), &tmNano))
	assert.Equal(t, 2024, tmNano.ToTime().Year())
	assert.Equal(t, int64(1717208430), tmNano.ToTime().Unix())

	var utm UtcTime
	require.NoError(t, stdjson.Unmarshal([]byte(`"2024-06-01T10:20:30+08:00"`), &utm))
	assert.Equal(t, int64(1717208430), utm.ToTime().Unix())

	// 2. JSON null 应作为 no-op，不应篡改为 1970-01-01
	kept := tm
	require.NoError(t, stdjson.Unmarshal([]byte(`null`), &kept))
	assert.Equal(t, tm.ToTime().Unix(), kept.ToTime().Unix())

	keptUtc := utm
	require.NoError(t, stdjson.Unmarshal([]byte(`null`), &keptUtc))
	assert.Equal(t, utm.ToTime().Unix(), keptUtc.ToTime().Unix())

	// 3. 非法时间字符串必须返回错误，不得静默置 1970
	assert.Error(t, stdjson.Unmarshal([]byte(`"not-a-time"`), &kept))
	assert.Equal(t, tm.ToTime().Unix(), kept.ToTime().Unix())

	assert.Error(t, stdjson.Unmarshal([]byte(`"not-a-time"`), &keptUtc))
	assert.Equal(t, utm.ToTime().Unix(), keptUtc.ToTime().Unix())

	// 4. Time.UnmarshalGQL 与 Time.UnmarshalJSON 时区应保持一致（均为 Local），且非法输入报错
	var tJson, tGql Time
	require.NoError(t, stdjson.Unmarshal([]byte(`"2024-06-01 10:20:30"`), &tJson))
	require.NoError(t, tGql.UnmarshalGQL("2024-06-01 10:20:30"))
	assert.Equal(t, tJson.ToTime().Unix(), tGql.ToTime().Unix())
	assert.Error(t, tGql.UnmarshalGQL("invalid-time"))
	assert.Equal(t, tJson.ToTime().Unix(), tGql.ToTime().Unix())

	assert.Error(t, keptUtc.UnmarshalGQL("invalid-time"))
}

func TestTypesSQLScannerValuerAndUtcConstructors(t *testing.T) {
	// 1. Time / UtcTime 实现 sql.Scanner 与 driver.Valuer
	var _ sql.Scanner = (*Time)(nil)
	var _ driver.Valuer = Time{}
	var _ sql.Scanner = (*UtcTime)(nil)
	var _ driver.Valuer = UtcTime{}

	orig := time.Date(2024, 6, 1, 10, 20, 30, 0, time.UTC)
	val, err := Time(orig).Value()
	require.NoError(t, err)
	assert.Equal(t, orig, val)

	var scanned Time
	require.NoError(t, scanned.Scan(orig))
	assert.Equal(t, orig.Unix(), scanned.ToTime().Unix())
	require.NoError(t, scanned.Scan([]byte("2024-06-01T10:20:30Z")))
	assert.Equal(t, orig.Unix(), scanned.ToTime().Unix())
	require.NoError(t, scanned.Scan(nil))
	assert.True(t, scanned.ToTime().IsZero())

	var scannedUtc UtcTime
	require.NoError(t, scannedUtc.Scan("2024-06-01T10:20:30+00:00"))
	assert.Equal(t, orig.Unix(), scannedUtc.ToTime().Unix())
	uVal, err := scannedUtc.Value()
	require.NoError(t, err)
	assert.Equal(t, orig.Unix(), uVal.(time.Time).Unix())

	// 2. NowUtcTime / UtcTime0 必须返回 UTC 时区
	_, offsetNow := NowUtcTime().ToTime().Zone()
	assert.Equal(t, 0, offsetNow)
	_, offset0 := UtcTime0().ToTime().Zone()
	assert.Equal(t, 0, offset0)

	// 3. Int64.ToInt64 支持不可寻址的值调用
	m := map[string]Int64{"id": 88}
	assert.Equal(t, int64(88), m["id"].ToInt64())
}
