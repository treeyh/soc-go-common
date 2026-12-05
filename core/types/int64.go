package types

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type Int64 int64

func (t Int64) ToInt64() int64 {
	return int64(t)
}

func (t *Int64) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	num := string(trimmed)
	if len(num) >= 2 && num[0] == '"' && num[len(num)-1] == '"' {
		num = num[1 : len(num)-1]
	}
	if num == "" {
		*t = Int64(0)
		return nil
	}
	numInt, err := strconv.ParseInt(num, 10, 64)
	if err != nil {
		return err
	}

	*t = Int64(numInt)
	return nil
}

func (t Int64) MarshalJSON() ([]byte, error) {
	b := make([]byte, 0, 22)
	b = append(b, '"')
	b = strconv.AppendInt(b, int64(t), 10)
	b = append(b, '"')
	return b, nil
}

// UnmarshalGQL implements the graphql.Unmarshaler interface
func (t *Int64) UnmarshalGQL(v interface{}) error {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case string:
		num := strings.TrimSpace(val)
		if len(num) >= 2 && num[0] == '"' && num[len(num)-1] == '"' {
			num = num[1 : len(num)-1]
		}
		if num == "" {
			return nil
		}
		parsed, err := strconv.ParseInt(num, 10, 64)
		if err != nil {
			return err
		}
		*t = Int64(parsed)
		return nil
	case int:
		*t = Int64(val)
		return nil
	case int32:
		*t = Int64(val)
		return nil
	case int64:
		*t = Int64(val)
		return nil
	case json.Number:
		parsed, err := val.Int64()
		if err != nil {
			return err
		}
		*t = Int64(parsed)
		return nil
	default:
		return fmt.Errorf("Int64 must be a string or integer, got %T", v)
	}
}

// MarshalGQL implements the graphql.Marshaler interface
func (t Int64) MarshalGQL(w io.Writer) {
	b := make([]byte, 0, 22)
	b = append(b, '"')
	b = strconv.AppendInt(b, int64(t), 10)
	b = append(b, '"')
	_, _ = w.Write(b)
}

func (t Int64) String() string {
	return strconv.FormatInt(int64(t), 10)
}
