package aliyun

import (
	"net/http"
	"sync"
	"time"

	"github.com/aliyun/alibaba-cloud-sdk-go/sdk"
	"github.com/aliyun/alibaba-cloud-sdk-go/sdk/auth/credentials"
	"github.com/treeyh/soc-go-common/core/config"
	"github.com/treeyh/soc-go-common/core/logger"
)

var (
	aLiYunProxys = make(map[string]*ALiYunProxy)

	_defaultConfigName = "default"

	poolMutex sync.RWMutex

	log = logger.Logger()
)

// sharedRoundTripper 将共享 *http.Transport 包装为非 *http.Transport 具体类型，
// 避免 alibaba-cloud-sdk-go v1.61.973 在并发请求时无锁修改底层 Transport 字段，
// 同时让 sync.Pool 中所有 sdk.Client 共享同一连接池并在 GC 驱逐后持续复用连接。
type sharedRoundTripper struct {
	rt *http.Transport
}

func (s *sharedRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return s.rt.RoundTrip(req)
}

func newSharedTransport() *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxIdleConns = 100
	tr.MaxIdleConnsPerHost = 20
	tr.IdleConnTimeout = 90 * time.Second
	return tr
}

type ALiYunProxy struct {
	aLiYunConfig *config.ALiYunConfig
	transport    *http.Transport
	// alibaba-cloud-sdk-go v1.61.973 的 sdk.Client 内部在请求时无锁修改 httpClient.Timeout，
	// 使用 sync.Pool 保证每个并发请求独占一个 sdk.Client，并共用 proxy.transport 复用连接。
	clientPool sync.Pool

	mailDomain string
	mailScheme string
}

func (aly *ALiYunProxy) newSDKClient() (*sdk.Client, error) {
	cfg := sdk.NewConfig()
	if aly.transport != nil {
		cfg.Transport = &sharedRoundTripper{rt: aly.transport}
	}
	cred := credentials.NewAccessKeyCredential(aly.aLiYunConfig.AccessKey, aly.aLiYunConfig.AccessKeySecret)
	return sdk.NewClientWithOptions(aly.aLiYunConfig.RegionId, cfg, cred)
}

func (aly *ALiYunProxy) borrowClient() (*sdk.Client, error) {
	if c := aly.clientPool.Get(); c != nil {
		return c.(*sdk.Client), nil
	}
	return aly.newSDKClient()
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
		proxy := &ALiYunProxy{
			aLiYunConfig: &cfgCopy,
			transport:    newSharedTransport(),
		}
		client, err := proxy.newSDKClient()
		if err != nil {
			log.Errorf(" init aliyun sdk error: %#v ", err)
			panic(err)
		}
		proxy.clientPool.Put(client)
		aLiYunProxys1[k] = proxy
	}

	poolMutex.Lock()
	oldProxys := aLiYunProxys
	aLiYunProxys = aLiYunProxys1
	poolMutex.Unlock()

	for _, old := range oldProxys {
		if old != nil && old.transport != nil {
			old.transport.CloseIdleConnections()
		}
	}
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
