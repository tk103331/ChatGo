// Package providerauth implements a generic OAuth 2.0 device-code login and
// token refresh for subscription-based model providers.
package providerauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"chatgo/internal/config"
)

// TokenResponse is the standard OAuth token response.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
	Error        string `json:"error"`
	ErrorDesc    string `json:"error_description"`
}

// DeviceCodeResponse is the RFC 8628 device authorization response.
type DeviceCodeResponse struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	VerificationURL         string `json:"verification_url"`
	ExpiresIn               int64  `json:"expires_in"`
	Interval                int64  `json:"interval"`
	Error                   string `json:"error"`
	ErrorDesc               string `json:"error_description"`
}

// EnsureToken returns a valid access token, refreshing it if expired. The
// provider's OAuth fields are updated in place.
func EnsureToken(ctx context.Context, p *config.Provider, hc *http.Client) (string, error) {
	if p == nil || p.OAuth == nil {
		if p == nil {
			return "", errors.New("provider is nil")
		}
		return p.APIKey, nil
	}
	o := p.OAuth
	if o.AccessToken != "" && (o.ExpiresAt.IsZero() || time.Now().Add(time.Minute).Before(o.ExpiresAt)) {
		return o.AccessToken, nil
	}
	if strings.TrimSpace(o.RefreshToken) != "" && strings.TrimSpace(o.TokenURL) != "" {
		tok, err := refresh(ctx, o, hc)
		if err != nil {
			return "", err
		}
		applyToken(o, tok)
		return o.AccessToken, nil
	}
	if o.AccessToken != "" {
		return o.AccessToken, nil
	}
	return "", errors.New("OAuth 未登录或令牌已过期：请运行 chatgo auth login <provider>")
}

func refresh(ctx context.Context, o *config.ProviderOAuthConfig, hc *http.Client) (TokenResponse, error) {
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", o.RefreshToken)
	form.Set("client_id", o.ClientID)
	if o.ClientSecret != "" {
		form.Set("client_secret", o.ClientSecret)
	}
	return tokenRequest(ctx, o.TokenURL, form, hc)
}

func tokenRequest(ctx context.Context, tokenURL string, form url.Values, hc *http.Client) (TokenResponse, error) {
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return TokenResponse{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return TokenResponse{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var tok TokenResponse
	if err := json.Unmarshal(raw, &tok); err != nil {
		return TokenResponse{}, fmt.Errorf("解析 token 响应失败 (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if tok.Error != "" {
		return tok, fmt.Errorf("%s: %s", tok.Error, tok.ErrorDesc)
	}
	if resp.StatusCode >= 400 || tok.AccessToken == "" {
		return tok, fmt.Errorf("token 请求失败 (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return tok, nil
}

func applyToken(o *config.ProviderOAuthConfig, tok TokenResponse) {
	o.AccessToken = tok.AccessToken
	if tok.RefreshToken != "" {
		o.RefreshToken = tok.RefreshToken
	}
	if tok.TokenType != "" {
		o.TokenType = tok.TokenType
	}
	if tok.ExpiresIn > 0 {
		o.ExpiresAt = time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second)
	}
}

// Login runs the device-code flow. printLine receives instructions; openURL
// is optional. It blocks until authorization completes or the flow expires.
func Login(ctx context.Context, p *config.Provider, hc *http.Client, printLine func(string), openURL func(string)) error {
	if p == nil || p.OAuth == nil {
		return errors.New("该 Provider 未配置 oauth（device_code_url/token_url/client_id）")
	}
	o := p.OAuth
	if o.DeviceCodeURL == "" || o.TokenURL == "" || o.ClientID == "" {
		return errors.New("Provider oauth 缺少 device_code_url、token_url 或 client_id")
	}
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	form := url.Values{}
	form.Set("client_id", o.ClientID)
	if o.Scope != "" {
		form.Set("scope", o.Scope)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.DeviceCodeURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var dc DeviceCodeResponse
	if err := json.Unmarshal(raw, &dc); err != nil {
		return fmt.Errorf("解析设备码响应失败 (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if dc.Error != "" {
		return fmt.Errorf("%s: %s", dc.Error, dc.ErrorDesc)
	}
	if dc.DeviceCode == "" || dc.UserCode == "" {
		return fmt.Errorf("设备码响应缺少 device_code/user_code: %s", strings.TrimSpace(string(raw)))
	}
	verify := dc.VerificationURIComplete
	if verify == "" {
		verify = dc.VerificationURI
	}
	if verify == "" {
		verify = dc.VerificationURL
	}
	if printLine != nil {
		printLine(fmt.Sprintf("请在浏览器打开 %s 并输入代码：%s", verify, dc.UserCode))
	}
	if openURL != nil && verify != "" {
		openURL(verify)
	}
	interval := time.Duration(dc.Interval) * time.Second
	if interval <= 0 {
		interval = 5 * time.Second
	}
	expires := time.Duration(dc.ExpiresIn) * time.Second
	if expires <= 0 {
		expires = 15 * time.Minute
	}
	deadline := time.Now().Add(expires)
	for {
		if time.Now().After(deadline) {
			return errors.New("设备授权已过期")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
		tf := url.Values{}
		tf.Set("grant_type", "urn:ietf:params:oauth:grant-type:device_code")
		tf.Set("device_code", dc.DeviceCode)
		tf.Set("client_id", o.ClientID)
		if o.ClientSecret != "" {
			tf.Set("client_secret", o.ClientSecret)
		}
		tok, err := tokenRequest(ctx, o.TokenURL, tf, hc)
		if err != nil {
			msg := err.Error()
			if strings.Contains(msg, "authorization_pending") {
				continue
			}
			if strings.Contains(msg, "slow_down") {
				interval += 5 * time.Second
				continue
			}
			return err
		}
		applyToken(o, tok)
		return nil
	}
}

// Logout clears stored OAuth tokens.
func Logout(p *config.Provider) {
	if p == nil || p.OAuth == nil {
		return
	}
	p.OAuth.AccessToken = ""
	p.OAuth.RefreshToken = ""
	p.OAuth.TokenType = ""
	p.OAuth.ExpiresAt = time.Time{}
}
