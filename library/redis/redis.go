package redis

import (
	"context"
	"fmt"
	"math/rand"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SkyAPM/go2sky"
	"github.com/mediocregopher/radix/v3"
	"github.com/treeyh/soc-go-common/core/errors"
	"github.com/treeyh/soc-go-common/core/logger"
	"github.com/treeyh/soc-go-common/core/utils/times"
	"github.com/treeyh/soc-go-common/library/tracing"
	v3 "skywalking.apache.org/repo/goapi/collect/language/agent/v3"
)

const (
	_LockDistributedLua = "local v;" +
		"v = redis.call('setnx',KEYS[1],ARGV[1]);" +
		"if tonumber(v) == 1 then\n" +
		"    redis.call('expire',KEYS[1],ARGV[2])\n" +
		"end\n" +
		"return v"

	_UnLockDistributedLua = "if redis.call('get',KEYS[1]) == ARGV[1]\n" +
		"then\n" +
		"    return redis.call('del',KEYS[1])\n" +
		"else\n" +
		"    return 0\n" +
		"end"

	_SetBitExLua = "local v = redis.call('setbit', KEYS[1], ARGV[1], ARGV[2])\n" +
		"redis.call('expire', KEYS[1], ARGV[3])\n" +
		"return v"

	_DistributedTimeOut = 4
	_DistributedSuccess = 1

	_MasterConfigName = "master"
)

var (
	_LockDistributedLuaScript   = radix.NewEvalScript(1, _LockDistributedLua)
	_UnLockDistributedLuaScript = radix.NewEvalScript(1, _UnLockDistributedLua)
	_SetBitExLuaScript          = radix.NewEvalScript(1, _SetBitExLua)

	_initLock    sync.RWMutex
	_redisCaches = make(map[string]*RedisProxy)

	log = logger.Logger()
)

type RedisProxy struct {
	name string
	peer string
}

func (rp *RedisProxy) ZAdd(ctx context.Context, key string, score float64, value string) errors.AppError {

	return rp.do(ctx, radix.Cmd(nil, "zadd", key, strconv.FormatFloat(score, 'f', 10, 64), value))
}

func (rp *RedisProxy) SetEx(ctx context.Context, key string, value string, ex int) errors.AppError {
	return rp.do(ctx, radix.Cmd(nil, "setex", key, strconv.Itoa(ex), value))
}

func (rp *RedisProxy) Set(ctx context.Context, key string, value string) errors.AppError {
	return rp.do(ctx, radix.Cmd(nil, "set", key, value))
}

func (rp *RedisProxy) MSet(ctx context.Context, fieldValue map[string]string) errors.AppError {
	if len(fieldValue) <= 0 {
		return nil
	}
	args := make([]string, 0, len(fieldValue)*2)
	for k, v := range fieldValue {
		args = append(append(args, k), v)
	}

	return rp.do(ctx, radix.Cmd(nil, "mset", args...))
}

func (rp *RedisProxy) Get(ctx context.Context, key string) (string, errors.AppError) {
	var result string
	err := rp.do(ctx, radix.Cmd(&result, "get", key))

	if err != nil {
		return "", err
	}
	return result, nil
}

func (rp *RedisProxy) MGet(ctx context.Context, keys ...string) ([]string, errors.AppError) {
	ls := make([]string, len(keys))
	if len(keys) <= 0 {
		return ls, nil
	}

	err := rp.do(ctx, radix.Cmd(&ls, "mget", keys...))

	if err != nil {
		return nil, err
	}
	return ls, nil
}

func (rp *RedisProxy) Del(ctx context.Context, keys ...string) (int, errors.AppError) {
	if len(keys) == 0 {
		return 0, nil
	}
	var result int
	err := rp.do(ctx, radix.Cmd(&result, "Del", keys...))
	return result, err
}

func (rp *RedisProxy) Incrby(ctx context.Context, key string, v int64) (int64, errors.AppError) {

	var result int64
	err := rp.do(ctx, radix.Cmd(&result, "INCRBY", key, strconv.FormatInt(v, 10)))
	return result, err
}

func (rp *RedisProxy) Decrby(ctx context.Context, key string, v int64) (int64, errors.AppError) {

	var result int64
	err := rp.do(ctx, radix.Cmd(&result, "DECRBY", key, strconv.FormatInt(v, 10)))
	return result, err
}

func (rp *RedisProxy) Exist(ctx context.Context, key string) (bool, errors.AppError) {

	var result int64
	err := rp.do(ctx, radix.Cmd(&result, "EXISTS", key))
	return result == 1, err
}

func (rp *RedisProxy) Scan(ctx context.Context, index int64, match string, count int) (int64, []string, errors.AppError) {

	if match == "" {
		match = "*"
	}
	if count <= 0 || count > 200 {
		count = 30
	}
	var result []interface{}
	err := rp.do(ctx, radix.Cmd(&result, "SCAN", strconv.FormatInt(index, 10), "MATCH", match, "COUNT", strconv.Itoa(count)))

	if err != nil {
		return 0, nil, err
	}
	if len(result) != 2 {
		return 0, nil, nil
	}

	idxBytes, ok := result[0].([]byte)
	if !ok {
		return 0, nil, errors.NewAppError(errors.RedisOperationFail)
	}
	nextIndex, err1 := strconv.ParseInt(string(idxBytes), 10, 64)
	if err1 != nil {
		return 0, nil, errors.NewAppErrorByExistError(errors.RedisOperationFail, err1)
	}

	keyInts, ok := result[1].([]interface{})
	if !ok {
		return 0, nil, errors.NewAppError(errors.RedisOperationFail)
	}
	keys := make([]string, 0, len(keyInts))
	for _, v := range keyInts {
		if b, ok := v.([]byte); ok {
			keys = append(keys, string(b))
		} else if v != nil {
			keys = append(keys, fmt.Sprint(v))
		}
	}

	return nextIndex, keys, nil
}

func (rp *RedisProxy) Expire(ctx context.Context, key string, expire int) (bool, errors.AppError) {
	var result int64
	err := rp.do(ctx, radix.Cmd(&result, "EXPIRE", key, strconv.Itoa(expire)))
	return result == 1, err
}

func (rp *RedisProxy) TryGetDistributedLock(ctx context.Context, key string, v string, timeOut int) (bool, errors.AppError) {
	end := times.GetNowMillisecond() + _DistributedTimeOut*1000
	tout := _DistributedTimeOut
	if timeOut > 0 {
		tout = timeOut
	}
	for times.GetNowMillisecond() <= end {
		if ctx != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return false, errors.NewAppErrorByExistError(errors.RedisLockGetFail, ctxErr)
			}
		}
		var result int64
		err := rp.do(ctx, _LockDistributedLuaScript.Cmd(&result, key, v, strconv.Itoa(tout)))
		if err != nil {
			return false, err
		}
		if result == _DistributedSuccess {
			return true, nil
		}
		sleepDur := time.Duration(80+rand.Int31n(30)) * time.Millisecond
		if ctx == nil {
			time.Sleep(sleepDur)
			continue
		}
		timer := time.NewTimer(sleepDur)
		select {
		case <-ctx.Done():
			timer.Stop()
			return false, errors.NewAppErrorByExistError(errors.RedisLockGetFail, ctx.Err())
		case <-timer.C:
		}
	}

	return false, nil
}

func (rp *RedisProxy) ReleaseDistributedLock(ctx context.Context, key string, v string) (bool, errors.AppError) {
	var result int64
	err := rp.do(ctx, _UnLockDistributedLuaScript.Cmd(&result, key, v))

	if err != nil {
		return false, err
	}
	return result == _DistributedSuccess, nil
}

func (rp *RedisProxy) HGet(ctx context.Context, key, field string) (string, errors.AppError) {
	var result string
	err := rp.do(ctx, radix.FlatCmd(&result, "HGET", key, field))

	if err != nil {
		return "", err
	}
	return result, nil
}

func (rp *RedisProxy) HSet(ctx context.Context, key, field, value string) errors.AppError {
	var result string
	return rp.do(ctx, radix.FlatCmd(&result, "HSET", key, field, value))
}

func (rp *RedisProxy) HDel(ctx context.Context, key string, fields ...interface{}) (int64, errors.AppError) {
	if len(fields) == 0 {
		return 0, nil
	}
	var result int64
	err := rp.do(ctx, radix.FlatCmd(&result, "HDEL", key, fields...))

	if err != nil {
		return 0, err
	}

	return result, nil
}

func (rp *RedisProxy) HExists(ctx context.Context, key, field string) (bool, errors.AppError) {
	var result int64
	err := rp.do(ctx, radix.FlatCmd(&result, "HEXISTS", key, field))

	if err != nil {
		return false, err
	}
	return result == 1, nil
}

func flattenHMGetFields(fields []interface{}) []string {
	keys := make([]string, 0, len(fields))
	for _, f := range fields {
		switch v := f.(type) {
		case string:
			keys = append(keys, v)
		case []string:
			keys = append(keys, v...)
		case []interface{}:
			keys = append(keys, flattenHMGetFields(v)...)
		default:
			if f == nil {
				keys = append(keys, "")
			} else {
				keys = append(keys, fmt.Sprint(f))
			}
		}
	}
	return keys
}

func (rp *RedisProxy) HMGet(ctx context.Context, key string, fields ...interface{}) (map[string]string, errors.AppError) {
	result := make(map[string]string)
	keys := flattenHMGetFields(fields)
	if len(keys) <= 0 {
		return result, nil
	}

	cmdArgs := make([]string, 0, len(keys)+1)
	cmdArgs = append(cmdArgs, key)
	cmdArgs = append(cmdArgs, keys...)

	var rs []string
	err := rp.do(ctx, radix.Cmd(&rs, "HMGET", cmdArgs...))

	if err != nil {
		return result, err
	}
	if rs == nil {
		return result, nil
	}

	for i, data := range rs {
		if i >= len(keys) {
			break
		}
		result[keys[i]] = data
	}
	return result, nil
}

func (rp *RedisProxy) HMSet(ctx context.Context, key string, fieldValue map[string]string) errors.AppError {
	if len(fieldValue) <= 0 {
		return nil
	}
	args := make([]interface{}, 0)
	for k, v := range fieldValue {
		args = append(append(args, k), v)
	}

	return rp.do(ctx, radix.FlatCmd(nil, "HMSET", key, args...))
}

func (rp *RedisProxy) SetBit(ctx context.Context, key string, offset int, value int, ex int) errors.AppError {
	if ex > 0 {
		return rp.do(ctx, _SetBitExLuaScript.Cmd(nil, key, strconv.Itoa(offset), strconv.Itoa(value), strconv.Itoa(ex)))
	}
	return rp.do(ctx, radix.Cmd(nil, "SETBIT", key, strconv.Itoa(offset), strconv.Itoa(value)))
}

func (rp *RedisProxy) GetBit(ctx context.Context, key string, offset int) (int, errors.AppError) {
	var result int
	err := rp.do(ctx, radix.Cmd(&result, "GETBIT", key, strconv.Itoa(offset)))

	return result, err
}

func (rp *RedisProxy) BitCount(ctx context.Context, key string) (int, errors.AppError) {
	var result int
	err := rp.do(ctx, radix.Cmd(&result, "BITCOUNT", key))

	return result, err
}

func (rp *RedisProxy) BitFieldGetU(ctx context.Context, key string, num int, start int) (int64, errors.AppError) {
	if num <= 0 || num > 63 {
		return 0, errors.NewAppError(errors.ParamError, "num 必须在 1 到 63 之间")
	}
	if start < 0 {
		return 0, errors.NewAppError(errors.ParamError, "start 不能小于0")
	}

	var result []int64
	err := rp.do(ctx, radix.FlatCmd(&result, "BITFIELD", key, "GET", "u"+strconv.Itoa(num), start))

	if err != nil {
		return 0, err
	}
	if len(result) == 0 {
		return 0, nil
	}
	return result[0], nil
}

func (rp *RedisProxy) Pool() *redisPool {
	return GetRedisPool(rp.name)
}

func (rp RedisProxy) IsEmpty() bool {
	return reflect.DeepEqual(rp, RedisProxy{})
}

func (rp *RedisProxy) do(ctx context.Context, a radix.Action) errors.AppError {

	pool := rp.Pool()

	var redisSpan go2sky.Span
	var err error
	if pool.tracer != nil {
		// sky walking span
		opName := strings.Join(a.Keys(), " ")
		if opName == "" {
			opName = "redis"
		}
		spanCtx := ctx
		if spanCtx == nil {
			spanCtx = context.Background()
		}
		peer := pool.addr + ":" + strconv.Itoa(pool.database)
		redisSpan, err = pool.tracer.CreateExitSpan(spanCtx, opName, peer, func(key, value string) error {
			return nil
		})
		if err != nil {
			log.ErrorCtx2(ctx, err, errors.SkyWalkingSpanNotInit.Message())
		} else if redisSpan != nil {
			redisSpan.SetComponent(tracing.RadixComponent)
			redisSpan.SetSpanLayer(v3.SpanLayer_Cache)
			redisSpan.Tag("cache.type", "redis")
			redisSpan.Tag("cache.addr", pool.addr)
			defer redisSpan.End()
		}
	}

	err1 := pool.pool.Do(a)
	if err1 != nil {
		if redisSpan != nil {
			redisSpan.Error(time.Now(), "error", err1.Error())
		}
		log.ErrorCtx2(ctx, err1, errors.RedisOperationFail.Message())
		return errors.NewAppErrorByExistError(errors.RedisOperationFail, err1)
	}

	return nil
}

// GetProxy get default redis oper proxy
func GetProxy() *RedisProxy {
	return GetProxyByName(_MasterConfigName)
}

// GetProxyByName get redis oper proxy
func GetProxyByName(name string) *RedisProxy {
	_initLock.RLock()
	if v, ok := _redisCaches[name]; ok {
		_initLock.RUnlock()
		return v
	}
	_initLock.RUnlock()

	_initLock.Lock()
	defer _initLock.Unlock()
	if v, ok := _redisCaches[name]; ok {
		return v
	}

	redisProxy := &RedisProxy{
		name: name,
	}
	_redisCaches[name] = redisProxy
	return redisProxy
}
