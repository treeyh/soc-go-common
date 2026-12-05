package json

import (
	"context"
	stdjson "encoding/json"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unsafe"

	jsoniter "github.com/json-iterator/go"
	"github.com/modern-go/reflect2"
	"github.com/treeyh/soc-go-common/core/consts"
	"github.com/treeyh/soc-go-common/core/errors"
	"github.com/treeyh/soc-go-common/core/logger"
)

type TimeDecoder struct{}
type TimeEncoder struct {
	precision time.Duration
}

type timeExtension struct {
	jsoniter.DummyExtension
}

func (e *timeExtension) CreateEncoder(typ reflect2.Type) jsoniter.ValEncoder {
	switch typ.String() {
	case "time.Time":
		return &TimeEncoder{}
	case "*time.Time":
		return &jsoniter.OptionalEncoder{ValueEncoder: &TimeEncoder{}}
	}
	return nil
}

func (e *timeExtension) CreateDecoder(typ reflect2.Type) jsoniter.ValDecoder {
	if typ.String() == "time.Time" {
		return &TimeDecoder{}
	}
	return nil
}

var log = logger.Logger()

func (td *TimeDecoder) Decode(ptr unsafe.Pointer, iter *jsoniter.Iterator) {
	if iter.WhatIsNext() == jsoniter.NilValue {
		iter.ReadNil()
		*((*time.Time)(ptr)) = time.Time{}
		return
	}

	str := iter.ReadString()
	if iter.Error != nil {
		return
	}
	if str == "" || str == "0001-01-01 00:00:00" {
		*((*time.Time)(ptr)) = time.Time{}
		return
	}

	if now, err := time.ParseInLocation(consts.AppTimeFormat, str, time.Local); err == nil {
		*((*time.Time)(ptr)) = now
		return
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		consts.AppSystemTimeFormat8,
		consts.AppSystemTimeFormat,
	} {
		if now, err := time.Parse(layout, str); err == nil {
			*((*time.Time)(ptr)) = now
			return
		}
	}

	iter.ReportError("TimeDecoder", "invalid time format: "+str)
}

func (codec *TimeEncoder) IsEmpty(ptr unsafe.Pointer) bool {
	ts := *((*time.Time)(ptr))
	return ts.IsZero()
}

func (codec *TimeEncoder) Encode(ptr unsafe.Pointer, stream *jsoniter.Stream) {
	ts := *((*time.Time)(ptr))
	stream.WriteString(ts.Format(consts.AppSystemTimeFormat8))
}

type fuzzyExtension struct {
	jsoniter.DummyExtension
}

func (e *fuzzyExtension) DecorateDecoder(typ reflect2.Type, decoder jsoniter.ValDecoder) jsoniter.ValDecoder {
	if typ.Kind() == reflect.Struct || typ.Kind() == reflect.Map {
		return &tolerateEmptyArrayDecoder{valDecoder: decoder}
	}
	return decoder
}

func (e *fuzzyExtension) CreateDecoder(typ reflect2.Type) jsoniter.ValDecoder {
	switch typ.String() {
	case "string":
		return &fuzzyStringDecoder{}
	case "int":
		return &fuzzyIntDecoder{bitSize: strconv.IntSize, set: func(ptr unsafe.Pointer, v int64) { *((*int)(ptr)) = int(v) }}
	case "int8":
		return &fuzzyIntDecoder{bitSize: 8, set: func(ptr unsafe.Pointer, v int64) { *((*int8)(ptr)) = int8(v) }}
	case "int16":
		return &fuzzyIntDecoder{bitSize: 16, set: func(ptr unsafe.Pointer, v int64) { *((*int16)(ptr)) = int16(v) }}
	case "int32":
		return &fuzzyIntDecoder{bitSize: 32, set: func(ptr unsafe.Pointer, v int64) { *((*int32)(ptr)) = int32(v) }}
	case "int64":
		return &fuzzyIntDecoder{bitSize: 64, set: func(ptr unsafe.Pointer, v int64) { *((*int64)(ptr)) = v }}
	case "uint":
		return &fuzzyUintDecoder{bitSize: strconv.IntSize, set: func(ptr unsafe.Pointer, v uint64) { *((*uint)(ptr)) = uint(v) }}
	case "uint8":
		return &fuzzyUintDecoder{bitSize: 8, set: func(ptr unsafe.Pointer, v uint64) { *((*uint8)(ptr)) = uint8(v) }}
	case "uint16":
		return &fuzzyUintDecoder{bitSize: 16, set: func(ptr unsafe.Pointer, v uint64) { *((*uint16)(ptr)) = uint16(v) }}
	case "uint32":
		return &fuzzyUintDecoder{bitSize: 32, set: func(ptr unsafe.Pointer, v uint64) { *((*uint32)(ptr)) = uint32(v) }}
	case "uint64":
		return &fuzzyUintDecoder{bitSize: 64, set: func(ptr unsafe.Pointer, v uint64) { *((*uint64)(ptr)) = v }}
	case "float32":
		return &fuzzyFloatDecoder{bitSize: 32, set: func(ptr unsafe.Pointer, v float64) { *((*float32)(ptr)) = float32(v) }}
	case "float64":
		return &fuzzyFloatDecoder{bitSize: 64, set: func(ptr unsafe.Pointer, v float64) { *((*float64)(ptr)) = v }}
	}
	return nil
}

type tolerateEmptyArrayDecoder struct {
	valDecoder jsoniter.ValDecoder
}

func (d *tolerateEmptyArrayDecoder) Decode(ptr unsafe.Pointer, iter *jsoniter.Iterator) {
	if iter.WhatIsNext() == jsoniter.ArrayValue {
		iter.Skip()
		newIter := iter.Pool().BorrowIterator([]byte("{}"))
		defer iter.Pool().ReturnIterator(newIter)
		d.valDecoder.Decode(ptr, newIter)
		return
	}
	d.valDecoder.Decode(ptr, iter)
}

type fuzzyStringDecoder struct{}

func (d *fuzzyStringDecoder) Decode(ptr unsafe.Pointer, iter *jsoniter.Iterator) {
	switch iter.WhatIsNext() {
	case jsoniter.NumberValue:
		var num stdjson.Number
		iter.ReadVal(&num)
		*((*string)(ptr)) = string(num)
	case jsoniter.StringValue:
		*((*string)(ptr)) = iter.ReadString()
	case jsoniter.NilValue:
		iter.Skip()
		*((*string)(ptr)) = ""
	default:
		iter.ReportError("fuzzyStringDecoder", "not number or string")
	}
}

func readFuzzyScalarString(iter *jsoniter.Iterator) (string, bool) {
	switch iter.WhatIsNext() {
	case jsoniter.NumberValue:
		var num stdjson.Number
		iter.ReadVal(&num)
		return string(num), true
	case jsoniter.StringValue:
		return strings.TrimSpace(iter.ReadString()), true
	case jsoniter.BoolValue:
		if iter.ReadBool() {
			return "1", true
		}
		return "0", true
	case jsoniter.NilValue:
		iter.Skip()
		return "0", true
	default:
		return "", false
	}
}

type fuzzyIntDecoder struct {
	bitSize int
	set     func(ptr unsafe.Pointer, v int64)
}

func (d *fuzzyIntDecoder) Decode(ptr unsafe.Pointer, iter *jsoniter.Iterator) {
	str, ok := readFuzzyScalarString(iter)
	if !ok {
		iter.ReportError("fuzzyIntDecoder", "not number or string")
		return
	}
	if str == "" {
		d.set(ptr, 0)
		return
	}
	if v, err := strconv.ParseInt(str, 10, d.bitSize); err == nil {
		d.set(ptr, v)
		return
	}
	f, err := strconv.ParseFloat(str, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		iter.ReportError("fuzzyIntDecoder", "invalid integer: "+str)
		return
	}
	minV := -math.Ldexp(1, d.bitSize-1)
	maxExclusive := math.Ldexp(1, d.bitSize-1)
	if f < minV || f >= maxExclusive {
		iter.ReportError("fuzzyIntDecoder", "integer out of range: "+str)
		return
	}
	d.set(ptr, int64(f))
}

type fuzzyUintDecoder struct {
	bitSize int
	set     func(ptr unsafe.Pointer, v uint64)
}

func (d *fuzzyUintDecoder) Decode(ptr unsafe.Pointer, iter *jsoniter.Iterator) {
	str, ok := readFuzzyScalarString(iter)
	if !ok {
		iter.ReportError("fuzzyUintDecoder", "not number or string")
		return
	}
	if str == "" {
		d.set(ptr, 0)
		return
	}
	if v, err := strconv.ParseUint(str, 10, d.bitSize); err == nil {
		d.set(ptr, v)
		return
	}
	f, err := strconv.ParseFloat(str, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
		iter.ReportError("fuzzyUintDecoder", "invalid unsigned integer: "+str)
		return
	}
	maxExclusive := math.Ldexp(1, d.bitSize)
	if f >= maxExclusive {
		iter.ReportError("fuzzyUintDecoder", "unsigned integer out of range: "+str)
		return
	}
	d.set(ptr, uint64(f))
}

type fuzzyFloatDecoder struct {
	bitSize int
	set     func(ptr unsafe.Pointer, v float64)
}

func (d *fuzzyFloatDecoder) Decode(ptr unsafe.Pointer, iter *jsoniter.Iterator) {
	str, ok := readFuzzyScalarString(iter)
	if !ok {
		iter.ReportError("fuzzyFloatDecoder", "not number or string")
		return
	}
	if str == "" {
		d.set(ptr, 0)
		return
	}
	v, err := strconv.ParseFloat(str, d.bitSize)
	if err != nil {
		iter.ReportError("fuzzyFloatDecoder", "invalid float: "+str)
		return
	}
	d.set(ptr, v)
}

var json = jsoniter.Config{
	EscapeHTML:             true,
	SortMapKeys:            true,
	ValidateJsonRawMessage: true,
}.Froze()

func init() {
	json.RegisterExtension(&timeExtension{})
	// 仅在包私有 json 实例上容忍字符串和数字互转，不污染全局 jsoniter
	json.RegisterExtension(&fuzzyExtension{})
}

func ToJson(obj interface{}) (string, errors.AppError) {
	bs, err := json.Marshal(obj)
	if err != nil {
		return "", errors.NewAppErrorByExistError(errors.JsonEncodeFail, err)
	}
	return string(bs), nil
}

func ToJsonCtx(ctx context.Context, obj interface{}) (string, errors.AppError) {
	bs, err := json.Marshal(obj)
	if err != nil {
		log.ErrorCtx2(ctx, err, "json encode fail.")
		return "", errors.NewAppErrorByExistError(errors.JsonEncodeFail, err)
	}
	return string(bs), nil
}

func ToJsonIgnoreError(obj interface{}) string {
	jstr, _ := ToJson(obj)
	return jstr
}

func FromJson(jsonStr string, obj interface{}) errors.AppError {
	err := json.Unmarshal([]byte(jsonStr), obj)
	if err != nil {
		return errors.NewAppErrorByExistError(errors.JsonDecodeFail, err)
	}
	return nil
}

func FromJsonCtx(ctx context.Context, jsonStr string, obj interface{}) errors.AppError {
	err := json.Unmarshal([]byte(jsonStr), obj)
	if err != nil {
		log.ErrorCtx2(ctx, err, "json decode fail.")
		return errors.NewAppErrorByExistError(errors.JsonDecodeFail, err)
	}
	return nil
}
