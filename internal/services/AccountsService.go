package services

import (
	"errors"
	"slices"

	"github.com/kauanpecanha/odsquiz-auth/internal/apperrors"
	"github.com/kauanpecanha/odsquiz-auth/internal/models"
	"github.com/kauanpecanha/odsquiz-auth/internal/repositories"
	"gorm.io/gorm"
)

const maxAccountsPageSize = 100

var metricsIntervals = []string{"day", "week", "month"}

// AccountsService answers the other services, which have no access to the accounts' tables.
type AccountsService struct {
	Repo    repositories.AccountsRepository
	Metrics repositories.MetricsRepository
}

func (s *AccountsService) Account(id string) (*models.Account, error) {
	account, err := s.Repo.FindAccount(id)
	return account, mapAccountError(err)
}

func (s *AccountsService) AccountByEmail(email string) (*models.Account, error) {
	account, err := s.Repo.FindAccountByEmail(email)
	return account, mapAccountError(err)
}

func (s *AccountsService) Place(id string) (*models.AccountPlace, error) {
	place, err := s.Repo.FindPlace(id)
	return place, mapAccountError(err)
}

func (s *AccountsService) List(filter models.AccountFilter) (*models.AccountPage, error) {
	if filter.Limit < 1 || filter.Limit > maxAccountsPageSize || filter.Offset < 0 {
		return nil, apperrors.BadRequest(apperrors.CodeInvalidRequest, nil)
	}
	return s.Repo.ListAccounts(filter)
}

func (s *AccountsService) Signups(filter models.MetricsFilter) ([]models.MetricsPoint, error) {
	if !slices.Contains(metricsIntervals, filter.Interval) {
		return nil, apperrors.BadRequest(apperrors.CodeInvalidRequest, nil)
	}
	return s.Metrics.Series(filter)
}

// Suspend blocks an account; administrators must lose the role first.
func (s *AccountsService) Suspend(id string, request models.AccountSuspensionRequest) (*models.AccountChange, error) {
	if request.Reason == "" || request.SuspendedAt.IsZero() {
		return nil, apperrors.BadRequest(apperrors.CodeInvalidRequest, nil)
	}

	return s.moderate(id, func(repo repositories.AccountsRepository, account *models.Account) (bool, error) {
		if account.Role == models.RoleAdmin {
			return false, apperrors.Conflict(apperrors.CodeTargetIsAdmin, nil)
		}
		if account.SuspendedAt != nil {
			return false, apperrors.Conflict(apperrors.CodeAlreadySuspended, nil)
		}
		return true, repo.SetSuspension(id, &request.SuspendedAt, &request.Reason)
	})
}

func (s *AccountsService) Reactivate(id string) (*models.AccountChange, error) {
	return s.moderate(id, func(repo repositories.AccountsRepository, account *models.Account) (bool, error) {
		if account.SuspendedAt == nil {
			return false, apperrors.Conflict(apperrors.CodeNotSuspended, nil)
		}
		return true, repo.SetSuspension(id, nil, nil)
	})
}

// ChangeRole reports no change when the account already has the role.
func (s *AccountsService) ChangeRole(id, role string) (*models.AccountChange, error) {
	if role != models.RoleUser && role != models.RoleAdmin {
		return nil, apperrors.BadRequest(apperrors.CodeInvalidRequest, nil)
	}

	return s.moderate(id, func(repo repositories.AccountsRepository, account *models.Account) (bool, error) {
		if account.Role == role {
			return false, nil
		}
		if role == models.RoleAdmin && account.SuspendedAt != nil {
			return false, apperrors.Conflict(apperrors.CodeTargetSuspended, nil)
		}
		return true, repo.SetRole(id, role)
	})
}

// moderate locks the account, applies the change and reads it again in one transaction.
func (s *AccountsService) moderate(id string, apply func(repositories.AccountsRepository, *models.Account) (bool, error)) (*models.AccountChange, error) {
	var change models.AccountChange

	err := s.Repo.Transaction(func(repo repositories.AccountsRepository) error {
		account, err := repo.LockAccount(id)
		if err != nil {
			return mapAccountError(err)
		}
		if change.Changed, err = apply(repo, account); err != nil {
			return err
		}

		moderated, err := repo.FindModerated(id)
		if err != nil {
			return err
		}
		change.Account = *moderated
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &change, nil
}

func mapAccountError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperrors.NotFound(apperrors.CodeUserNotFound, err)
	}
	return err
}
