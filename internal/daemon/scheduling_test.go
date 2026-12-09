package daemon

import (
	"context"
	"testing"

	"github.com/Mefamex/GSBwifi-alive/internal/plugin"
	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

func TestRunComputesNextDelayOncePerCycle(t *testing.T) {
	loginNeeded := portal.CheckResult{Status: portal.StatusPortalLoginNeeded}
	fake := &fakePortal{
		constant: &loginNeeded,
		loginErr: &portal.Error{Code: portal.CodeCaptchaRequired},
	}
	runner, _ := newTestDaemon(t, fake, nil, "")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runner.onCycle = func(plugin.Status) { cancel() }

	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	if got, want := runner.failures, 1; got != want {
		t.Fatalf("failure count advanced %d times in one cycle, want %d", got, want)
	}
}
