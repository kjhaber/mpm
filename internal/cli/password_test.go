package cli

import (
	"errors"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/kjhaber/mpm/internal/touchid"
	"github.com/kjhaber/mpm/internal/touchid/touchidtest"
)

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestGetUsesEnvFirst(t *testing.T) {
	p := &PasswordSource{Env: envOf(map[string]string{"MPM_PASSWORD": "e"}),
		Prompt: func(string) (string, error) { t.Fatal("should not prompt"); return "", nil }}
	if got, err := p.Get("r"); err != nil || got != "e" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestGetCachesPerRepo(t *testing.T) {
	calls := 0
	p := &PasswordSource{Env: envOf(nil), Prompt: func(string) (string, error) { calls++; return "pw", nil }}
	_, _ = p.Get("a")
	_, _ = p.Get("a")
	_, _ = p.Get("b")
	if calls != 2 {
		t.Fatalf("calls=%d", calls)
	}
}

func TestGetWithoutPromptErrors(t *testing.T) {
	p := &PasswordSource{Env: envOf(nil)}
	if _, err := p.Get("r"); err == nil {
		t.Fatal("expected error")
	}
}

func TestInvalidateForcesReprompt(t *testing.T) {
	calls := 0
	p := &PasswordSource{Env: envOf(nil), Prompt: func(string) (string, error) { calls++; return "pw", nil }}
	_, _ = p.Get("a")
	p.Forget("a")
	_, _ = p.Get("a")
	if calls != 2 {
		t.Fatalf("calls=%d", calls)
	}
}

func TestGetNewMismatch(t *testing.T) {
	answers := []string{"one", "two"}
	p := &PasswordSource{Env: envOf(nil), Prompt: func(string) (string, error) {
		a := answers[0]
		answers = answers[1:]
		return a, nil
	}}
	if _, err := p.GetNew("r"); err == nil {
		t.Fatal("expected mismatch error")
	}
}

func TestGetNewMatchAndEnv(t *testing.T) {
	p := &PasswordSource{Env: envOf(nil), Prompt: func(string) (string, error) { return "same", nil }}
	if got, err := p.GetNew("r"); err != nil || got != "same" {
		t.Fatalf("%q %v", got, err)
	}
	p = &PasswordSource{Env: envOf(map[string]string{"MPM_PASSWORD": "e"}), Prompt: func(string) (string, error) { return "", errors.New("no") }}
	if got, err := p.GetNew("r"); err != nil || got != "e" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestGuardTerminalRestoresThenReraisesOnInterrupt(t *testing.T) {
	restored := make(chan struct{})
	reraised := make(chan os.Signal, 1)
	stop := guardTerminal(func() { close(restored) }, func(s os.Signal) { reraised <- s })
	defer stop()
	if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	select {
	case <-restored:
	case <-time.After(2 * time.Second):
		t.Fatal("terminal was not restored")
	}
	select {
	case s := <-reraised:
		if s != syscall.SIGINT {
			t.Fatalf("reraised %v", s)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("signal was not re-raised")
	}
}

func TestGuardTerminalStopDisarms(t *testing.T) {
	stop := guardTerminal(func() { t.Error("restore ran after stop") }, func(os.Signal) { t.Error("reraised after stop") })
	stop()
	time.Sleep(50 * time.Millisecond)
}

func TestGetUsesTouchIDBeforePrompt(t *testing.T) {
	f := touchidtest.NewFake()
	f.Items["r"] = "kpw"
	p := &PasswordSource{Env: envOf(nil), Keyring: f,
		Prompt: func(string) (string, error) { t.Fatal("should not prompt"); return "", nil }}
	for range 2 {
		if got, err := p.Get("r"); err != nil || got != "kpw" {
			t.Fatalf("%q %v", got, err)
		}
	}
	if f.Gets != 1 {
		t.Fatalf("Gets=%d", f.Gets)
	}
}

func TestGetEnvSkipsTouchID(t *testing.T) {
	f := touchidtest.NewFake()
	f.Items["r"] = "kpw"
	p := &PasswordSource{Env: envOf(map[string]string{"MPM_PASSWORD": "e"}), Keyring: f}
	if got, err := p.Get("r"); err != nil || got != "e" {
		t.Fatalf("%q %v", got, err)
	}
	if f.Gets != 0 {
		t.Fatalf("Gets=%d", f.Gets)
	}
}

func TestGetNotEnabledPrompts(t *testing.T) {
	f := touchidtest.NewFake()
	p := &PasswordSource{Env: envOf(nil), Keyring: f, Prompt: func(string) (string, error) { return "typed", nil }}
	if got, err := p.Get("r"); err != nil || got != "typed" {
		t.Fatalf("%q %v", got, err)
	}
	if f.Gets != 0 {
		t.Fatalf("Gets=%d", f.Gets)
	}
}

func TestGetTouchIDFailureFallsBackToPrompt(t *testing.T) {
	f := touchidtest.NewFake()
	f.Items["r"] = "kpw"
	f.GetErr = touchid.ErrCancelled
	p := &PasswordSource{Env: envOf(nil), Keyring: f, Prompt: func(string) (string, error) { return "typed", nil }}
	if got, err := p.Get("r"); err != nil || got != "typed" {
		t.Fatalf("%q %v", got, err)
	}
	if n := p.Rejected("r"); n != "" {
		t.Fatalf("notice for typed password: %q", n)
	}
	if !f.Enabled("r") {
		t.Fatal("typed password rejection removed the keychain item")
	}
}

func TestRejectedRemovesKeychainPassword(t *testing.T) {
	f := touchidtest.NewFake()
	f.Items["r"] = "kpw"
	prompts := 0
	p := &PasswordSource{Env: envOf(nil), Keyring: f, Prompt: func(string) (string, error) { prompts++; return "typed", nil }}
	_, _ = p.Get("r")
	want := "stored Touch ID password for r was rejected and has been removed; re-enable with: mpm repo touchid enable --repo r"
	if n := p.Rejected("r"); n != want {
		t.Fatalf("notice %q", n)
	}
	if f.Enabled("r") {
		t.Fatal("item not removed")
	}
	if got, _ := p.Get("r"); got != "typed" || prompts != 1 {
		t.Fatalf("after rejection: %q prompts=%d", got, prompts)
	}
}

func TestTypedIgnoresKeyringAndCache(t *testing.T) {
	f := touchidtest.NewFake()
	f.Items["r"] = "kpw"
	p := &PasswordSource{Env: envOf(nil), Keyring: f, Prompt: func(string) (string, error) { return "typed", nil }}
	if got, err := p.Typed("r"); err != nil || got != "typed" {
		t.Fatalf("%q %v", got, err)
	}
	if f.Gets != 0 {
		t.Fatalf("Gets=%d", f.Gets)
	}
}
