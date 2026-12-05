package http_client

import (
	"context"
	stderrors "errors"
	"io"
	"net/http"
	neturl "net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/SkyAPM/go2sky"
	"github.com/treeyh/soc-go-common/core/config"
	"github.com/treeyh/soc-go-common/core/errors"
	"github.com/treeyh/soc-go-common/core/logger"
	"github.com/treeyh/soc-go-common/library/tracing"
	v3 "skywalking.apache.org/repo/goapi/collect/language/agent/v3"
)

const timeOutSecond = 20

var (
	_traceConfig atomic.Pointer[config.TraceConfig]
	log          = logger.Logger()

	defaultHTTPClient = newDefaultHTTPClient()
)

func init() {
	_traceConfig.Store(defaultTraceConfig())
}

func defaultTraceConfig() *config.TraceConfig {
	return &config.TraceConfig{
		Enable:    false,
		Type:      "skywalking",
		Namespace: "",
		Server:    "",
	}
}

func newDefaultHTTPClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxIdleConns = 100
	tr.MaxIdleConnsPerHost = 20
	tr.IdleConnTimeout = 90 * time.Second
	return &http.Client{
		Timeout:   time.Second * timeOutSecond,
		Transport: tr,
	}
}

func InitTraceConfig(traceConfig *config.TraceConfig) {
	if traceConfig == nil {
		_traceConfig.Store(defaultTraceConfig())
		return
	}
	cfgCopy := *traceConfig
	_traceConfig.Store(&cfgCopy)
}

func getTraceConfig() *config.TraceConfig {
	if cfg := _traceConfig.Load(); cfg != nil {
		return cfg
	}
	return defaultTraceConfig()
}

func buildRequestURL(rawURL string, querys map[string]string) string {
	if len(querys) == 0 {
		return rawURL
	}
	u, err := neturl.Parse(rawURL)
	if err != nil {
		sep := "?"
		if strings.Contains(rawURL, "?") {
			sep = "&"
		}
		return rawURL + sep + ConvertToQueryParams(querys)
	}
	q := u.Query()
	for k, v := range querys {
		q.Set(k, v)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	for _, s := range []string{"secret", "token", "password", "passwd", "pwd", "authorization", "cookie", "api_key", "apikey", "signature", "sign", "session_key"} {
		if strings.Contains(lower, s) {
			return true
		}
	}
	return false
}

func sanitizeURLForLog(rawURL string) string {
	u, err := neturl.Parse(rawURL)
	if err != nil {
		sanitized := rawURL
		if idx := strings.Index(sanitized, "?"); idx >= 0 {
			sanitized = sanitized[:idx] + "?***"
		}
		if at := strings.Index(sanitized, "@"); at >= 0 {
			if schemeEnd := strings.Index(sanitized, "://"); schemeEnd >= 0 && schemeEnd+3 < at {
				sanitized = sanitized[:schemeEnd+3] + "***@" + sanitized[at+1:]
			}
		}
		return sanitized
	}
	changed := false
	if u.User != nil {
		if _, hasPass := u.User.Password(); hasPass {
			u.User = neturl.UserPassword(u.User.Username(), "***")
			changed = true
		}
	}
	if u.RawQuery != "" {
		q := u.Query()
		qChanged := false
		for k := range q {
			if isSensitiveKey(k) {
				q.Set(k, "***")
				qChanged = true
			}
		}
		if qChanged {
			u.RawQuery = q.Encode()
			changed = true
		}
	}
	if !changed {
		return rawURL
	}
	return u.String()
}

func sanitizeError(err error) error {
	if err == nil {
		return nil
	}
	var ue *neturl.Error
	if stderrors.As(err, &ue) && ue != nil && ue.URL != "" {
		copied := *ue
		copied.URL = sanitizeURLForLog(ue.URL)
		return &copied
	}
	return err
}

func Get(c context.Context, url string, querys map[string]string, headers map[string]string) (string, int, errors.AppError) {
	return do(c, "GET", url, querys, headers, "")
}

func Post(c context.Context, url string, querys map[string]string, headers map[string]string, body string) (string, int, errors.AppError) {
	return do(c, "POST", url, querys, headers, body)
}

func Put(c context.Context, url string, querys map[string]string, headers map[string]string, body string) (string, int, errors.AppError) {
	return do(c, "PUT", url, querys, headers, body)
}

func Delete(c context.Context, url string, querys map[string]string, headers map[string]string, body string) (string, int, errors.AppError) {
	return do(c, "DELETE", url, querys, headers, body)
}

func do(ctx context.Context, method string, url string, querys map[string]string, headers map[string]string, body string) (string, int, errors.AppError) {
	// 拼接url
	reqUrl := buildRequestURL(url, querys)
	safeURL := sanitizeURLForLog(reqUrl)

	logmsg := method + "  url:" + safeURL
	reqCtx := ctx
	if reqCtx == nil {
		reqCtx = context.Background()
	}

	var req *http.Request
	var err error
	if body != "" {
		logmsg += "  bodyLen:" + strconv.Itoa(len(body))
		req, err = http.NewRequestWithContext(reqCtx, method, reqUrl, strings.NewReader(body))
	} else {
		req, err = http.NewRequestWithContext(reqCtx, method, reqUrl, nil)
	}
	if err != nil {
		safeErr := sanitizeError(err)
		log.ErrorCtx(ctx, logmsg+"  error:"+safeErr.Error())
		return "", 0, errors.NewAppErrorByExistError(errors.HttpCreateRequestFail, safeErr)
	}

	// 设置header
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	var reqSpan go2sky.Span
	if tracer := tracing.GetTracer(); tracer != nil {
		traceCfg := getTraceConfig()
		// 设置 skywalking span
		opName := sanitizeURLForLog(url)
		peer := req.URL.Host
		if peer == "" {
			peer = safeURL
		}
		reqSpan, err = tracer.CreateExitSpan(reqCtx, opName, peer, func(headerKey, headerValue string) error {
			key := headerKey
			if traceCfg.Namespace != "" {
				key = traceCfg.Namespace + "-" + key
			}
			req.Header.Set(key, headerValue)
			return nil
		})
		if err != nil {
			log.ErrorCtx2(ctx, err, errors.SkyWalkingSpanNotInit.Message()+" url:"+safeURL)
			return "", 0, errors.NewAppErrorByExistError(errors.SkyWalkingSpanNotInit, err)
		}
		if reqSpan != nil {
			reqSpan.SetComponent(tracing.HttpComponent)
			reqSpan.SetSpanLayer(v3.SpanLayer_Http)
			reqSpan.Tag(go2sky.TagHTTPMethod, method)
			reqSpan.Tag(go2sky.TagURL, safeURL)
			defer reqSpan.End()
		}
	}

	log.InfoCtx(ctx, logmsg)
	resp, err := defaultHTTPClient.Do(req)
	if resp != nil && resp.Body != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		safeErr := sanitizeError(err)
		if reqSpan != nil {
			reqSpan.Error(time.Now(), "error", safeErr.Error())
		}
		log.ErrorCtx(ctx, "error:"+safeErr.Error())
		return "", 0, errors.NewAppErrorByExistError(errors.HttpRequestFail, safeErr)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		safeErr := sanitizeError(err)
		if reqSpan != nil {
			reqSpan.Error(time.Now(), "error", safeErr.Error())
		}
		log.ErrorCtx(ctx, "error:"+safeErr.Error())
		return "", resp.StatusCode, errors.NewAppErrorByExistError(errors.HttpRequestFail, safeErr)
	}
	content := string(b)
	log.InfoCtx(ctx, "status:"+strconv.Itoa(resp.StatusCode)+" respLen:"+strconv.Itoa(len(b)))

	return content, resp.StatusCode, nil
}

func ConvertToQueryParams(queryParams map[string]string) string {
	rq := neturl.Values{}
	for k, v := range queryParams {
		rq.Add(k, v)
	}
	return rq.Encode()
}
