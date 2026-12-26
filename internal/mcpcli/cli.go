// Package mcpcli implements `chatgo mcp login|logout|status` for OAuth-enabled
// remote MCP servers.
package mcpcli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/client"
	mcptransport "github.com/mark3labs/mcp-go/client/transport"
	mcpgo "github.com/mark3labs/mcp-go/mcp"

	"chatgo/internal/config"
	mcpcfg "chatgo/internal/mcp"
	"chatgo/internal/netx"
)

// Run handles one `chatgo mcp` invocation.
func Run(args []string) error {
	if len(args) == 0 {
		return usage()
	}
	cfg, err := config.LoadConfig()
	if err != nil {
		return fmt.Errorf("加载配置失败: %w", err)
	}
	switch args[0] {
	case "login":
		if len(args) < 2 {
			return fmt.Errorf("用法: chatgo mcp login <server名称>")
		}
		return login(cfg, args[1])
	case "logout":
		if len(args) < 2 {
			return fmt.Errorf("用法: chatgo mcp logout <server名称>")
		}
		if err := mcpcfg.DeleteToken(args[1]); err != nil {
			return err
		}
		fmt.Println("已删除 " + args[1] + " 的 OAuth 令牌")
		return nil
	case "status":
		if len(args) < 2 {
			return fmt.Errorf("用法: chatgo mcp status <server名称>")
		}
		return status(args[1])
	default:
		return usage()
	}
}

func usage() error {
	return fmt.Errorf("用法: chatgo mcp <login <server> | logout <server> | status <server>>")
}

func findServer(cfg *config.Config, name string) (*config.MCPServer, int) {
	for i := range cfg.MCPServers {
		if cfg.MCPServers[i].Name == name {
			return &cfg.MCPServers[i], i
		}
	}
	return nil, -1
}

func status(name string) error {
	path, err := mcpcfg.DefaultTokenPath(name)
	if err != nil {
		return err
	}
	store := mcpcfg.NewFileTokenStore(path)
	tok, err := store.GetToken(context.Background())
	if err != nil {
		if errors.Is(err, mcptransport.ErrNoToken) {
			fmt.Println("未登录（没有保存的令牌）")
			return nil
		}
		return err
	}
	state := "有效"
	if tok.IsExpired() {
		if tok.RefreshToken != "" {
			state = "已过期（将自动刷新）"
		} else {
			state = "已过期（需要重新登录）"
		}
	}
	fmt.Printf("已登录：token_type=%s scope=%s %s\n令牌文件：%s\n", tok.TokenType, tok.Scope, state, path)
	return nil
}

func login(cfg *config.Config, name string) error {
	srv, idx := findServer(cfg, name)
	if srv == nil {
		return fmt.Errorf("未找到 MCP 服务器 %q", name)
	}
	server := *srv
	if server.Type == config.MCPServerTypeStdIO {
		return fmt.Errorf("只有远程 MCP 服务器（SSE / StreamableHTTP）才需要 OAuth")
	}
	oauthCfg := server.OAuth
	if oauthCfg == nil {
		oauthCfg = &config.MCPOAuthConfig{Enabled: true, PKCE: true}
		server.OAuth = oauthCfg
	}
	if !oauthCfg.Enabled {
		return fmt.Errorf("请先在配置中为该服务器开启 oauth.enabled")
	}
	if oauthCfg.RedirectURI == "" {
		oauthCfg.RedirectURI = "http://127.0.0.1:33418/callback"
	}
	if !oauthCfg.PKCE {
		oauthCfg.PKCE = true
	}
	server.OAuth = oauthCfg
	oc := mcpcfg.OAuthConfig(server)

	redirect, err := url.Parse(oc.RedirectURI)
	if err != nil || redirect.Host == "" {
		return fmt.Errorf("redirect_uri 无效: %q", oc.RedirectURI)
	}
	ln, err := net.Listen("tcp", redirect.Host)
	if err != nil {
		return fmt.Errorf("监听回调地址 %s 失败: %w", redirect.Host, err)
	}
	type callback struct {
		code, state string
		err         error
	}
	cbCh := make(chan callback, 1)
	mux := http.NewServeMux()
	mux.HandleFunc(redirect.Path, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		code, state := q.Get("code"), q.Get("state")
		if e := q.Get("error"); e != "" {
			desc := q.Get("error_description")
			cbCh <- callback{err: fmt.Errorf("授权失败: %s %s", e, desc)}
			http.Error(w, "授权失败，可以关闭此页面。", http.StatusBadRequest)
			return
		}
		if code == "" {
			cbCh <- callback{err: errors.New("回调缺少 code")}
			http.Error(w, "授权失败：缺少 code", http.StatusBadRequest)
			return
		}
		cbCh <- callback{code: code, state: state}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, "<html><body><h3>ChatGo MCP 授权完成</h3><p>可以关闭此页面，回到终端查看结果。</p></body></html>")
	})
	srvHTTP := &http.Server{Handler: mux}
	go func() { _ = srvHTTP.Serve(ln) }()
	defer srvHTTP.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	var cli *client.Client
	switch server.Type {
	case config.MCPServerTypeStreamableHTTP:
		cli, err = client.NewOAuthStreamableHttpClient(server.URL, oc,
			mcptransport.WithHTTPBasicClient(netx.Client(0)))
	default:
		cli, err = client.NewOAuthSSEClient(server.URL, oc,
			mcptransport.WithHTTPClient(netx.Client(0)))
	}
	if err != nil {
		return fmt.Errorf("创建 MCP 客户端失败: %w", err)
	}
	defer cli.Close()
	if err := cli.Start(ctx); err != nil && !client.IsOAuthAuthorizationRequiredError(err) {
		return fmt.Errorf("连接 MCP 服务器失败: %w", err)
	}
	initReq := mcpgo.InitializeRequest{}
	initReq.Params.ProtocolVersion = mcpgo.LATEST_LEGACY_PROTOCOL_VERSION
	initReq.Params.ClientInfo = mcpgo.Implementation{Name: "ChatGo", Version: "1.0.0"}
	_, err = cli.Initialize(ctx, initReq)
	if err == nil {
		fmt.Printf("服务器 %s 已使用已保存的令牌连接成功，无需重新登录。\n", name)
		return nil
	}
	handler := client.GetOAuthHandler(err)
	if handler == nil {
		return fmt.Errorf("初始化失败: %w", err)
	}
	if handler.GetClientID() == "" {
		if err := handler.RegisterClient(ctx, "ChatGo"); err != nil {
			return fmt.Errorf("动态客户端注册失败（可在配置中手动填写 oauth.client_id）: %w", err)
		}
		oauthCfg.ClientID = handler.GetClientID()
		oauthCfg.ClientSecret = handler.GetClientSecret()
		oauthCfg.TokenEndpointAuthMethod = handler.GetTokenEndpointAuthMethod()
		if idx >= 0 {
			cfg.MCPServers[idx].OAuth = oauthCfg
			if err := config.SaveConfig(cfg); err != nil {
				return fmt.Errorf("保存客户端注册信息失败: %w", err)
			}
		}
	}
	state, err := client.GenerateState()
	if err != nil {
		return fmt.Errorf("生成 OAuth state 失败: %w", err)
	}
	verifier, err := client.GenerateCodeVerifier()
	if err != nil {
		return fmt.Errorf("生成 PKCE verifier 失败: %w", err)
	}
	challenge := client.GenerateCodeChallenge(verifier)
	authURL, err := handler.GetAuthorizationURL(ctx, state, challenge)
	if err != nil {
		return fmt.Errorf("获取授权地址失败: %w", err)
	}
	fmt.Println("请在浏览器中完成授权：")
	fmt.Println(authURL)
	_ = openBrowser(authURL)
	select {
	case cb := <-cbCh:
		if cb.err != nil {
			return cb.err
		}
		if cb.state != state {
			return errors.New("OAuth state 不匹配，已中止")
		}
		if err := handler.ProcessAuthorizationResponse(ctx, cb.code, cb.state, verifier); err != nil {
			return fmt.Errorf("换取令牌失败: %w", err)
		}
	case <-ctx.Done():
		return errors.New("等待授权超时")
	}
	fmt.Printf("授权成功，令牌已保存。现在可以启用 MCP 服务器 %s。\n", name)
	return nil
}

func openBrowser(u string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	default:
		if _, err := exec.LookPath("xdg-open"); err == nil {
			cmd = exec.Command("xdg-open", u)
		} else {
			return errors.New("no browser opener")
		}
	}
	cmd.Stdout = nil
	cmd.Stderr = nil
	return cmd.Start()
}

var _ = os.Getenv
var _ = strings.TrimSpace
