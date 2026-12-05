package wechat

import (
	"context"
	"crypto/sha1"
	stdjson "encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/treeyh/soc-go-common/core/config"
	"github.com/treeyh/soc-go-common/core/errors"
	"github.com/treeyh/soc-go-common/core/utils/json"
)

func TestWechatUserInfoBatchDefaultLangAndNegativeErrCode(t *testing.T) {
	var bodyMu sync.Mutex
	var capturedBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/token":
			if r.URL.Query().Get("appid") == "busy_app" {
				_, _ = w.Write([]byte(`{"errcode":-1,"errmsg":"system busy"}`))
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"valid_tok","expires_in":7200}`))
		case "/cgi-bin/user/info/batchget":
			raw, _ := io.ReadAll(r.Body)
			bodyMu.Lock()
			capturedBody = string(raw)
			bodyMu.Unlock()
			_, _ = w.Write([]byte(`{"user_info_list":[{"openid":"u1","tagid_list":[101,102]}]}`))
		case "/sns/jscode2session":
			_, _ = w.Write([]byte(`{"errcode":-1,"errmsg":"system busy"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	InitWeChatConfig(map[string]config.WeChatConfig{
		"ok_app": {
			AppId:     "ok_app",
			AppSecret: "sec",
			Host:      srv.URL,
		},
		"busy_app": {
			AppId:     "busy_app",
			AppSecret: "sec",
			Host:      srv.URL,
		},
	})

	// 1. GetUserInfoBatch 缺失 Lang 时请求体必须补全默认 zh_CN，且不修改调用方入参切片
	reqs := []WechatUserInfoReq{{Openid: "u1"}}
	listResp, err := GetProxyByName("ok_app").GetUserInfoBatch(context.Background(), reqs)
	require.Nil(t, err)
	bodyMu.Lock()
	assert.Contains(t, capturedBody, `"lang":"zh_CN"`)
	bodyMu.Unlock()
	assert.Equal(t, WechatLang(""), reqs[0].Lang, "caller input slice should not be mutated")
	// 2. WechatUserInfo.TagidList 应导出并成功反序列化 tagid_list
	require.Len(t, listResp.UserInfoList, 1)
	assert.Equal(t, []int{101, 102}, listResp.UserInfoList[0].TagidList)

	// 3. 负数错误码 -1（系统繁忙）在 GetAccessToken 与 JsCode2Session 中都必须返回错误
	_, tokErr := GetProxyByName("busy_app").GetAccessToken(context.Background(), true)
	require.NotNil(t, tokErr)
	assert.Equal(t, errors.WechatRequestError.Code(), tokErr.Code())

	_, snsErr := GetProxyByName("ok_app").JsCode2Session(context.Background(), "code123")
	require.NotNil(t, snsErr)
	assert.Equal(t, errors.WechatRequestError.Code(), snsErr.Code())
}

func TestWechatModelArticleCountAndEventConstants(t *testing.T) {
	// 1. 事件常量必须匹配微信大写推送
	assert.Equal(t, WechatEventType("SCAN"), EVENT_SCAN)
	assert.Equal(t, WechatEventType("LOCATION"), EVENT_LOCATION)
	assert.Equal(t, WechatEventType("CLICK"), EVENT_CLICK)

	xmlInput := `<xml><ToUserName>to</ToUserName><FromUserName>from</FromUserName><CreateTime>1</CreateTime><MsgType>event</MsgType><Event>LOCATION</Event></xml>`
	var reqMsg WechatReqestMsg
	require.NoError(t, xml.Unmarshal([]byte(xmlInput), &reqMsg))
	assert.Equal(t, EVENT_LOCATION, reqMsg.Event)

	// 2. 图文回复必须包含 ArticleCount 字段并可正确 XML 编解码
	reply := WechatResponseArticlesMsg{
		WechatResponseBaseMsg: WechatResponseBaseMsg{
			ToUserName:   "to",
			FromUserName: "from",
			CreateTime:   123,
			MsgType:      MSGTYPE_NEWS,
		},
		ArticleCount: 1,
		Articles:     []WechatArticle{{Title: "t1"}},
	}
	raw, err := xml.Marshal(reply)
	require.NoError(t, err)
	assert.Contains(t, string(raw), "<ArticleCount>1</ArticleCount>")

	// 3. WechatUserInfo JSON 反序列化 TagidList
	var info WechatUserInfo
	require.Nil(t, json.FromJson(`{"openid":"o1","tagid_list":[1,2,3]}`, &info))
	assert.Equal(t, []int{1, 2, 3}, info.TagidList)
}

func TestWechatProxysConcurrentInitAndGet(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				InitWeChatConfig(map[string]config.WeChatConfig{
					"default": {AppId: "a1"},
				})
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				_ = GetProxy()
			}
		}()
	}
	wg.Wait()
}

func TestWechatP2NilParamsNoInvalidRetryAuthAndModels(t *testing.T) {
	var snsHits atomic.Int32
	var gotGetTok, gotPostTok string
	var tokMu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/token":
			_, _ = w.Write([]byte(`{"access_token":"tok_nil_params","expires_in":7200}`))
		case "/sns/jscode2session":
			snsHits.Add(1)
			_, _ = w.Write([]byte(`{"errcode":40001,"errmsg":"invalid credential"}`))
		case "/test-get":
			tokMu.Lock()
			gotGetTok = r.URL.Query().Get("access_token")
			tokMu.Unlock()
			_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
		case "/test-post":
			tokMu.Lock()
			gotPostTok = r.URL.Query().Get("access_token")
			tokMu.Unlock()
			_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	InitWeChatConfig(map[string]config.WeChatConfig{
		"p2_app": {
			AppId:     "wx_p2",
			AppSecret: "sec",
			Host:      srv.URL,
			Token:     "",
		},
		"auth_app": {
			AppId: "wx_auth",
			Token: "my_verify_token",
		},
	})
	proxy := GetProxyByName("p2_app")

	// 1. isAccessToken=false（如 JsCode2Session）收到 40001 不应白白重试一次
	_, err := proxy.JsCode2Session(context.Background(), "c1")
	require.NotNil(t, err)
	assert.Equal(t, int32(1), snsHits.Load(), "non-access_token endpoint should not retry on 40001")

	// 2. getJson/postJson 传入 nil params 且 isAccessToken=true 不应 panic 且必须携带有效 token
	assert.NotPanics(t, func() {
		var resp WechatErrorResp
		require.Nil(t, proxy.getJson(context.Background(), srv.URL+"/test-get", nil, &resp, true))
		require.Nil(t, proxy.postJson(context.Background(), srv.URL+"/test-post", nil, map[string]string{"k": "v"}, &resp, true))
	})
	tokMu.Lock()
	assert.Equal(t, "tok_nil_params", gotGetTok)
	assert.Equal(t, "tok_nil_params", gotPostTok)
	tokMu.Unlock()

	// 3. AuthVerify 空 Token 拒绝；有效 Token 合法签名通过、篡改签名拒绝
	_, ok := proxy.AuthVerify("da39a3ee5e6b4b0d3255bfef95601890afd80709", "", "", "echo")
	assert.False(t, ok)

	authProxy := GetProxyByName("auth_app")
	parts := sort.StringSlice{"my_verify_token", "1700000000", "nonce123"}
	sort.Sort(parts)
	h := sha1.Sum([]byte(strings.Join(parts, "")))
	validSig := fmt.Sprintf("%x", h)
	echo, ok := authProxy.AuthVerify(validSig, "1700000000", "nonce123", "echo-ok")
	assert.True(t, ok)
	assert.Equal(t, "echo-ok", echo)
	_, ok = authProxy.AuthVerify("bad-signature", "1700000000", "nonce123", "echo-ok")
	assert.False(t, ok)

	// 4. MusicURL XML 标签、MenuButton omitempty、模板回执 MsgID 与大小写不敏感 JSON msgId 兼容
	music := WechatResponseMusicMsg{
		Music: &struct {
			MusicUrl     string `json:"musicUrl,omitempty" xml:"MusicURL,omitempty"`
			HQMusicUrl   string `json:"hQMusicUrl,omitempty" xml:"HQMusicUrl,omitempty"`
			Title        string `json:"title,omitempty" xml:"Title,omitempty"`
			Description  string `json:"description,omitempty" xml:"Description,omitempty"`
			ThumbMediaId string `json:"thumbMediaId,omitempty" xml:"ThumbMediaId,omitempty"`
		}{MusicUrl: "https://example.com/a.mp3"},
	}
	rawXML, xErr := xml.Marshal(music)
	require.NoError(t, xErr)
	assert.Contains(t, string(rawXML), "<MusicURL>https://example.com/a.mp3</MusicURL>")

	menuJSON, jErr := json.ToJson(WechatMenuButton{Type: MenuButtonTypeClick, Name: "Home", Key: "HOME"})
	require.Nil(t, jErr)
	assert.NotContains(t, menuJSON, `"sub_button"`)
	assert.NotContains(t, menuJSON, `"url"`)

	var tplEvent WechatReqestMsg
	require.NoError(t, xml.Unmarshal([]byte(`<xml><MsgType>event</MsgType><Event>TEMPLATESENDJOBFINISH</Event><MsgID>987654321</MsgID><Status>success</Status></xml>`), &tplEvent))
	assert.Equal(t, int64(987654321), tplEvent.MsgID)

	var jsonReq WechatReqestMsg
	require.NoError(t, stdjson.Unmarshal([]byte(`{"msgid":555}`), &jsonReq))
	assert.Equal(t, int64(555), jsonReq.MsgId)
}

func TestWechatConcurrent40001RefreshDeduplicationAndEmptyTokenReject(t *testing.T) {
	// 1. 高并发下多个请求携带同一过期 token T1 错峰收到 40001，应仅刷新一次得到 T2
	var tokenSeq atomic.Int32
	bothGot40001 := make(chan struct{})
	var firstWave atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/token":
			n := tokenSeq.Add(1)
			_, _ = fmt.Fprintf(w, `{"access_token":"T%d","expires_in":7200}`, n)
		case "/cgi-bin/user/info":
			tok := r.URL.Query().Get("access_token")
			if tok == "T1" {
				// 两个并发请求都先拿到 T1 的 40001，但故意错开返回时机
				if firstWave.Add(1) == 2 {
					close(bothGot40001)
				} else {
					<-bothGot40001
				}
				_, _ = w.Write([]byte(`{"errcode":40001,"errmsg":"access_token expired"}`))
				return
			}
			_, _ = fmt.Fprintf(w, `{"errcode":0,"openid":"u_ok","nickname":"from_%s"}`, tok)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	InitWeChatConfig(map[string]config.WeChatConfig{
		"dedup_app": {
			AppId:     "wx_dedup",
			AppSecret: "sec",
			Host:      srv.URL,
		},
	})
	proxy := GetProxyByName("dedup_app")

	// 预热缓存 T1
	tok1, err := proxy.GetAccessToken(context.Background(), false)
	require.Nil(t, err)
	require.Equal(t, "T1", tok1)
	require.Equal(t, int32(1), tokenSeq.Load())

	var wg sync.WaitGroup
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			info, reqErr := proxy.GetUserInfo(context.Background(), "u_ok")
			require.Nil(t, reqErr)
			assert.Equal(t, "from_T2", info.Nickname)
		}()
	}
	wg.Wait()
	assert.Equal(t, int32(2), tokenSeq.Load(), "staggered 40001 retries for the same stale token T1 must refresh only once")

	// 2. HTTP 200 返回空 access_token（如 `{}`）必须报错而非缓存空字符串
	emptySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	defer emptySrv.Close()

	InitWeChatConfig(map[string]config.WeChatConfig{
		"empty_tok_app": {
			AppId:     "wx_empty",
			AppSecret: "sec",
			Host:      emptySrv.URL,
		},
	})
	tok, tokErr := GetProxyByName("empty_tok_app").GetAccessToken(context.Background(), true)
	assert.Empty(t, tok)
	require.NotNil(t, tokErr)
	assert.Equal(t, errors.WechatRequestFail.Code(), tokErr.Code())
}
