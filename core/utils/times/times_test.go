package times

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/treeyh/soc-go-common/core/types"
)

func TestGetDateTimeStrByMillisecond(t *testing.T) {
	//ms := GetNowMillisecond()
	//
	//fmt.Println(ms)
	//
	//fmt.Println(GetDateTimeStrByMillisecond(ms))

	//Sleep(5)
	//fmt.Println("sleep")

	SleepMillisecond(100)
	fmt.Println("sleep ms")
	//fmt.Println(GetUnixTime("2019-01-02 15:04:05"))
}

func TestGetTime0(t *testing.T) {
	fmt.Println(GetBeiJingTime(), time.Now())
}

func TestGetMillisecond(t *testing.T) {
	fmt.Println(GetMillisecond(time.Now()))
}

func TestGetTodayTimeQuantum(t *testing.T) {
	t.Log(GetTodayTimeQuantum())
}

func TestGetYesterdayDate(t *testing.T) {
	t.Log(GetYesterdayDate())
}

func TestGetLastMonth1Date(t *testing.T) {
	t.Log(GetLastMonth1Date(time.Now()))
	t.Log(GetLastMonthLastDate(time.Now()))
	t.Log(GetLastMonthDayCount(time.Now()))
}

func TestGetBeiJingTimeNoGlobalMutationAndConcurrent(t *testing.T) {
	origLocal := time.Local
	time.Local = time.UTC
	t.Cleanup(func() {
		time.Local = origLocal
	})

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				bt := GetBeiJingTime()
				_, offset := bt.Zone()
				assert.Equal(t, 8*3600, offset)
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_ = time.Now()
				_ = time.Date(2024, 1, 1, 0, 0, 0, 0, time.Local)
			}
		}()
	}
	wg.Wait()

	assert.Equal(t, time.UTC, time.Local)
}

func TestMonthEndAndTimeZoneConsistency(t *testing.T) {
	east8 := time.FixedZone("CST", 8*3600)

	// 1. 闰年 3 月 31 日：上月 1 号为 2 月 1 号，上月天数为 29 天
	mar31Leap := time.Date(2024, 3, 31, 15, 30, 0, 0, east8)
	assert.Equal(t, time.Date(2024, 2, 1, 0, 0, 0, 0, east8), GetLastMonth1Date(mar31Leap))
	assert.Equal(t, time.Date(2024, 2, 29, 0, 0, 0, 0, east8), GetLastMonthLastDate(mar31Leap))
	assert.Equal(t, int64(29), GetLastMonthDayCount(mar31Leap))

	// 2. 非闰年 3 月 29 日：上月 1 号为 2 月 1 号，上月天数为 28 天
	mar29 := time.Date(2025, 3, 29, 10, 0, 0, 0, east8)
	assert.Equal(t, time.Date(2025, 2, 1, 0, 0, 0, 0, east8), GetLastMonth1Date(mar29))
	assert.Equal(t, int64(28), GetLastMonthDayCount(mar29))

	// 3. 5 月 31 日：上月为 4 月（30 天）
	may31 := time.Date(2024, 5, 31, 10, 0, 0, 0, east8)
	assert.Equal(t, time.Date(2024, 4, 1, 0, 0, 0, 0, east8), GetLastMonth1Date(may31))
	assert.Equal(t, int64(30), GetLastMonthDayCount(may31))

	// 4. GetUnixTime 对任意时区应返回准确 Unix 秒数，不偏移 8 小时
	utcTime := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, utcTime.Unix(), GetUnixTime(types.Time(utcTime)))

	// 5. GetTodayTimeQuantum 在非 UTC 本地时区下必须覆盖当前 time.Now()
	origLocal := time.Local
	time.Local = east8
	t.Cleanup(func() { time.Local = origLocal })

	now := time.Now()
	q := GetTodayTimeQuantum()
	assert.Len(t, q, 2)
	assert.Equal(t, now.Location(), q[0].Location())
	assert.False(t, now.Before(q[0]))
	assert.False(t, now.After(q[1]))

	// 6. GetWeekStart 与 GetMonthLastDay 应保留传入时间的 Location（含周日分支）
	assert.Equal(t, time.UTC, GetWeekStart(utcTime).Location())
	assert.Equal(t, time.UTC, GetMonthLastDay(utcTime).Location())
	sun := time.Date(2024, 6, 2, 15, 0, 0, 0, east8) // Sunday
	assert.Equal(t, time.Date(2024, 5, 27, 0, 0, 0, 0, east8), GetWeekStart(sun))

	// 7. 夏令时切换日（23h/25h）：当日时间段结束时刻应为 23:59:59.999
	nyLoc, locErr := time.LoadLocation("America/New_York")
	if locErr == nil {
		// 2024-03-10 春季拨快（23 小时）
		springDay := time.Date(2024, 3, 10, 12, 0, 0, 0, nyLoc)
		sq := dayTimeQuantum(springDay)
		assert.Equal(t, time.Date(2024, 3, 10, 0, 0, 0, 0, nyLoc), sq[0])
		assert.Equal(t, 2024, sq[1].Year())
		assert.Equal(t, time.March, sq[1].Month())
		assert.Equal(t, 10, sq[1].Day())
		assert.Equal(t, 23, sq[1].Hour())
		assert.Equal(t, 59, sq[1].Minute())
		assert.Equal(t, 59, sq[1].Second())

		// 2024-11-03 秋季回拨（25 小时），23:30 仍应在当日区间内
		fallDay := time.Date(2024, 11, 3, 23, 30, 0, 0, nyLoc)
		fq := dayTimeQuantum(fallDay)
		assert.False(t, fallDay.After(fq[1]))
		assert.Equal(t, 23, fq[1].Hour())
	}
}

func TestMillisecondOverflowAndNegativeTruncation(t *testing.T) {
	// 1. 零值 time.Time{} 的 UnixMilli 不应因 UnixNano 溢出返回垃圾值
	assert.Equal(t, time.Time{}.UnixMilli(), GetMillisecond(time.Time{}))

	// 2. 负毫秒 -500 应向下取整到 1969-12-31 23:59:59 UTC，而不是向零截断成 1970-01-01 00:00:00 UTC
	origLocal := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = origLocal })

	assert.Equal(t, "1969-12-31 23:59:59", GetDateTimeStrByMillisecond(-500))
	assert.Equal(t, "1969-12-31 23:59:59.5", GetDateTimeMillisecondStrByMillisecond(-500))
	// 3. 超出 UnixNano 范围的毫秒数（如 2500 年）不应溢出
	y2500 := time.Date(2500, 1, 1, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, "2500-01-01 00:00:00", GetDateTimeMillisecondStrByMillisecond(y2500.UnixMilli()))
}
