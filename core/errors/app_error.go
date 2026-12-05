package errors

import (
	"fmt"
	"sync"

	pkgErrors "github.com/pkg/errors"
)

var (
	_codesMu sync.Mutex
	_codes   = make(map[int]ResultCode)
)

// ResultCode 调用返回状态
type ResultCode struct {
	code int

	message string

	formattedMsg string

	args []interface{}

	error error
}

// https://github.com/pkg/errors/blob/master/errors.go

// AppError Application Error interface
type AppError interface {
	Error() string

	Code() int

	Message() string

	GetError() error

	GetMessage() string

	Args() []interface{}
}

func (rc *ResultCode) Error() string {
	if rc == nil {
		return ""
	}
	if rc.error == nil {
		return rc.Message()
	}
	return rc.error.Error()
}

// Code 返回状态编号
func (rc *ResultCode) Code() int {
	if rc == nil {
		return 0
	}
	return rc.code
}

// Message 返回状态信息
func (rc *ResultCode) Message() string {
	if rc == nil {
		return ""
	}
	if rc.formattedMsg != "" {
		return rc.formattedMsg
	}
	if rc.args == nil || len(rc.args) == 0 {
		return rc.message
	}
	return fmt.Sprintf(rc.message, rc.args...)
}

// GetMessage 返回error
func (rc *ResultCode) GetMessage() string {
	if rc == nil {
		return ""
	}
	return rc.message
}

// GetError 返回error
func (rc *ResultCode) GetError() error {
	if rc == nil {
		return nil
	}
	return rc.error
}

// Unwrap 支持标准库 errors.Is / errors.As / errors.Unwrap 解包底层错误
func (rc *ResultCode) Unwrap() error {
	if rc == nil {
		return nil
	}
	return rc.error
}

// Args 返回error的Args
func (rc *ResultCode) Args() []interface{} {
	if rc == nil {
		return nil
	}
	return rc.args
}

// SetCode 不开放  code readonly
// func (rc *ResultCode) SetCode(code int) {
// 	rc.code = code
// }

// SetMessage 不开放  message readonly
// func (rc *ResultCode) SetMessage(message string) {
// 	rc.message = message
// }

// NewResultCode 创建新的resultCode，code编号不允许与已有的重复，一般启动初始化时调用
func NewResultCode(code int, message string) ResultCode {
	if code < 0 {
		panic(fmt.Sprintf("result code: code %d must greater than zero", code))
	}
	_codesMu.Lock()
	defer _codesMu.Unlock()
	if _, ok := _codes[code]; ok {
		panic(fmt.Sprintf("result code: %d already exist", code))
	}

	rci := ResultCode{
		code:    code,
		message: message,
	}
	_codes[code] = rci
	return rci
}

// NewResultCodeIgnoreDuplicate 创建新的resultCode 允许code重复，运行时调用
func NewResultCodeIgnoreDuplicate(code int, message string, args ...interface{}) ResultCode {
	rci := ResultCode{
		code:    code,
		message: message,
		args:    args,
	}
	return rci
}

// NewAppErrorByExistError 基于error创建应用错误，如果error为nil，则返回nil
func NewAppErrorByExistError(rc ResultCode, err error, args ...interface{}) AppError {
	if err == nil {
		return nil
	}
	usedArgs := rc.args
	if len(args) > 0 {
		usedArgs = args
	}
	baseMsg := rc.message
	if len(usedArgs) > 0 {
		baseMsg = fmt.Sprintf(rc.message, usedArgs...)
	}
	fullMsg := baseMsg + "; err:" + err.Error()
	return &ResultCode{
		code:         rc.code,
		message:      rc.message,
		formattedMsg: fullMsg,
		args:         usedArgs,
		error:        pkgErrors.Wrap(err, fullMsg),
	}
}

func NewAppError(rc ResultCode, args ...interface{}) AppError {
	rcc := &ResultCode{
		code:    rc.code,
		message: rc.message,
		args:    args,
	}
	if len(args) > 0 {
		rcc.error = pkgErrors.New(fmt.Sprintf(rc.message, args...))
		return rcc
	}
	if len(rc.args) > 0 {
		rcc.args = rc.args
		rcc.error = pkgErrors.New(fmt.Sprintf(rc.message, rc.args...))
		return rcc
	}
	rcc.error = pkgErrors.New(rc.message)
	return rcc
}
