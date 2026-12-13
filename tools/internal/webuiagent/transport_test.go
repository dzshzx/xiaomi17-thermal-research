package webuiagent

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/chromedp/cdproto"
)

type eventConn struct {
	closed chan struct{}
	count  int
}

func (c *eventConn) Close() error                                  { close(c.closed); return nil }
func (c *eventConn) Write(context.Context, *cdproto.Message) error { return nil }
func (c *eventConn) Read(_ context.Context, msg *cdproto.Message) error {
	select {
	case <-c.closed:
		return context.Canceled
	case <-time.After(2 * time.Second):
		c.count++
		if c.count == 3 {
			msg.ID = 1
		}
		return nil
	}
}

func TestCommandDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := session{conn: &eventConn{closed: make(chan struct{})}, timeout: 5 * time.Second}
		start := time.Now()
		err := s.call("Test", nil, nil)
		if err == nil || err.Error() != "等应答超时" || time.Since(start) != s.timeout {
			t.Fatalf("无关事件延长了命令期限，耗时 %v，错误 %v", time.Since(start), err)
		}
	})
}
