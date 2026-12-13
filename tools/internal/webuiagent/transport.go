// Package webuiagent 通过 Chrome DevTools 协议驱动模块 WebUI：
// 读取页面无障碍树、按角色与名称操作控件、读取文本并截图。
// 主要供 agent 与验收脚本使用；页面的无障碍约定见 docs/webui.md「无障碍与自动化」。
//
// WebSocket 传输基于 chromedp 的 remote 包，协议类型来自 cdproto；
// 会话直接连接单个页面目标，因为 WebView 调试套接字仅提供页面类型目标。
package webuiagent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/chromedp/cdproto"
	"github.com/chromedp/cdproto/cdp/jsonv2"
	"github.com/chromedp/chromedp/remote"
)

// AgentError 表示连接、协议或目标查找失败；命令打印该错误并以退出码 1 退出。
type AgentError struct{ Msg string }

func (e *AgentError) Error() string { return e.Msg }

func agentErr(msg string) error { return &AgentError{msg} }

// ==================== 传输层：TCP 或抽象 Unix 套接字 ====================

// findWebviewSocket 从 /proc/net/unix 查找 `@webview_devtools_remote_<pid>`。
func findWebviewSocket() (string, error) {
	f, err := os.Open("/proc/net/unix")
	if err != nil {
		return "", err
	}
	defer f.Close()
	best := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if line := sc.Text(); strings.Contains(line, "webview_devtools_remote") {
			fields := strings.Fields(line)
			if name := fields[len(fields)-1]; name > best {
				best = name
			}
		}
	}
	if best == "" {
		return "", agentErr("没找到 webview_devtools_remote_*：先在管理器设置里打开 WebView 调试，并把模块页面开在前台")
	}
	return "unix:" + best, nil
}

// endpoint 表示 DevTools 服务端监听地址。
type endpoint struct{ network, address string }

func parseEndpoint(s string) (endpoint, error) {
	if s == "webview" {
		var err error
		if s, err = findWebviewSocket(); err != nil {
			return endpoint{}, err
		}
	}
	switch {
	case strings.HasPrefix(s, "tcp:"):
		i := strings.LastIndex(s[4:], ":")
		if i < 0 {
			return endpoint{}, agentErr("不认识的 --endpoint：" + s)
		}
		return endpoint{"tcp", s[4:]}, nil
	case strings.HasPrefix(s, "unix:"):
		// 前导 `@` 表示抽象套接字，Go 的写法与之相同。
		return endpoint{"unix", s[5:]}, nil
	}
	return endpoint{}, agentErr("不认识的 --endpoint：" + s)
}

func (e endpoint) dial(ctx context.Context) (net.Conn, error) {
	d := net.Dialer{Timeout: 10 * time.Second}
	return d.DialContext(ctx, e.network, e.address)
}

// target 表示 `/json` 列表中的单个调试目标条目。
type target struct {
	Type                 string `json:"type"`
	URL                  string `json:"url"`
	Title                string `json:"title"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

// listTargets 返回所有页面调试目标。响应体按 Content-Length 读取：调试端口并不总会主动关闭连接。
func listTargets(e endpoint) ([]target, error) {
	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			DialContext:       func(ctx context.Context, _, _ string) (net.Conn, error) { return e.dial(ctx) },
			DisableKeepAlives: true,
		},
	}
	resp, err := client.Get("http://localhost/json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, agentErr("调试端口返回：" + resp.Proto + " " + resp.Status)
	}
	var all []target
	if err := json.NewDecoder(resp.Body).Decode(&all); err != nil {
		return nil, err
	}
	var pages []target
	for _, t := range all {
		if t.Type == "page" {
			pages = append(pages, t)
		}
	}
	return pages, nil
}

// forward 在本地回环端口接受一个 TCP 连接并桥接到目标端点，使仅支持 TCP 的 WebSocket 客户端
// 能够访问 Unix 套接字。
func forward(e endpoint) (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	go func() {
		defer ln.Close()
		c, err := ln.Accept()
		if err != nil {
			return
		}
		u, err := e.dial(context.Background())
		if err != nil {
			c.Close()
			return
		}
		go func() { io.Copy(u, c); u.Close() }()
		io.Copy(c, u)
		c.Close()
	}()
	return ln.Addr().String(), nil
}

// session 表示单个页面目标上的 DevTools 会话。每条命令在超时前等待自身响应，
// 期间跳过事件通知与其他命令的响应。
type session struct {
	conn interface {
		Read(context.Context, *cdproto.Message) error
		Write(context.Context, *cdproto.Message) error
		Close() error
	}
	next    int64
	timeout time.Duration
}

func dialPage(e endpoint, t target, timeout time.Duration) (*session, error) {
	parts := strings.SplitN(t.WebSocketDebuggerURL, "/", 4)
	if len(parts) < 4 {
		return nil, agentErr("页面没有 webSocketDebuggerUrl")
	}
	host := e.address
	if e.network != "tcp" {
		var err error
		if host, err = forward(e); err != nil {
			return nil, err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	conn, err := remote.DialContext(ctx, "ws://"+host+"/"+parts[3], remote.WithConnHTTPHeader(http.Header{"Host": {"localhost"}}))
	if err != nil {
		return nil, agentErr("WebSocket 握手失败：" + err.Error())
	}
	return &session{conn: conn, timeout: timeout}, nil
}

func (s *session) close() { s.conn.Close() }

// call 发送带 params（map 或 nil）的单条命令并解码返回结果。
func (s *session) call(method string, params map[string]any, result any) error {
	s.next++
	if params == nil {
		params = map[string]any{}
	}
	p, err := jsonv2.Marshal(params)
	if err != nil {
		return err
	}
	msg := &cdproto.Message{ID: s.next, Method: cdproto.MethodType(method), Params: p}
	// remote.Conn 不使用传入的上下文，整条命令共用一个计时器，超时关闭连接以中断读写。
	done := make(chan error, 1)
	go func() { done <- s.exchange(msg, result) }()
	timer := time.NewTimer(s.timeout)
	defer timer.Stop()
	select {
	case err := <-done:
		return err
	case <-timer.C:
		s.close()
		<-done
		return agentErr("等应答超时")
	}
}

func (s *session) exchange(msg *cdproto.Message, result any) error {
	if err := s.conn.Write(context.Background(), msg); err != nil {
		return err
	}
	for {
		var m cdproto.Message
		if err := s.conn.Read(context.Background(), &m); err != nil {
			if errors.Is(err, io.EOF) {
				return agentErr("连接被对方关闭")
			}
			return err
		}
		if m.ID != msg.ID {
			continue
		}
		if m.Error != nil {
			return agentErr(string(msg.Method) + ": " + m.Error.Message)
		}
		if result == nil || len(m.Result) == 0 {
			return nil
		}
		return jsonv2.Unmarshal(m.Result, result)
	}
}

// isVisible 判断页面当前是否可见：处于后台的 WebView 会被系统暂停而不应答，
// 此时视为不可见。
func isVisible(e endpoint, t target) bool {
	s, err := dialPage(e, t, 3*time.Second)
	if err != nil {
		return false
	}
	defer s.close()
	var r struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
	}
	err = s.call("Runtime.evaluate", map[string]any{"expression": "document.visibilityState", "returnByValue": true}, &r)
	return err == nil && string(r.Result.Value) == `"visible"`
}

func pickTarget(e endpoint, match string) (target, error) {
	pages, err := listTargets(e)
	if err != nil {
		return target{}, err
	}
	if match != "" {
		var kept []target
		for _, t := range pages {
			if strings.Contains(t.URL, match) || strings.Contains(t.Title, match) {
				kept = append(kept, t)
			}
		}
		pages = kept
	}
	if len(pages) == 0 {
		suffix := ""
		if match != "" {
			suffix = "（--match " + match + "）"
		}
		return target{}, agentErr("没有可连接的页面" + suffix)
	}
	if len(pages) > 1 {
		// 同一页面在主屏与后台虚拟屏同时打开时 URL 和标题相同：优先选择正在显示的那一个。
		for _, t := range pages {
			if isVisible(e, t) {
				return t, nil
			}
		}
	}
	return pages[0], nil
}
