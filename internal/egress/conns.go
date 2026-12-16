package egress

import (
	"context"
	"net"
	"sync"
)

type sessionKey struct{}

// WithSession stores the session id for the dialer that tracks live sockets.
func WithSession(ctx context.Context, sessionID string) context.Context {
	return context.WithValue(ctx, sessionKey{}, sessionID)
}

func sessionFrom(ctx context.Context) string {
	id, _ := ctx.Value(sessionKey{}).(string)
	return id
}

// ConnSet tracks live upstream sockets so a class raise can close them.
type ConnSet struct {
	mu   sync.Mutex
	live map[string][]net.Conn
}

// NewConnSet returns an empty set.
func NewConnSet() *ConnSet {
	return &ConnSet{live: map[string][]net.Conn{}}
}

// Track registers conn under the session. Closing the returned conn removes it.
func (c *ConnSet) Track(sessionID string, conn net.Conn) net.Conn {
	if c == nil || sessionID == "" || conn == nil {
		return conn
	}
	wrapped := &trackedConn{Conn: conn, drop: func() { c.forget(sessionID, conn) }}
	c.mu.Lock()
	c.live[sessionID] = append(c.live[sessionID], wrapped)
	c.mu.Unlock()
	return wrapped
}

// Close shuts every live socket for the session and returns how many were closed.
func (c *ConnSet) Close(sessionID string) int {
	if c == nil || sessionID == "" {
		return 0
	}
	c.mu.Lock()
	conns := c.live[sessionID]
	delete(c.live, sessionID)
	c.mu.Unlock()
	closed := 0
	for _, conn := range conns {
		if err := conn.Close(); err == nil {
			closed++
		}
	}
	return closed
}

func (c *ConnSet) forget(sessionID string, conn net.Conn) {
	c.mu.Lock()
	defer c.mu.Unlock()
	kept := c.live[sessionID][:0]
	for _, item := range c.live[sessionID] {
		inner := item
		if tracked, ok := item.(*trackedConn); ok {
			inner = tracked.Conn
		}
		if inner == conn {
			continue
		}
		kept = append(kept, item)
	}
	if len(kept) == 0 {
		delete(c.live, sessionID)
		return
	}
	c.live[sessionID] = kept
}

type trackedConn struct {
	net.Conn
	once sync.Once
	drop func()
}

func (c *trackedConn) Close() error {
	c.once.Do(func() {
		if c.drop != nil {
			c.drop()
		}
	})
	return c.Conn.Close()
}
