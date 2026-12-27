package traefikfilter

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// maxConnections bounds what a proxy gone wrong can hold open.
const maxConnections = 32

// Serve answers on the socket in dir from the engine at dockerSocket until ctx ends and then returns nil. The
// folder stays: a running container has it mounted. watched is called each time the provider starts to watch the
// containers, which a proxy that was started or lost the socket does, and must not block.
func Serve(ctx context.Context, dir, dockerSocket string, log *slog.Logger, watched func()) error {
	l, err := listen(dir)
	if err != nil {
		return err
	}
	f := newFilter(dockerSocket, log, watched)
	defer f.engine.CloseIdleConnections()
	srv := &http.Server{
		Handler:                      f,
		BaseContext:                  func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout:            10 * time.Second,
		WriteTimeout:                 2 * engineTimeout,
		IdleTimeout:                  2 * time.Minute,
		MaxHeaderBytes:               16 << 10,
		DisableGeneralOptionsHandler: true,
		ErrorLog:                     slog.NewLogLogger(log.Handler(), slog.LevelDebug),
	}
	stop := context.AfterFunc(ctx, func() { _ = srv.Close() })
	defer stop()
	if err := srv.Serve(&limitListener{Listener: l, slots: make(chan struct{}, maxConnections), closed: make(chan struct{})}); ctx.Err() == nil {
		return fmt.Errorf("serve %s: %w", dir, err)
	}
	return nil
}

// listen opens the socket for root alone. The folder is made only where it is missing and never removed; one
// that Docker made for a mount before the boot rules ran gets its mode back.
func listen(dir string) (net.Listener, error) {
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		if err = os.Mkdir(dir, 0o700); err == nil {
			info, err = os.Lstat(dir)
		}
	}
	if err != nil {
		return nil, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || !ok {
		return nil, fmt.Errorf("%s is not a folder", dir)
	}
	if int(st.Uid) != os.Geteuid() || int(st.Gid) != os.Getegid() {
		if err := os.Chown(dir, os.Geteuid(), os.Getegid()); err != nil {
			return nil, err
		}
	}
	if info.Mode() != fs.ModeDir|0o700 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return nil, err
		}
	}
	path := filepath.Join(dir, SocketName)
	if err := removeStale(path); err != nil {
		return nil, err
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = l.Close()
		return nil, err
	}
	return l, nil
}

// removeStale removes the socket a killed service left, never one that still answers and never another file.
func removeStale(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode().Type() != fs.ModeSocket {
		return fmt.Errorf("%s is not a socket", path)
	}
	if c, err := net.DialTimeout("unix", path, time.Second); err == nil {
		_ = c.Close()
		return fmt.Errorf("%s is already served", path)
	}
	return os.Remove(path)
}

type limitListener struct {
	net.Listener
	slots  chan struct{}
	closed chan struct{}
	once   sync.Once
}

func (l *limitListener) Accept() (net.Conn, error) {
	select {
	case l.slots <- struct{}{}:
	case <-l.closed:
		return nil, net.ErrClosed
	}
	c, err := l.Listener.Accept()
	if err != nil {
		<-l.slots
		return nil, err
	}
	return &limitConn{Conn: c, release: sync.OnceFunc(func() { <-l.slots })}, nil
}

func (l *limitListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return l.Listener.Close()
}

type limitConn struct {
	net.Conn
	release func()
}

func (c *limitConn) Close() error {
	defer c.release()
	return c.Conn.Close()
}
