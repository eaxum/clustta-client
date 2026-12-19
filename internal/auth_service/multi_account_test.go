package auth_service

import (
	"errors"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestMultiAccountCacheLifecycle(t *testing.T) {
	keyring.MockInit()
	ResetAccountCache()
	t.Cleanup(func() {
		ResetAccountCache()
		keyring.MockInit()
	})

	first := NewOfflineAccountToken()
	if err := AddAccountToken(first); err != nil {
		t.Fatal(err)
	}

	// Simulate locked keyring after cache warm; cached reads should still succeed.
	keyring.MockInitWithError(errors.New("keyring locked"))
	cached, err := GetMultiAccountToken()
	if err != nil {
		t.Fatalf("expected cached token, got error: %v", err)
	}
	if cached.ActiveAccountId != first.User.Id {
		t.Fatalf("expected active account %q, got %q", first.User.Id, cached.ActiveAccountId)
	}

	// Mutating the returned map must not corrupt the cached copy.
	delete(cached.Accounts, first.User.Id)
	again, err := GetMultiAccountToken()
	if err != nil || len(again.Accounts) != 1 {
		t.Fatalf("returned map mutated cache: %#v, err=%v", again, err)
	}

	// Resetting cache forces a fresh keyring read (and does not cache locked errors).
	ResetAccountCache()
	empty, err := GetMultiAccountToken()
	if err != nil || len(empty.Accounts) != 0 {
		t.Fatalf("expected empty fallback on locked keyring, got %#v, err=%v", empty, err)
	}

	keyring.MockInit()
	if err := SetMultiAccountToken(MultiAccountToken{
		ActiveAccountId: first.User.Id,
		Accounts:        map[string]AccountToken{first.User.Id: first},
	}); err != nil {
		t.Fatal(err)
	}
	second := first
	second.User.Id = "second-user"
	second.AuthMode = AuthModeGlobal
	if err := AddAccountToken(second); err != nil {
		t.Fatal(err)
	}
	if err := SwitchToAccount(first.User.Id); err != nil {
		t.Fatal(err)
	}
	active, err := GetActiveAccountToken()
	if err != nil || active.User.Id != first.User.Id {
		t.Fatalf("expected active account %q after switch, got %#v, err=%v", first.User.Id, active, err)
	}
	if err := RemoveAccount(second.User.Id); err != nil {
		t.Fatal(err)
	}
	afterRemove, err := GetMultiAccountToken()
	if err != nil || len(afterRemove.Accounts) != 1 {
		t.Fatalf("expected 1 account after remove, got %#v, err=%v", afterRemove, err)
	}
}
