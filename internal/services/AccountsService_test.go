package services

import (
	"testing"
	"time"

	"github.com/kauanpecanha/odsquiz-auth/internal/apperrors"
	"github.com/kauanpecanha/odsquiz-auth/internal/models"
	"github.com/kauanpecanha/odsquiz-auth/internal/repositories"
	"gorm.io/gorm"
)

type fakeAccounts struct {
	repositories.AccountsRepository
	accounts map[string]models.ModeratedAccount
	writes   int
}

func newFakeAccounts() *fakeAccounts {
	suspendedAt := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	reason := "spam"
	return &fakeAccounts{accounts: map[string]models.ModeratedAccount{
		"user":      {ID: "user", Role: models.RoleUser},
		"admin":     {ID: "admin", Role: models.RoleAdmin},
		"suspended": {ID: "suspended", Role: models.RoleUser, SuspendedAt: &suspendedAt, SuspensionReason: &reason},
	}}
}

func (r *fakeAccounts) Transaction(fn func(repositories.AccountsRepository) error) error {
	return fn(r)
}

func (r *fakeAccounts) LockAccount(id string) (*models.Account, error) {
	account, ok := r.accounts[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return &models.Account{ID: id, Role: account.Role, SuspendedAt: account.SuspendedAt}, nil
}

func (r *fakeAccounts) FindModerated(id string) (*models.ModeratedAccount, error) {
	account := r.accounts[id]
	return &account, nil
}

func (r *fakeAccounts) SetSuspension(id string, suspendedAt *time.Time, reason *string) error {
	account := r.accounts[id]
	account.SuspendedAt, account.SuspensionReason = suspendedAt, reason
	r.accounts[id] = account
	r.writes++
	return nil
}

func (r *fakeAccounts) SetRole(id, role string) error {
	account := r.accounts[id]
	account.Role = role
	r.accounts[id] = account
	r.writes++
	return nil
}

func assertAccountsCode(t *testing.T, err error, code apperrors.Code) {
	t.Helper()
	appErr, ok := apperrors.From(err)
	if !ok || appErr.Code != code {
		t.Fatalf("expected %s, got %v", code, err)
	}
}

func TestAccountsSuspend(t *testing.T) {
	request := models.AccountSuspensionRequest{Reason: "conteúdo ofensivo", SuspendedAt: time.Now()}
	rejections := map[string]apperrors.Code{
		"admin":     apperrors.CodeTargetIsAdmin,
		"suspended": apperrors.CodeAlreadySuspended,
		"missing":   apperrors.CodeUserNotFound,
	}
	for id, code := range rejections {
		repo := newFakeAccounts()
		_, err := (&AccountsService{Repo: repo}).Suspend(id, request)
		assertAccountsCode(t, err, code)
		if repo.writes != 0 {
			t.Fatalf("%s: a rejected request changed the account", id)
		}
	}

	service := &AccountsService{Repo: newFakeAccounts()}
	_, err := service.Suspend("user", models.AccountSuspensionRequest{Reason: "motivo"})
	assertAccountsCode(t, err, apperrors.CodeInvalidRequest)

	change, err := service.Suspend("user", request)
	if err != nil || !change.Changed || !change.Account.SuspendedAt.Equal(request.SuspendedAt) || *change.Account.SuspensionReason != request.Reason {
		t.Fatalf("suspension failed: %+v, %v", change, err)
	}
}

func TestAccountsReactivate(t *testing.T) {
	service := &AccountsService{Repo: newFakeAccounts()}

	_, err := service.Reactivate("user")
	assertAccountsCode(t, err, apperrors.CodeNotSuspended)

	change, err := service.Reactivate("suspended")
	if err != nil || !change.Changed || change.Account.SuspendedAt != nil || change.Account.SuspensionReason != nil {
		t.Fatalf("reactivation failed: %+v, %v", change, err)
	}
}

func TestAccountsChangeRole(t *testing.T) {
	repo := newFakeAccounts()
	service := &AccountsService{Repo: repo}

	_, err := service.ChangeRole("user", "owner")
	assertAccountsCode(t, err, apperrors.CodeInvalidRequest)
	_, err = service.ChangeRole("suspended", models.RoleAdmin)
	assertAccountsCode(t, err, apperrors.CodeTargetSuspended)

	change, err := service.ChangeRole("user", models.RoleUser)
	if err != nil || change.Changed || repo.writes != 0 {
		t.Fatalf("the same role must change nothing: %+v, %v", change, err)
	}

	change, err = service.ChangeRole("user", models.RoleAdmin)
	if err != nil || !change.Changed || change.Account.Role != models.RoleAdmin {
		t.Fatalf("promotion failed: %+v, %v", change, err)
	}
	change, err = service.ChangeRole("admin", models.RoleUser)
	if err != nil || !change.Changed || change.Account.Role != models.RoleUser {
		t.Fatalf("demotion failed: %+v, %v", change, err)
	}
}
