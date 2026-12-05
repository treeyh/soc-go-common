package errors

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewSystemError(t *testing.T) {
	const testCode = 932141231
	t.Cleanup(func() {
		_codesMu.Lock()
		delete(_codes, testCode)
		_codesMu.Unlock()
	})
	TestResultCode := NewResultCode(testCode, "test %s")
	se := NewAppError(TestResultCode, "params")
	fmt.Println(fmt.Sprintf("%s", se))
	fmt.Println(fmt.Sprintf("%q", se))

	fmt.Println(reflect.TypeOf(se))
	fmt.Println(reflect.TypeOf(se).String())
	fmt.Println("=============")
	fmt.Println(reflect.TypeOf(TestResultCode))
	fmt.Println(reflect.TypeOf(TestResultCode).String())
	fmt.Println(reflect.TypeOf(TestResultCode).Name())

	est := fmt.Sprintf("%+v", se.GetError())
	fmt.Println(est)

	ess := strings.Split(est, "\n\t")
	fmt.Println(len(ess))
	for _, v := range ess {
		fmt.Println(v)
	}

	assert.Equal(t, se.Message(), "test params", "errors NewAppError not equal one:%s  other:%s.", se.Message(), "test params")

	se2 := NewAppError(TestResultCode, "test")
	assert.Equal(t, se2.Message(), "test test", "errors NewAppError not equal one:%s  other:%s.", se2.Message(), "test test")

	se3 := NewAppErrorByExistError(TestResultCode, errors.New("errors"), "err")

	fmt.Println(se3.Error())
	fmt.Println(se3.GetError().Error())

	assert.Equal(t, se3.Error(), "test err; err:errors: errors")
}

type testCustomError struct {
	msg string
}

func (e *testCustomError) Error() string {
	return e.msg
}

type testOtherError struct {
	code int
}

func (e *testOtherError) Error() string {
	return fmt.Sprintf("other:%d", e.code)
}

func TestAs(t *testing.T) {
	origin := &testCustomError{msg: "boom"}
	wrapped := fmt.Errorf("wrap: %w", origin)

	var matched *testCustomError
	assert.True(t, As(wrapped, &matched))
	if assert.NotNil(t, matched) {
		assert.Equal(t, "boom", matched.msg)
	}

	var unmatched *testOtherError
	assert.False(t, As(wrapped, &unmatched))
	assert.Nil(t, unmatched)

	var nilMatched *testCustomError
	assert.False(t, As(nil, &nilMatched))
	assert.Nil(t, nilMatched)
}

func TestResultCodeErrorNilSafe(t *testing.T) {
	rc := RedisOperationFail
	assert.NotPanics(t, func() {
		assert.Equal(t, rc.Message(), rc.Error())
	})

	rcWithArgs := NewResultCodeIgnoreDuplicate(999999, "hello %s", "world")
	assert.NotPanics(t, func() {
		assert.Equal(t, "hello world", rcWithArgs.Error())
	})

	var nilRC *ResultCode
	assert.NotPanics(t, func() {
		assert.Equal(t, "", nilRC.Error())
		assert.Equal(t, 0, nilRC.Code())
		assert.Equal(t, "", nilRC.Message())
		assert.Equal(t, "", nilRC.GetMessage())
		assert.Nil(t, nilRC.GetError())
		assert.Nil(t, nilRC.Args())
		assert.Nil(t, nilRC.Unwrap())
	})
}

func TestAppErrorUnwrapIsAs(t *testing.T) {
	cause := &testCustomError{msg: "root cause"}
	appErr := NewAppErrorByExistError(DbOperationFail, cause)

	assert.True(t, Is(appErr, cause))
	assert.True(t, errors.Is(appErr, cause))

	var target *testCustomError
	assert.True(t, As(appErr, &target))
	if assert.NotNil(t, target) {
		assert.Equal(t, "root cause", target.msg)
	}

	assert.NotNil(t, Unwrap(appErr))

	var nilRC *ResultCode
	assert.Nil(t, nilRC.Unwrap())
}

func TestNewAppErrorByExistErrorPreservesArgsAndAvoidsDoubleSprintf(t *testing.T) {
	rc := NewResultCodeIgnoreDuplicate(888001, "param %s invalid")
	cause := errors.New("100% failed")
	appErr := NewAppErrorByExistError(rc, cause, "email")

	assert.Equal(t, []interface{}{"email"}, appErr.Args())
	assert.Equal(t, "param email invalid; err:100% failed", appErr.Message())
	assert.Equal(t, "param %s invalid", appErr.GetMessage())

	assert.Nil(t, NewAppErrorByExistError(rc, nil))

	preset := NewResultCodeIgnoreDuplicate(888002, "field %s missing", "token")
	presetErr := NewAppErrorByExistError(preset, cause)
	assert.Equal(t, []interface{}{"token"}, presetErr.Args())
	assert.Equal(t, "field token missing; err:100% failed", presetErr.Message())
}

func TestNewResultCodeConcurrentSafe(t *testing.T) {
	const base = 770000
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			code := base + i
			rc := NewResultCode(code, fmt.Sprintf("concurrent-%d", i))
			assert.Equal(t, code, rc.Code())
		}()
	}
	wg.Wait()
	t.Cleanup(func() {
		_codesMu.Lock()
		for i := 0; i < 32; i++ {
			delete(_codes, base+i)
		}
		_codesMu.Unlock()
	})
}
