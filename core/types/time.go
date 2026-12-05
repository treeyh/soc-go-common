package types

import (
	"bytes"
	"database/sql/driver"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/treeyh/soc-go-common/core/consts"
)

var (
	// globalTimeZoneMap 全球时区字典，key为offset值
	globalTimeZoneMap = map[int]*time.Location{
		-39600: time.FixedZone("-1100", 3600*(-11)),
		-36000: time.FixedZone("-1000", 3600*(-10)),
		-34200: time.FixedZone("-0930", 3600*(-9.5)),
		-32400: time.FixedZone("-0900", 3600*(-9)),
		-28800: time.FixedZone("-0800", 3600*(-8)),
		-25200: time.FixedZone("-0700", 3600*(-7)),
		-21600: time.FixedZone("-0600", 3600*(-6)),
		-18000: time.FixedZone("-0500", 3600*(-5)),
		-14400: time.FixedZone("-0400", 3600*(-4)),
		-12600: time.FixedZone("-0330", 3600*(-3.5)),
		-10800: time.FixedZone("-0300", 3600*(-3)),
		-7200:  time.FixedZone("-0200", 3600*(-2)),
		-3600:  time.FixedZone("-0100", 3600*(-1)),
		0:      time.FixedZone("+0000", 3600*0),
		3600:   time.FixedZone("+0100", 3600*1),
		7200:   time.FixedZone("+0200", 3600*2),
		10800:  time.FixedZone("+0300", 3600*3),
		12600:  time.FixedZone("+0330", 3600*3.5),
		14400:  time.FixedZone("+0400", 3600*4),
		16200:  time.FixedZone("+0430", 3600*4.5),
		18000:  time.FixedZone("+0500", 3600*5),
		19800:  time.FixedZone("+0530", 3600*5.5),
		20700:  time.FixedZone("+0545", 3600*5.75),
		21600:  time.FixedZone("+0600", 3600*6),
		23400:  time.FixedZone("+0630", 3600*6.5),
		25200:  time.FixedZone("+0700", 3600*7),
		28800:  time.FixedZone("+0800", 3600*8),
		31500:  time.FixedZone("+0845", 3600*8.75),
		32400:  time.FixedZone("+0900", 3600*9),
		34200:  time.FixedZone("+0930", 3600*9.5),
		36000:  time.FixedZone("+1000", 3600*10),
		37800:  time.FixedZone("+1030", 3600*10.5),
		39600:  time.FixedZone("+1100", 3600*11),
		43200:  time.FixedZone("+1200", 3600*12),
		45900:  time.FixedZone("+1245", 3600*12.75),
		46800:  time.FixedZone("+1300", 3600*13),
		50400:  time.FixedZone("+1400", 3600*14),
	}
)

type Time time.Time

func NowTime() Time {
	return Time(time.Now())
}

func Time0() Time {
	return Time(time.Unix(0, 0))
}

func TTime0() time.Time {
	return time.Unix(0, 0)
}

// InByOffset 时间时区转换
func InByOffset(t time.Time, offset int) time.Time {
	if zone, ok := globalTimeZoneMap[offset]; ok {
		return t.In(zone)
	} else {
		return t.In(time.FixedZone(strconv.Itoa(offset), offset))
	}
}

func (t *Time) IsNotNull() bool {
	if t == nil {
		return false
	}
	tt := time.Time(*t)
	if tt.IsZero() || tt.Equal(consts.BlankTimeObject) {
		return false
	}
	blankInLoc := time.Date(1970, 1, 1, 0, 0, 0, 0, tt.Location())
	return tt.After(blankInLoc)
}

func (t *Time) IsNull() bool {
	return !t.IsNotNull()
}

func (t Time) ToTime() time.Time {
	return time.Time(t)
}

// InByOffset 时间时区转换
func (t Time) InByOffset(offset int) Time {
	if zone, ok := globalTimeZoneMap[offset]; ok {
		return Time(t.ToTime().In(zone))
	} else {
		return Time(t.ToTime().In(time.FixedZone(strconv.Itoa(offset), offset)))
	}
}

func parseLocalTimeString(date string) (time.Time, error) {
	if now, err := time.ParseInLocation(consts.AppTimeFormat, date, time.Local); err == nil {
		return now, nil
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		consts.AppSystemTimeFormat8,
		consts.AppSystemTimeFormat,
	} {
		if now, err := time.Parse(layout, date); err == nil {
			return now, nil
		}
	}
	return time.Time{}, fmt.Errorf("cannot parse time %q", date)
}

func unquoteJSONTime(data []byte) (string, bool, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", true, nil
	}
	if len(trimmed) < 2 || trimmed[0] != '"' || trimmed[len(trimmed)-1] != '"' {
		return "", false, fmt.Errorf("invalid time json value: %s", string(trimmed))
	}
	date := string(trimmed[1 : len(trimmed)-1])
	if date == "" {
		return "", true, nil
	}
	return date, false, nil
}

func (t *Time) UnmarshalJSON(data []byte) error {
	date, skip, err := unquoteJSONTime(data)
	if err != nil || skip {
		return err
	}
	now, err := parseLocalTimeString(date)
	if err != nil {
		return err
	}
	*t = Time(now)
	return nil
}

func (t Time) MarshalJSON() ([]byte, error) {
	b := make([]byte, 0, len(consts.AppTimeFormat)+2)
	b = append(b, '"')
	b = time.Time(t).AppendFormat(b, consts.AppTimeFormat)
	b = append(b, '"')
	return b, nil
}

// UnmarshalGQL implements the graphql.Unmarshaler interface
func (t *Time) UnmarshalGQL(v interface{}) error {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case string:
		date := strings.TrimSpace(val)
		if len(date) >= 2 && date[0] == '"' && date[len(date)-1] == '"' {
			date = date[1 : len(date)-1]
		}
		if date == "" {
			return nil
		}
		now, err := parseLocalTimeString(date)
		if err != nil {
			return err
		}
		*t = Time(now)
		return nil
	case time.Time:
		*t = Time(val)
		return nil
	default:
		return fmt.Errorf("Time must be a string or time.Time, got %T", v)
	}
}

// MarshalGQL implements the graphql.Marshaler interface
func (t Time) MarshalGQL(w io.Writer) {
	//fmt.Println("MarshalGQL:", t)
	b := make([]byte, 0, len(consts.AppTimeFormat)+2)
	b = append(b, '"')
	b = time.Time(t).AppendFormat(b, consts.AppTimeFormat)
	b = append(b, '"')
	//fmt.Println("MarshalGQL:", string(b))
	w.Write(b)
}

func (t Time) String() string {
	return time.Time(t).Format(consts.AppTimeFormat)
}

// Value implements driver.Valuer
func (t Time) Value() (driver.Value, error) {
	return time.Time(t), nil
}

// Scan implements sql.Scanner
func (t *Time) Scan(value interface{}) error {
	if value == nil {
		*t = Time(time.Time{})
		return nil
	}
	switch v := value.(type) {
	case time.Time:
		*t = Time(v)
		return nil
	case []byte:
		parsed, err := parseLocalTimeString(string(v))
		if err != nil {
			return err
		}
		*t = Time(parsed)
		return nil
	case string:
		parsed, err := parseLocalTimeString(v)
		if err != nil {
			return err
		}
		*t = Time(parsed)
		return nil
	default:
		return fmt.Errorf("cannot scan %T into types.Time", value)
	}
}

// ConvertTimes 转换数组列表
func ConvertTimes(times []Time) []time.Time {
	if times == nil {
		return nil
	}

	ts := make([]time.Time, len(times))
	for k, v := range times {
		ts[k] = time.Time(v)
	}
	return ts
}
