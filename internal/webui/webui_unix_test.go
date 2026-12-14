//go:build unix

package webui

import (
	"context"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/weldnor/backlog/internal/store"
)

// TestServeShutsDownOnInterrupt covers the real signal wiring. Windows has no
// way for a process to send itself an interrupt, so there the same path is
// covered end to end by TestServeAPIMatchesCLI, which interrupts a child.
func TestServeShutsDownOnInterrupt(t *testing.T) {
	st, err := store.Init(t.TempDir())
	if err != nil {
		t.Fatalf("store.Init: %v", err)
	}

	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- Serve(context.Background(), st, Options{Port: 0, Ready: func(url string) { ready <- url }})
	}()

	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("server never became ready")
	}

	if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
		t.Fatalf("sending SIGINT to self: %v", err)
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve returned %v after an interrupt, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return within the shutdown timeout after SIGINT")
	}
}
