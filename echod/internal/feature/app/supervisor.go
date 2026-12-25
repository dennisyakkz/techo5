package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// State is where the app is, for the page to say why there is nothing on it yet.
type State int

const (
	// Missing: there is no app at Files.Current.
	Missing State = iota
	// Starting: it is being started, or started again after it stopped.
	Starting
	// Running: it is running.
	Running
)

// Supervisor keeps the app at Files.Current running. The zero value of the times takes the defaults.
type Supervisor struct {
	Files Files
	// OSVersion is the daemon's version, told to the app.
	OSVersion string

	// TrialFor is how long a version just put in place must run before it is kept: one that stops
	// sooner, for any reason but RestartCode, is put by and the version before it started again.
	TrialFor time.Duration
	// LookEvery is how often a missing app is looked for again, so one copied onto the device starts
	// without a restart of the daemon.
	LookEvery time.Duration
	// StopWithin is how long a stopped daemon gives the app to finish after SIGTERM.
	StopWithin time.Duration

	mu     sync.Mutex
	state  State
	starts uint64 // how many times the app was started, so one run is told from the next
}

const (
	defaultTrial     = 2 * time.Minute
	defaultLookEvery = 10 * time.Second
	defaultStop      = 5 * time.Second
	// logMax is how large the app's log grows before it is moved to Log+".1" and started again.
	logMax = 1 << 20
	// settledAfter is how long a run must last for the waits between restarts to start over.
	settledAfter = time.Minute
	maxWait      = time.Minute
	// aliveEvery is how often a running app is marked running (Files.Alive).
	aliveEvery = time.Minute
)

func (s *Supervisor) trialFor() time.Duration   { return or(s.TrialFor, defaultTrial) }
func (s *Supervisor) lookEvery() time.Duration  { return or(s.LookEvery, defaultLookEvery) }
func (s *Supervisor) stopWithin() time.Duration { return or(s.StopWithin, defaultStop) }

func or(d, def time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return def
}

// State says where the app is.
func (s *Supervisor) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Starts is how many times the app was started: it changes with each run.
func (s *Supervisor) Starts() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.starts
}

func (s *Supervisor) setState(st State) {
	s.mu.Lock()
	s.state = st
	s.mu.Unlock()
}

// Run keeps the app running until ctx ends.
func (s *Supervisor) Run(ctx context.Context) error {
	f := s.Files
	// A new version left by an app whose exit was never seen - the power went - is put in place now,
	// on trial as any other.
	trial, err := f.promote()
	if err != nil {
		slog.Warn("app: the new version was not taken", "err", err)
	}
	rolledBack := ""
	fails := 0
	for ctx.Err() == nil {
		if err := checkBinary(f.Current()); err != nil {
			s.setState(Missing)
			if !errors.Is(err, os.ErrNotExist) {
				slog.Warn("app: what is there is no app", "err", err)
				if ok, _ := f.rollback(); ok {
					continue
				}
			}
			sleep(ctx, s.lookEvery())
			continue
		}
		s.setState(Starting)
		began := time.Now()
		code := s.runOnce(ctx, rolledBack)
		if ctx.Err() != nil {
			break
		}
		ran := time.Since(began)

		if code == RestartCode {
			ok, err := f.promote()
			switch {
			case err != nil:
				slog.Warn("app: the new version was not taken", "err", err)
			case ok:
				slog.Info("app: a new version is in place", "sha256", sum(f.Current()))
				trial, rolledBack, fails = true, "", 0
				continue
			}
			s.setState(Starting)
			sleep(ctx, 200*time.Millisecond)
			continue
		}
		if trial && ran < s.trialFor() {
			bad := sum(f.Current())
			if ok, err := f.rollback(); ok {
				slog.Warn("app: the new version stopped on trial; back to the one before", "code", code, "ran", ran.Round(time.Second), "sha256", bad)
				trial, rolledBack, fails = false, bad, 0
				continue
			} else if err != nil {
				slog.Warn("app: going back to the version before failed", "err", err)
			}
		}
		if ran >= s.trialFor() {
			trial = false
		}
		if ran >= settledAfter {
			fails = 0
		}
		wait := min(time.Second<<min(fails, 6), maxWait)
		fails++
		slog.Info("app: stopped; starting it again", "code", code, "ran", ran.Round(time.Second), "after", wait)
		s.setState(Starting)
		sleep(ctx, wait)
	}
	s.setState(Missing)
	return nil
}

// runOnce runs the app until it exits or ctx ends, and says its exit code: -1 for one that did not
// start or was killed.
func (s *Supervisor) runOnce(ctx context.Context, rolledBack string) int {
	f := s.Files
	if err := os.MkdirAll(f.Data(), 0o700); err != nil {
		slog.Warn("app: no data directory", "err", err)
	}
	if err := os.MkdirAll(f.Share(), 0o755); err != nil {
		slog.Warn("app: no share directory", "err", err)
	}
	_ = os.Chmod(f.Share(), 0o755)
	if err := os.MkdirAll(f.Announce(), 0o755); err != nil {
		slog.Warn("app: no announce directory", "err", err)
	}
	_ = os.Remove(f.Socket) // the app listens afresh; one left by the run before is dead
	if dir := filepath.Dir(f.Socket); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}

	logw := openLog(f.Log())
	defer logw.Close()

	cmd := exec.Command(f.Current())
	cmd.Dir = f.Data()
	cmd.Stdout, cmd.Stderr = logw, logw
	cmd.Env = append(os.Environ(),
		"TECHO5_APP_PROTOCOL="+strconv.Itoa(Protocol),
		"TECHO5_APP_SOCKET="+f.Socket,
		"TECHO5_APP_DATA="+f.Data(),
		"TECHO5_APP_SHARE="+f.Share(),
		"TECHO5_APP_NEW="+f.New(),
		"TECHO5_OS_VERSION="+s.OSVersion,
		"HOME="+f.Data(),
	)
	if rolledBack != "" {
		cmd.Env = append(cmd.Env, "TECHO5_APP_ROLLED_BACK="+rolledBack)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		slog.Warn("app: would not start", "err", err)
		return -1
	}
	s.mu.Lock()
	s.starts++
	s.mu.Unlock()
	s.setState(Running)
	f.touchAlive()
	slog.Info("app: started", "pid", cmd.Process.Pid)

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	// Alive is touched while it runs (Files.Alive), from its start on.
	stopAlive := make(chan struct{})
	defer close(stopAlive)
	go func() {
		t := time.NewTicker(aliveEvery)
		defer t.Stop()
		for {
			select {
			case <-stopAlive:
				return
			case <-t.C:
				f.touchAlive()
			}
		}
	}()
	select {
	case err := <-done:
		return exitCode(err)
	case <-ctx.Done():
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(s.stopWithin()):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-done
		}
		return -1
	}
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	return -1
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

// logFile is the app's log, moved to path+".1" and started again whenever it passes logMax.
type logFile struct {
	mu   sync.Mutex
	path string
	f    *os.File
	size int64
}

func openLog(path string) io.WriteCloser {
	l := &logFile{path: path}
	l.open()
	return l
}

func (l *logFile) open() {
	if fi, err := os.Stat(l.path); err == nil && fi.Size() >= logMax {
		_ = os.Rename(l.path, l.path+".1")
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		l.f, l.size = nil, 0
		return
	}
	fi, _ := f.Stat()
	l.f, l.size = f, fi.Size()
}

func (l *logFile) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return len(p), nil // no log is no reason to stop the app
	}
	if l.size+int64(len(p)) > logMax {
		l.f.Close()
		l.open()
		if l.f == nil {
			return len(p), nil
		}
	}
	n, err := l.f.Write(p)
	l.size += int64(n)
	return n, err
}

func (l *logFile) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	return l.f.Close()
}
