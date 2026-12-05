package wechat

import (
	"context"
	"github.com/treeyh/soc-go-common/core/errors"
	"github.com/treeyh/soc-go-common/core/utils/http_client"
	"github.com/treeyh/soc-go-common/core/utils/json"
	"net/http"
	"reflect"
	"strconv"
	"time"
)

type WechatAccessToken struct {
	AccessToken string
	ExpiresIn   int
	ExpiresTime time.Time
}

// GetAccessToken 获取accesstoken，isForce是否强制获取
func (wcp *WechatProxy) GetAccessToken(ctx context.Context, isForce bool) (string, errors.AppError) {
	wcp.tokenMu.RLock()
	at := wcp.accessToken
	wcp.tokenMu.RUnlock()

	now := time.Now()
	if isForce || at.AccessToken == "" || at.ExpiresIn <= 0 || !now.Before(at.ExpiresTime) {
		wcp.tokenMu.Lock()
		defer wcp.tokenMu.Unlock()

		now = time.Now()
		cur := wcp.accessToken
		needRefresh := cur.AccessToken == "" || cur.ExpiresIn <= 0 || !now.Before(cur.ExpiresTime) || (isForce && cur.AccessToken == at.AccessToken)
		if needRefresh {
			if err := wcp.refreshAccessTokenLocked(ctx); err != nil {
				return "", err
			}
		}
		return wcp.accessToken.AccessToken, nil
	}
	return at.AccessToken, nil
}

// refreshAccessTokenIfMatch 仅当缓存中的 token 仍等于本次失败携带的 failedToken（或已失效）时刷新，
// 避免并发请求因同一过期 token 错峰返回 40001/42001 而触发级联重复刷新。
func (wcp *WechatProxy) refreshAccessTokenIfMatch(ctx context.Context, failedToken string) (string, errors.AppError) {
	wcp.tokenMu.RLock()
	cur := wcp.accessToken
	wcp.tokenMu.RUnlock()

	now := time.Now()
	if cur.AccessToken != "" && cur.ExpiresIn > 0 && now.Before(cur.ExpiresTime) && cur.AccessToken != failedToken {
		return cur.AccessToken, nil
	}

	wcp.tokenMu.Lock()
	defer wcp.tokenMu.Unlock()

	now = time.Now()
	cur = wcp.accessToken
	needRefresh := cur.AccessToken == "" || cur.ExpiresIn <= 0 || !now.Before(cur.ExpiresTime) || cur.AccessToken == failedToken
	if needRefresh {
		if err := wcp.refreshAccessTokenLocked(ctx); err != nil {
			return "", err
		}
	}
	return wcp.accessToken.AccessToken, nil
}

func (wcp *WechatProxy) refreshAccessTokenLocked(ctx context.Context) errors.AppError {
	resp, err := wcp.getAccessToken(ctx)
	if err != nil {
		return err
	}
	advance := 600
	if resp.ExpiresIn <= advance {
		advance = resp.ExpiresIn / 2
	}
	ttl := resp.ExpiresIn - advance
	if ttl < 1 && resp.ExpiresIn > 0 {
		ttl = 1
	}
	wcp.accessToken = WechatAccessToken{
		AccessToken: resp.AccessToken,
		ExpiresIn:   resp.ExpiresIn,
		ExpiresTime: time.Now().Add(time.Duration(ttl) * time.Second),
	}
	return nil
}

func (wcp *WechatProxy) getAccessToken(ctx context.Context) (*WechatAccessTokenResp, errors.AppError) {
	url := wcp.GetPreUrl() + "/cgi-bin/token"

	params := make(map[string]string)
	params["appid"] = wcp.wechatConfig.AppId
	params["secret"] = wcp.wechatConfig.AppSecret
	params["grant_type"] = "client_credential"

	result, status, err := http_client.Get(ctx, url, params, nil)
	if err != nil {
		return nil, errors.NewAppErrorByExistError(errors.WechatRequestFail, err)
	}

	if status != 200 || result == "" {
		return &WechatAccessTokenResp{
			WechatErrorResp: WechatErrorResp{},
		}, errors.NewAppError(errors.WechatRequestFail)
	}

	resp := &WechatAccessTokenResp{}
	err1 := json.FromJson(result, resp)
	if err1 != nil {
		return nil, errors.NewAppErrorByExistError(errors.WechatRequestFail, err1)
	}

	if resp.ErrCode != ErrCodeOK {
		return nil, errors.NewAppError(errors.WechatRequestError, resp.ErrCode, resp.ErrMsg)
	}
	if resp.AccessToken == "" {
		return nil, errors.NewAppError(errors.WechatRequestFail)
	}

	return resp, nil
}

// getJson 请求微信接口获取json返回 isAccessToken 是否携带accesstoken
func (wcp *WechatProxy) getJson(ctx context.Context, url string, params map[string]string, resp interface{}, isAccessToken bool) errors.AppError {

	ErrorStructValue, ErrorErrCodeValue := checkResponse(resp)

	if params == nil {
		params = make(map[string]string)
	}
	err := wcp.buildAccessTokenParams(ctx, params, isAccessToken, false)
	if err != nil {
		return err
	}

	hasRetried := false
RETRY:

	str, httpStatus, err := http_client.Get(ctx, url, params, nil)
	if err != nil {
		return err
	}
	if httpStatus != http.StatusOK {
		return errors.NewAppError(errors.WechatRequestFail)
	}
	err1 := json.FromJson(str, resp)
	if err1 != nil {
		return errors.NewAppErrorByExistError(errors.JsonDecodeFail, err1)
	}

	switch errCode := ErrorErrCodeValue.Int(); errCode {
	case ErrCodeOK:
		return nil
	case ErrCodeInvalidCredential, ErrCodeAccessTokenExpired:
		errMsg := ErrorStructValue.Field(errorErrMsgIndex).String()
		log.ErrorCtx(ctx, "code:"+strconv.FormatInt(errCode, 10)+";msg:"+errMsg)
		if isAccessToken && !hasRetried {
			hasRetried = true
			ErrorStructValue.Set(errorZeroValue)

			failedToken := params[accessTokenKey]
			token, refreshErr := wcp.refreshAccessTokenIfMatch(ctx, failedToken)
			if refreshErr != nil {
				return refreshErr
			}
			params[accessTokenKey] = token

			goto RETRY
		}
		fallthrough
	default:
		return nil
	}
}

// postJson 请求微信接口获取json返回
func (wcp *WechatProxy) postJson(ctx context.Context, url string, params map[string]string, data interface{}, resp interface{}, isAccessToken bool) errors.AppError {

	ErrorStructValue, ErrorErrCodeValue := checkResponse(resp)

	if params == nil {
		params = make(map[string]string)
	}
	err := wcp.buildAccessTokenParams(ctx, params, isAccessToken, false)
	if err != nil {
		return err
	}

	body, err1 := json.ToJson(data)
	if err1 != nil {
		return errors.NewAppErrorByExistError(errors.JsonEncodeFail, err1)
	}

	hasRetried := false
RETRY:

	str, httpStatus, err := http_client.Post(ctx, url, params, nil, body)
	if err != nil {
		return err
	}
	if httpStatus != http.StatusOK {
		return errors.NewAppError(errors.WechatRequestFail)
	}
	err1 = json.FromJson(str, resp)
	if err1 != nil {
		return errors.NewAppErrorByExistError(errors.JsonDecodeFail, err1)
	}

	switch errCode := ErrorErrCodeValue.Int(); errCode {
	case ErrCodeOK:
		return nil
	case ErrCodeInvalidCredential, ErrCodeAccessTokenExpired:
		errMsg := ErrorStructValue.Field(errorErrMsgIndex).String()
		log.ErrorCtx(ctx, "code:"+strconv.FormatInt(errCode, 10)+";msg:"+errMsg)
		if isAccessToken && !hasRetried {
			hasRetried = true
			ErrorStructValue.Set(errorZeroValue)

			failedToken := params[accessTokenKey]
			token, refreshErr := wcp.refreshAccessTokenIfMatch(ctx, failedToken)
			if refreshErr != nil {
				return refreshErr
			}
			params[accessTokenKey] = token
			goto RETRY
		}
		fallthrough
	default:
		return nil
	}
}

// buildAccessTokenParams 构造params的access_token参数 isAccessToken：是否需要携带access_token , isForce 是否强制
func (wcp *WechatProxy) buildAccessTokenParams(ctx context.Context, params map[string]string, isAccessToken bool, isForce bool) errors.AppError {
	if !isAccessToken {
		return nil
	}

	token, err := wcp.GetAccessToken(ctx, isForce)
	if err != nil {
		return err
	}
	params[accessTokenKey] = token
	return nil
}

// checkResponse 检查 response 参数是否满足特定的结构要求, 如果不满足要求则会 panic, 否则返回相应的 reflect.Value.
func checkResponse(response interface{}) (ErrorStructValue, ErrorErrCodeValue reflect.Value) {
	responseValue := reflect.ValueOf(response)
	if responseValue.Kind() != reflect.Ptr {
		panic("the type of response is incorrect")
	}
	responseStructValue := responseValue.Elem()
	if responseStructValue.Kind() != reflect.Struct {
		panic("the type of response is incorrect")
	}

	if t := responseStructValue.Type(); t == errorType {
		ErrorStructValue = responseStructValue
	} else {
		if t.NumField() == 0 {
			panic("the type of response is incorrect")
		}
		v := responseStructValue.Field(0)
		if v.Type() != errorType {
			panic("the type of response is incorrect")
		}
		ErrorStructValue = v
	}
	ErrorErrCodeValue = ErrorStructValue.Field(errorErrCodeIndex)
	return
}
