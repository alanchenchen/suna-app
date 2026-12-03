//go:build darwin || windows

package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestObserveProcessIsReadOnly(t *testing.T) {
	if _, err := ObserveProcess(0); err == nil {
		t.Fatal("accepted PID 0")
	}
	p, err := ObserveProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if exited, err := p.Exited(); exited || err != nil {
		t.Fatalf("current process: exited=%v, err=%v", exited, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := p.Wait(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled wait: %v", err)
	}
	p.Close()
	if exited, err := p.Exited(); exited || err == nil {
		t.Fatalf("closed observation: exited=%v, err=%v", exited, err)
	}
}

func TestObserveProcessMatchesOnlyOriginalExecutable(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err = filepath.EvalSymlinks(binary)
	if err != nil {
		t.Fatal(err)
	}
	selected, err := os.Lstat(binary)
	if err != nil || !os.SameFile(selected, selected) {
		t.Fatalf("capture test executable: %v", err)
	}
	p, err := ObserveProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if !p.MatchesExecutable(binary, selected) {
		t.Fatal("did not verify the running test executable")
	}
	other := filepath.Join(t.TempDir(), filepath.Base(binary))
	if err := os.WriteFile(other, []byte("not the running image"), 0o600); err != nil {
		t.Fatal(err)
	}
	unselected, err := os.Lstat(other)
	if err != nil {
		t.Fatal(err)
	}
	if p.MatchesExecutable(other, unselected) || p.MatchesExecutable(binary, unselected) {
		t.Fatal("accepted a mismatched executable path or file identity")
	}
	p.Close()
	if p.MatchesExecutable(binary, selected) {
		t.Fatal("accepted a closed observation")
	}
}
