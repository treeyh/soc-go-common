package types

import (
	"database/sql/driver"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/treeyh/soc-go-common/core/consts"
)

type UtcTime time.Time

func NowUtcTime() UtcTime {
	return UtcTime(time.Now().UTC())
}

func UtcTime0() UtcTime {
	return UtcTime(time.Unix(0, 0).UTC())
}

func (t UtcTime) ToTime() time.Time {
	return time.Time(t)
}

// InByOffset 时间时区转换
func (t UtcTime) InByOffset(offset int) Time {
	if zone, ok := globalTimeZoneMap[offset]; ok {
		return Time(t.ToTime().In(zone))
	} else {
		return Time(t.ToTime().In(time.FixedZone(strconv.Itoa(offset), offset)))
	}
}

func parseUtcTimeString(date string) (time.Time, error) {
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
	if now, err := time.Parse(consts.AppTimeFormat, date); err == nil {
		return now, nil
	}
	return time.Time{}, fmt.Errorf("cannot parse utc time %q", date)
}

func (t *UtcTime) UnmarshalJSON(data []byte) error {
	date, skip, err := unquoteJSONTime(data)
	if err != nil || skip {
		return err
	}
	now, err := parseUtcTimeString(date)
	if err != nil {
		return err
	}
	*t = UtcTime(now)
	return nil
}

func (t UtcTime) MarshalJSON() ([]byte, error) {
	b := make([]byte, 0, len(consts.AppSystemTimeFormat)+2)
	b = append(b, '"')
	b = time.Time(t).AppendFormat(b, consts.AppSystemTimeFormat)
	b = append(b, '"')
	return b, nil
}

// UnmarshalGQL implements the graphql.Unmarshaler interface
func (t *UtcTime) UnmarshalGQL(v interface{}) error {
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
		now, err := parseUtcTimeString(date)
		if err != nil {
			return err
		}
		*t = UtcTime(now)
		return nil
	case time.Time:
		*t = UtcTime(val)
		return nil
	default:
		return fmt.Errorf("UtcTime must be a string or time.Time, got %T", v)
	}
}

// MarshalGQL implements the graphql.Marshaler interface
func (t UtcTime) MarshalGQL(w io.Writer) {
	// fmt.Println("MarshalGQL:", t)
	b := make([]byte, 0, len(consts.AppSystemTimeFormat)+2)
	b = append(b, '"')
	b = time.Time(t).AppendFormat(b, consts.AppSystemTimeFormat)
	b = append(b, '"')
	// fmt.Println("MarshalGQL:", string(b))
	w.Write(b)
}

func (t UtcTime) String() string {
	return time.Time(t).Format(consts.AppSystemTimeFormat)
}

// Value implements driver.Valuer
func (t UtcTime) Value() (driver.Value, error) {
	return time.Time(t), nil
}

// Scan implements sql.Scanner
func (t *UtcTime) Scan(value interface{}) error {
	if value == nil {
		*t = UtcTime(time.Time{})
		return nil
	}
	switch v := value.(type) {
	case time.Time:
		*t = UtcTime(v)
		return nil
	case []byte:
		parsed, err := parseUtcTimeString(string(v))
		if err != nil {
			return err
		}
		*t = UtcTime(parsed)
		return nil
	case string:
		parsed, err := parseUtcTimeString(v)
		if err != nil {
			return err
		}
		*t = UtcTime(parsed)
		return nil
	default:
		return fmt.Errorf("cannot scan %T into types.UtcTime", value)
	}
}

// ConvertUtcTimes 转换数组列表
func ConvertUtcTimes(times []UtcTime) []time.Time {
	if times == nil {
		return nil
	}

	ts := make([]time.Time, len(times))
	for k, v := range times {
		ts[k] = time.Time(v)
	}
	return ts
}
