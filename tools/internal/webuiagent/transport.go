// Package webuiagent drives the module WebUI over the Chrome DevTools
// protocol: it reads the page's accessibility tree, operates controls by
// role and name, reads text and takes screenshots. It is for agents and
// acceptance scripts; the page's accessibility conventions are in
// docs/module-v2-webui.md「无障碍与自动化」.
//
// The websocket transport is chromedp's remote package and the protocol
// types come from cdproto; the session talks to one page target directly,
// as the WebView debug socket offers page targets only.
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

// AgentError is a connection, protocol or lookup failure; the command prints
// it and exits with 1.
type AgentError struct{ Msg string }

func (e *AgentError) Error() string { return e.Msg }

func agentErr(msg string) error { return &AgentError{msg} }

// ==================== transport: TCP or abstract Unix socket ====================

// findWebviewSocket is @webview_devtools_remote_<pid> from /proc/net/unix.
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

// endpoint is where the DevTools server listens.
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
		// A leading @ names an abstract socket, which Go spells the same way.
		return endpoint{"unix", s[5:]}, nil
	}
	return endpoint{}, agentErr("不认识的 --endpoint：" + s)
}

func (e endpoint) dial(ctx context.Context) (net.Conn, error) {
	d := net.Dialer{Timeout: 10 * time.Second}
	return d.DialContext(ctx, e.network, e.address)
}

// target is one entry of the /json list.
type target struct {
	Type                 string `json:"type"`
	URL                  string `json:"url"`
	Title                string `json:"title"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

// listTargets returns the page targets. The body is read by Content-Length:
// the debug port does not always close the connection.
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

// forward accepts one TCP connection on a loopback port and joins it to the
// endpoint, so the websocket client (which dials TCP) can reach a Unix socket.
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

// session is a DevTools session on one page target. Each command waits for
// its answer up to timeout and skips events and other answers.
type session struct {
	conn    *remote.Conn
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

// read reads the next message, closing the connection when none arrives in time.
func (s *session) read(msg *cdproto.Message) error {
	done := make(chan error, 1)
	go func() { done <- s.conn.Read(context.Background(), msg) }()
	select {
	case err := <-done:
		return err
	case <-time.After(s.timeout):
		s.conn.Close()
		<-done
		return agentErr("等应答超时")
	}
}

// call sends one command with params (a map or nil) and decodes its result.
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
	if err := s.conn.Write(context.Background(), msg); err != nil {
		return err
	}
	for {
		var m cdproto.Message
		if err := s.read(&m); err != nil {
			if errors.Is(err, io.EOF) {
				return agentErr("连接被对方关闭")
			}
			return err
		}
		if m.ID != s.next {
			continue
		}
		if m.Error != nil {
			return agentErr(method + ": " + m.Error.Message)
		}
		if result == nil || len(m.Result) == 0 {
			return nil
		}
		return jsonv2.Unmarshal(m.Result, result)
	}
}

// isVisible reports whether a page is shown: a WebView in the background is
// paused and does not answer, which counts as not visible.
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
		// The same page opened twice (main display and background virtual
		// display) has the same URL and title: take the one that is shown.
		for _, t := range pages {
			if isVisible(e, t) {
				return t, nil
			}
		}
	}
	return pages[0], nil
}
