package json

import (
	"context"
	"time"
	"unsafe"

	jsoniter "github.com/json-iterator/go"
	jsonextra "github.com/json-iterator/go/extra"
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
	if typ.String() == "time.Time" {
		return &TimeEncoder{}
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
	if str == "" {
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

var json = jsoniter.Config{
	EscapeHTML:             true,
	SortMapKeys:            true,
	ValidateJsonRawMessage: true,
}.Froze()

func init() {
	json.RegisterExtension(&timeExtension{})

	// 容忍字符串和数字互转
	jsonextra.RegisterFuzzyDecoders()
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
