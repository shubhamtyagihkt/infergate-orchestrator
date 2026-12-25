// Package harness holds the infrastructure of the orchestrator's service level
// tests (SLTs): the real orchestrator and gateway binaries and the real model
// server they talk to. Every piece implements arena.LifeCycle.
package harness

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"go.versusclub.in/arena"
	"go.versusclub.in/arena/pkg/arenahttp"
)

// Service builds a real Go binary once (Start) and runs one instance of it per
// test case: a stub launches it and a cleaner stops it.
type Service struct {
	// Module is the directory holding the service's go.mod.
	Module string
	// Package is the main package, for example "./cmd/infergate".
	Package string

	tmp string
	bin string

	mu   sync.Mutex
	proc *process
}

var _ arena.LifeCycle = (*Service)(nil)

// Start builds the binary.
func (s *Service) Start(ctx context.Context) error {
	if _, err := os.Stat(filepath.Join(s.Module, "go.mod")); err != nil {
		return fmt.Errorf("no Go module at %s (see the Service level tests section of README.md): %w", s.Module, err)
	}
	tmp, err := os.MkdirTemp("", "orchestrator-slt-*")
	if err != nil {
		return err
	}
	s.tmp = tmp
	s.bin = filepath.Join(tmp, filepath.Base(s.Package))
	cmd := exec.CommandContext(ctx, "go", "build", "-o", s.bin, s.Package)
	cmd.Dir = s.Module
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("building %s: %v\n%s", s.Package, err, out)
	}
	return nil
}

// Stop stops a still-running instance and removes the binary.
func (s *Service) Stop(context.Context) error {
	err := s.StopInstance()
	if s.tmp != "" {
		return errors.Join(err, os.RemoveAll(s.tmp))
	}
	return err
}

type process struct {
	cmd  *exec.Cmd
	addr string
	logs *syncBuffer
	done chan struct{}
}

// launch starts an instance and waits until it accepts connections on addr.
// env is added to the environment, from which the OpenWeather key is removed,
// so that a test decides whether the instance has one.
func (s *Service) launch(addr string, env []string, args ...string) error {
	if err := s.StopInstance(); err != nil {
		return err
	}
	p := &process{addr: addr, logs: &syncBuffer{}, done: make(chan struct{})}
	p.cmd = exec.Command(s.bin, args...)
	p.cmd.Dir = s.tmp
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "OPENWEATHER_") {
			p.cmd.Env = append(p.cmd.Env, kv)
		}
	}
	p.cmd.Env = append(p.cmd.Env, env...)
	p.cmd.Stdout, p.cmd.Stderr = p.logs, p.logs
	if err := p.cmd.Start(); err != nil {
		return err
	}
	go func() { _ = p.cmd.Wait(); close(p.done) }()

	s.mu.Lock()
	s.proc = p
	s.mu.Unlock()

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-p.done:
			return fmt.Errorf("%s exited during startup:\n%s", s.Package, p.logs)
		default:
		}
		if c, err := net.DialTimeout("tcp", addr, 100*time.Millisecond); err == nil {
			return c.Close()
		}
		time.Sleep(20 * time.Millisecond)
	}
	return fmt.Errorf("%s did not listen on %s within 10s:\n%s", s.Package, addr, p.logs)
}

// StopInstance stops the running instance with SIGINT (graceful shutdown),
// killing it if it does not exit. It is a no-op when none is running.
func (s *Service) StopInstance() error {
	s.mu.Lock()
	p := s.proc
	s.mu.Unlock()
	if p == nil {
		return nil
	}
	select {
	case <-p.done:
		return nil
	default:
	}
	_ = p.cmd.Process.Signal(syscall.SIGINT)
	select {
	case <-p.done:
	case <-time.After(20 * time.Second):
		_ = p.cmd.Process.Kill()
		<-p.done
		return fmt.Errorf("%s did not shut down within 20s and was killed", s.Package)
	}
	return nil
}

// Cleaner stops the instance a Launch stub started.
func (s *Service) Cleaner() arena.Cleaner { return arena.CleanerFunc(s.StopInstance) }

// URL is the base URL of the running (or last) instance.
func (s *Service) URL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.proc == nil {
		return "http://service-not-launched.invalid"
	}
	return "http://" + s.proc.addr
}

// Client returns an HTTP client for the running instance.
func (s *Service) Client() *arenahttp.Client { return arenahttp.NewClient(s.URL()) }

// Logs returns what the running (or last) instance wrote.
func (s *Service) Logs() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.proc == nil {
		return ""
	}
	return s.proc.logs.String()
}

// FreeAddr returns a loopback address nothing listens on.
func FreeAddr() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer l.Close()
	return l.Addr().String(), nil
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}
