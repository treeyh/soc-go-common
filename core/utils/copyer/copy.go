package copyer

import (
	"context"
	"reflect"

	// https://github.com/jinzhu/copier
	"github.com/jinzhu/copier"
	"github.com/treeyh/soc-go-common/core/errors"
	"github.com/treeyh/soc-go-common/core/logger"
)

func isNilSource(source interface{}) bool {
	if source == nil {
		return true
	}
	rv := reflect.ValueOf(source)
	switch rv.Kind() {
	case reflect.Ptr, reflect.Interface, reflect.Slice, reflect.Map:
		return rv.IsNil()
	}
	return false
}

func Copy(ctx context.Context, source interface{}, target interface{}) errors.AppError {
	if isNilSource(source) {
		return nil
	}

	err := copier.Copy(target, source)
	if err != nil {
		logger.Logger().ErrorCtx(ctx, err)
		return errors.NewAppErrorByExistError(errors.ObjectCopyFail, err)
	}
	return nil
}

func CopyList(ctx context.Context, source interface{}, target interface{}) errors.AppError {
	if isNilSource(source) {
		return nil
	}

	err := copier.Copy(target, source)
	if err != nil {
		logger.Logger().ErrorCtx(ctx, err)
		return errors.NewAppErrorByExistError(errors.ObjectCopyFail, err)
	}
	return nil
}
