package redis

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SkyAPM/go2sky"
	"github.com/mediocregopher/radix/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/treeyh/soc-go-common/core/config"
	"github.com/treeyh/soc-go-common/core/errors"
)

type captureReporter struct {
	mu    sync.Mutex
	spans []go2sky.ReportedSpan
}

func (r *captureReporter) Boot(service string, serviceInstance string, cdsWatchers []go2sky.AgentConfigChangeWatcher) {
}

func (r *captureReporter) Send(spans []go2sky.ReportedSpan) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.spans = append(r.spans, spans...)
}

func (r *captureReporter) Close() {}

func (r *captureReporter) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.spans)
}

// startMockRedisServer 启动极简本地 RESP 服务端用于离线单测
func startMockRedisServer(t *testing.T, reply func(cmd string) string) (string, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				reader := bufio.NewReader(c)
				for {
					line, err := reader.ReadString('\n')
					if err != nil {
						return
					}
					if !strings.HasPrefix(line, "*") {
						continue
					}
					var argc int
					if _, err := fmt.Sscanf(strings.TrimSpace(line), "*%d", &argc); err != nil {
						return
					}
					args := make([]string, 0, argc)
					for i := 0; i < argc; i++ {
						lenLine, err := reader.ReadString('\n')
						if err != nil {
							return
						}
						var argLen int
						if _, err := fmt.Sscanf(strings.TrimSpace(lenLine), "$%d", &argLen); err != nil || argLen < 0 {
							return
						}
						buf := make([]byte, argLen+2)
						if _, err := io.ReadFull(reader, buf); err != nil {
							return
						}
						args = append(args, string(buf[:argLen]))
					}
					cmd := ""
					if len(args) > 0 {
						cmd = strings.ToUpper(args[0])
					}
					if _, err := c.Write([]byte(reply(cmd))); err != nil {
						return
					}
				}
			}(conn)
		}
	}()

	return ln.Addr().String(), func() { _ = ln.Close() }
}

func TestGetProxyByNameConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				name := fmt.Sprintf("concurrent_redis_proxy_%d_%d", i, j)
				p := GetProxyByName(name)
				assert.NotNil(t, p)
				assert.Equal(t, name, p.name)
			}
		}()
	}
	wg.Wait()
}

func TestRedisDoTracingAndErrorNoPanic(t *testing.T) {
	addr, closeServer := startMockRedisServer(t, func(cmd string) string {
		switch cmd {
		case "SCAN":
			return "*2\r\n$1\r\n0\r\n*0\r\n"
		case "GET":
			return "-ERR simulated failure\r\n"
		default:
			return "+OK\r\n"
		}
	})
	defer closeServer()

	pool, err := radix.NewPool("tcp", addr, 2)
	require.NoError(t, err)
	defer pool.Close()

	rep := &captureReporter{}
	tracer, err := go2sky.NewTracer("test-redis-service", go2sky.WithReporter(rep))
	require.NoError(t, err)

	poolName := "unit_test_tracing_pool"
	poolMutex.Lock()
	redisPools[poolName] = &redisPool{
		name:     poolName,
		pool:     pool,
		tracer:   tracer,
		addr:     addr,
		database: 0,
	}
	poolMutex.Unlock()
	t.Cleanup(func() {
		poolMutex.Lock()
		delete(redisPools, poolName)
		poolMutex.Unlock()
	})

	proxy := GetProxyByName(poolName)

	// 1. 开启 tracing 时执行 SCAN（a.Keys() 为空），不应因 opName 为空导致 nil span panic，且应正常上报 span
	assert.NotPanics(t, func() {
		next, keys, appErr := proxy.Scan(context.Background(), 0, "*", 10)
		assert.Nil(t, appErr)
		assert.Equal(t, int64(0), next)
		assert.Empty(t, keys)
	})
	assert.Eventually(t, func() bool {
		return rep.count() >= 1
	}, time.Second, 5*time.Millisecond)

	// 2. 开启 tracing 且传入 nil ctx，应兜底使用 context.Background() 正常上报 span 而不 panic
	beforeNilCtx := rep.count()
	assert.NotPanics(t, func() {
		appErr := proxy.Set(nil, "k1", "v1")
		assert.Nil(t, appErr)
	})
	assert.Eventually(t, func() bool {
		return rep.count() >= beforeNilCtx+1
	}, time.Second, 5*time.Millisecond)

	// 3. Redis 命令返回错误时，不应 panic，且正确返回 RedisOperationFail
	assert.NotPanics(t, func() {
		_, appErr := proxy.Get(context.Background(), "err_key")
		if assert.NotNil(t, appErr) {
			assert.Equal(t, errors.RedisOperationFail.Code(), appErr.Code())
		}
	})
}

func TestRedisPoolReadTimeoutNotOverwrittenByMaxIdleTimeout(t *testing.T) {
	// 启动一个接收连接、响应 SELECT 但故意挂起 GET 请求 5 秒的本地假 Redis
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer ln.Close()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				reader := bufio.NewReader(c)
				for {
					line, err := reader.ReadString('\n')
					if err != nil {
						return
					}
					if !strings.HasPrefix(line, "*") {
						continue
					}
					var argc int
					if _, err := fmt.Sscanf(strings.TrimSpace(line), "*%d", &argc); err != nil {
						return
					}
					args := make([]string, 0, argc)
					for i := 0; i < argc; i++ {
						lenLine, err := reader.ReadString('\n')
						if err != nil {
							return
						}
						var argLen int
						if _, err := fmt.Sscanf(strings.TrimSpace(lenLine), "$%d", &argLen); err != nil || argLen < 0 {
							return
						}
						buf := make([]byte, argLen+2)
						if _, err := io.ReadFull(reader, buf); err != nil {
							return
						}
						args = append(args, string(buf[:argLen]))
					}
					cmd := strings.ToUpper(args[0])
					if cmd == "GET" {
						// 模拟慢请求挂起 4 秒
						time.Sleep(4 * time.Second)
						_, _ = c.Write([]byte("$2\r\nok\r\n"))
						return
					}
					_, _ = c.Write([]byte("+OK\r\n"))
				}
			}(conn)
		}
	}()

	host, portStr, err := net.SplitHostPort(ln.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(portStr)
	require.NoError(t, err)

	poolName := "timeout_verify_pool"
	InitRedisPool(map[string]config.RedisConfig{
		poolName: {
			Host:           host,
			Port:           port,
			PoolSize:       1,
			ConnectTimeout: 1,
			ReadTimeout:    1,  // 明确配置读超时 1s
			WriteTimeout:   1,
			MaxIdleTimeout: 10, // 若被 DialTimeout(10s) 覆盖，GET 会等 4s 才返回而不是 1s 超时！
		},
	})
	t.Cleanup(func() {
		poolMutex.Lock()
		if p, ok := redisPools[poolName]; ok && p != nil && p.pool != nil {
			_ = p.pool.Close()
		}
		delete(redisPools, poolName)
		poolMutex.Unlock()
	})

	start := time.Now()
	_, appErr := GetProxyByName(poolName).Get(context.Background(), "slow_key")
	elapsed := time.Since(start)
	assert.NotNil(t, appErr, "GET must fail with read timeout instead of waiting 4s")
	assert.Less(t, elapsed, 2500*time.Millisecond, "ReadTimeout=1s must not be overwritten by MaxIdleTimeout=10s")
}

func TestRedisHMGetBitFieldAndPoolConcurrencyNoPanic(t *testing.T) {
	addr, closeServer := startMockRedisServer(t, func(cmd string) string {
		switch cmd {
		case "HMGET":
			return "*2\r\n$2\r\nv1\r\n$2\r\nv2\r\n"
		case "BITFIELD":
			return "*0\r\n"
		default:
			return "+OK\r\n"
		}
	})
	defer closeServer()

	pool, err := radix.NewPool("tcp", addr, 2)
	require.NoError(t, err)
	defer pool.Close()

	poolName := "safety_redis_pool"
	poolMutex.Lock()
	redisPools[poolName] = &redisPool{name: poolName, pool: pool, addr: addr}
	poolMutex.Unlock()
	t.Cleanup(func() {
		poolMutex.Lock()
		delete(redisPools, poolName)
		poolMutex.Unlock()
	})

	proxy := GetProxyByName(poolName)

	// 1. HMGet 传入非 string 参数或 []string 切片均不应 panic
	assert.NotPanics(t, func() {
		res, appErr := proxy.HMGet(context.Background(), "hkey", 101, 202)
		assert.Nil(t, appErr)
		assert.Equal(t, map[string]string{"101": "v1", "202": "v2"}, res)
	})
	assert.NotPanics(t, func() {
		res, appErr := proxy.HMGet(context.Background(), "hkey", []string{"f1", "f2"})
		assert.Nil(t, appErr)
		assert.Equal(t, map[string]string{"f1": "v1", "f2": "v2"}, res)
	})

	// 2. BitFieldGetU 边界参数（num <= 0, start < 0）及空响应不应 panic
	assert.NotPanics(t, func() {
		_, appErr := proxy.BitFieldGetU(context.Background(), "bkey", 0, 0)
		assert.NotNil(t, appErr)
		_, appErr = proxy.BitFieldGetU(context.Background(), "bkey", 8, -1)
		assert.NotNil(t, appErr)
		val, appErr := proxy.BitFieldGetU(context.Background(), "bkey", 8, 0)
		assert.Nil(t, appErr)
		assert.Equal(t, int64(0), val)
	})

	// 3. GetRedisPool 与 poolMutex 并发读写不应触发 data race
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				assert.NotNil(t, GetRedisPool(poolName))
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				poolMutex.Lock()
				redisPools[poolName] = &redisPool{name: poolName, pool: pool, addr: addr}
				poolMutex.Unlock()
			}
		}()
	}
	wg.Wait()
}

func TestRedisP2LockCtxCancelEmptyDelAndMGetNoDoubleWrap(t *testing.T) {
	var calledCmds []string
	var cmdMu sync.Mutex
	addr, closeServer := startMockRedisServer(t, func(cmd string) string {
		cmdMu.Lock()
		calledCmds = append(calledCmds, cmd)
		cmdMu.Unlock()
		switch cmd {
		case "EVAL", "EVALSHA":
			return ":0\r\n" // 模拟锁已被占用
		case "MGET":
			return "-ERR mget fail\r\n"
		default:
			return "+OK\r\n"
		}
	})
	defer closeServer()

	pool, err := radix.NewPool("tcp", addr, 2)
	require.NoError(t, err)
	defer pool.Close()

	poolName := "p2_redis_pool"
	poolMutex.Lock()
	redisPools[poolName] = &redisPool{name: poolName, pool: pool, addr: addr}
	poolMutex.Unlock()
	t.Cleanup(func() {
		poolMutex.Lock()
		delete(redisPools, poolName)
		poolMutex.Unlock()
	})

	proxy := GetProxyByName(poolName)

	// 1. Del / HDel 空参数直接早返回 0, nil，不发 Redis 请求
	n, appErr := proxy.Del(context.Background())
	assert.Nil(t, appErr)
	assert.Equal(t, 0, n)
	hn, appErr := proxy.HDel(context.Background(), "hkey")
	assert.Nil(t, appErr)
	assert.Equal(t, int64(0), hn)
	cmdMu.Lock()
	assert.Empty(t, calledCmds)
	cmdMu.Unlock()

	// 2. MGet 失败不应双重包装 "redis操作失败; err:redis操作失败"
	_, mgetErr := proxy.MGet(context.Background(), "k1")
	require.NotNil(t, mgetErr)
	assert.Equal(t, 1, strings.Count(mgetErr.Message(), "redis操作失败"))

	// 3. TryGetDistributedLock 必须响应 ctx 取消，而不是傻等 4 秒
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	start := time.Now()
	locked, lockErr := proxy.TryGetDistributedLock(ctx, "lock_key", "owner1", 5)
	assert.False(t, locked)
	assert.NotNil(t, lockErr)
	assert.Less(t, time.Since(start), time.Second)

	// 4. SetBit(ex>0) 应使用 Lua 原子脚本（EVAL/EVALSHA），ex==0 使用普通 SETBIT
	cmdMu.Lock()
	calledCmds = nil
	cmdMu.Unlock()
	assert.Nil(t, proxy.SetBit(context.Background(), "bit_k1", 3, 1, 60))
	assert.Nil(t, proxy.SetBit(context.Background(), "bit_k2", 3, 1, 0))
	cmdMu.Lock()
	hasEval := false
	hasSetBit := false
	for _, c := range calledCmds {
		if c == "EVAL" || c == "EVALSHA" {
			hasEval = true
		}
		if c == "SETBIT" {
			hasSetBit = true
		}
	}
	cmdMu.Unlock()
	assert.True(t, hasEval, "SetBit with ex>0 should execute Lua script")
	assert.True(t, hasSetBit, "SetBit with ex==0 should execute plain SETBIT")

	// 5. PoolPingInterval 按 PoolSize 分摊并保留 1s 下限
	assert.Equal(t, time.Second, calcPoolPingInterval(10*time.Second, 15))
	assert.Equal(t, 4*time.Second, calcPoolPingInterval(60*time.Second, 15))
}
