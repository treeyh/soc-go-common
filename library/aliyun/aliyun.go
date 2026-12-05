package aliyun

import (
	"github.com/aliyun/alibaba-cloud-sdk-go/sdk"
	"github.com/treeyh/soc-go-common/core/config"
	"github.com/treeyh/soc-go-common/core/logger"
	"sync"
)

var (
	aLiYunProxys = make(map[string]*ALiYunProxy)

	_defaultConfigName = "default"

	poolMutex sync.RWMutex

	log = logger.Logger()
)

type ALiYunProxy struct {
	aLiYunConfig *config.ALiYunConfig
	// alibaba-cloud-sdk-go v1.61.973 的 sdk.Client 内部在请求时无锁修改 httpClient/Transport，
	// 使用 sync.Pool 保证每个并发请求独占一个 sdk.Client，消除数据竞争并复用连接。
	clientPool sync.Pool

	mailDomain string
	mailScheme string
}

func (aly *ALiYunProxy) borrowClient() (*sdk.Client, error) {
	if c := aly.clientPool.Get(); c != nil {
		return c.(*sdk.Client), nil
	}
	return sdk.NewClientWithAccessKey(aly.aLiYunConfig.RegionId, aly.aLiYunConfig.AccessKey, aly.aLiYunConfig.AccessKeySecret)
}

func (aly *ALiYunProxy) releaseClient(c *sdk.Client) {
	if c != nil {
		aly.clientPool.Put(c)
	}
}

// InitALiYunConfig 初始化阿里云配置
func InitALiYunConfig(aLiYunConfigs map[string]config.ALiYunConfig) {
	aLiYunProxys1 := make(map[string]*ALiYunProxy, len(aLiYunConfigs))
	for k, v := range aLiYunConfigs {
		cfgCopy := v
		client, err := sdk.NewClientWithAccessKey(cfgCopy.RegionId, cfgCopy.AccessKey, cfgCopy.AccessKeySecret)
		if err != nil {
			log.Errorf(" init aliyun sdk error: %#v ", err)
			panic(err)
		}
		proxy := &ALiYunProxy{aLiYunConfig: &cfgCopy}
		proxy.clientPool.Put(client)
		aLiYunProxys1[k] = proxy
	}

	poolMutex.Lock()
	aLiYunProxys = aLiYunProxys1
	poolMutex.Unlock()
}

// GetProxy get default aliyun oper proxy
func GetProxy() *ALiYunProxy {
	return GetProxyByName(_defaultConfigName)
}

// GetProxyByName get aliyun oper proxy
func GetProxyByName(name string) *ALiYunProxy {
	poolMutex.RLock()
	v, ok := aLiYunProxys[name]
	poolMutex.RUnlock()
	if ok {
		return v
	}
	return nil
}
