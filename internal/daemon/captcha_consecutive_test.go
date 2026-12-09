package daemon

import (
	"context"
	"testing"

	"github.com/Mefamex/GSBwifi-alive/internal/portal"
)

func TestCaptchaStreakResetsAfterNonCaptchaLoginFailure(t *testing.T) {
	fake := &fakePortal{}
	runner, _ := newTestDaemon(t, fake, nil, "")
	result := portal.CheckResult{Status: portal.StatusPortalLoginNeeded}

	fake.loginErr = &portal.Error{Code: portal.CodeCaptchaRequired}
	if err := runner.login(context.Background(), runner.newCycle(), result); err == nil {
		t.Fatal("captcha login error expected")
	}
	if runner.captchaStreak != 1 {
		t.Fatalf("captcha streak = %d, want 1", runner.captchaStreak)
	}

	fake.loginErr = &portal.Error{Code: portal.CodeNetworkError}
	if err := runner.login(context.Background(), runner.newCycle(), result); err == nil {
		t.Fatal("network login error expected")
	}
	if runner.captchaStreak != 0 {
		t.Fatalf("captcha streak = %d after non-CAPTCHA failure, want 0", runner.captchaStreak)
	}
}
