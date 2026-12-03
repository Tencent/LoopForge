package repo

import (
	"errors"
	"testing"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

func TestGitHTTPActivationFailurePreservesLegacyAccount(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	const userID, host = 315, "accounts.example.test"
	if err := store.PutUser(domain.User{ID: userID, LoginName: "git-account-user"}); err != nil {
		t.Fatal(err)
	}
	legacy := gitHTTPCredentialRow{
		UserID: userID, ID: gitHTTPCredentialID(host), Host: host, Platform: domain.GitPlatformOther,
		Name: "Legacy", Token: "synthetic-legacy-test-token",
	}
	if err := store.DB.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	assertLegacy := func(t *testing.T) {
		t.Helper()
		items, err := store.GitHTTPCredentials(userID)
		got, available := store.GitHTTPCredentialForHost(t.Context(), userID, host)
		if err != nil || len(items) != 1 || !items[0].Active || !available || got.ID != legacy.ID || got.Token != legacy.Token {
			t.Fatal("legacy account was not retained as the active account")
		}
	}
	assertLegacy(t)
	if err := store.ActivateGitHTTPCredential(userID, legacy.ID); err != nil {
		t.Fatal(err)
	}

	updates := store.DB.Callback().Update()
	fail := errors.New("synthetic database failure during Git account activation")
	other := domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Host: host, Name: "New account", Platform: domain.GitPlatformOther, Active: true},
		Token:             "synthetic-new-test-token",
	}
	for _, failure := range []struct {
		name   string
		active bool
	}{
		{"clearing the previous selection", false},
		{"activating the new account", true},
	} {
		t.Run(failure.name, func(t *testing.T) {
			const callback = "test:reject_git_account_activation"
			if err := updates.Before("gorm:update").Register(callback, func(tx *gorm.DB) {
				flags, ok := tx.Statement.Dest.(map[string]any)
				flag, selecting := flags["active_for_host"].(bool)
				if ok && selecting && tx.Statement.Table == legacy.TableName() && flag == failure.active {
					_ = tx.AddError(fail)
				}
			}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := updates.Remove(callback); err != nil {
					t.Error(err)
				}
			})
			if err := store.SaveGitHTTPCredential(userID, "", other); !errors.Is(err, fail) {
				t.Fatalf("expected a failed selection: %v", err)
			}
			assertLegacy(t)
			var stored gitHTTPCredentialRow
			if err := store.DB.Select("active_for_host").Where("user_id = ? AND id = ?", userID, legacy.ID).Take(&stored).Error; err != nil || !stored.Active {
				t.Fatal("failed selection did not restore the persisted active flag")
			}
		})
	}
	if err := store.SaveGitHTTPCredential(userID, "", other); err != nil {
		t.Fatal(err)
	}
	if got, available := store.GitHTTPCredentialForHost(t.Context(), userID, host); !available || got.Token != other.Token || got.ID == legacy.ID {
		t.Fatal("retry did not activate the new account")
	}
}
