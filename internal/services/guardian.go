package services

import (
	"errors"
	"log"
	"strings"
	"time"
	_ "time/tzdata" // the runtime image ships no zoneinfo

	"github.com/kauanpecanha/odsquiz-auth/internal/apperrors"
	"github.com/kauanpecanha/odsquiz-auth/internal/models"
	"github.com/kauanpecanha/odsquiz-auth/internal/utils"
	"gorm.io/gorm"
)

const (
	// GuardianAge is the age below which an account works only after a guardian approves it.
	GuardianAge = 16
	// AdultAge is the age a guardian must have.
	AdultAge = 18
	// maxAge bounds the birth dates accepted, to catch typing mistakes.
	maxAge = 120
	// ApprovalDays is how long an account under GuardianAge waits for its first approval before it is
	// deleted, since the data of a child cannot be kept without the guardian's consent.
	ApprovalDays = 30
)

var brazil = mustLoadLocation()

func mustLoadLocation() *time.Location {
	location, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		panic(err)
	}
	return location
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// today is the current date in Brazil, at midnight UTC like the stored birth dates.
func (s *Service) today() time.Time {
	local := s.now().In(brazil)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}

// ageOn returns the completed years of someone born on birthDate; a February 29 birthday counts on
// March 1 in common years.
func ageOn(birthDate, today time.Time) int {
	age := today.Year() - birthDate.Year()
	if today.Month() < birthDate.Month() || (today.Month() == birthDate.Month() && today.Day() < birthDate.Day()) {
		age--
	}
	return age
}

func (s *Service) parseBirthDate(value string) (time.Time, error) {
	birthDate, err := time.Parse(time.DateOnly, strings.TrimSpace(value))
	if err != nil {
		return time.Time{}, apperrors.BadRequest(apperrors.CodeInvalidBirthDate, err)
	}
	today := s.today()
	if birthDate.After(today) || ageOn(birthDate, today) > maxAge {
		return time.Time{}, apperrors.BadRequest(apperrors.CodeInvalidBirthDate, nil)
	}
	return birthDate, nil
}

func (s *Service) needsGuardian(one *models.User) bool {
	return one.BirthDate != nil && ageOn(*one.BirthDate, s.today()) < GuardianAge
}

func (s *Service) guardianStatus(one *models.User) string {
	switch {
	case !s.needsGuardian(one):
		return models.GuardianNotRequired
	case one.GuardianID != nil && one.GuardianApprovedAt != nil:
		return models.GuardianApproved
	case one.GuardianID != nil:
		return models.GuardianPending
	default:
		return models.GuardianMissing
	}
}

// checkGuardian refuses accounts that still wait for a guardian; it is applied wherever a session is
// opened or used, like the suspension.
func (s *Service) checkGuardian(one *models.User) error {
	switch s.guardianStatus(one) {
	case models.GuardianPending:
		return apperrors.Forbidden(apperrors.CodeGuardianPending, nil)
	case models.GuardianMissing:
		return apperrors.Forbidden(apperrors.CodeGuardianRequired, nil)
	}
	return nil
}

// eligibleGuardian finds the account named as guardian. A guardian with a known birth date must be an
// adult; one without it gives it when approving. The same error covers every refusal, so the form
// does not tell more about someone else's account than whether it can be named.
func (s *Service) eligibleGuardian(email, selfEmail string) (*models.User, error) {
	email, ok := normalizeEmail(email)
	if !ok || email == selfEmail {
		return nil, apperrors.BadRequest(apperrors.CodeInvalidGuardian, nil)
	}

	guardian, err := s.Repo.ReadOneByEmail(email)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.BadRequest(apperrors.CodeInvalidGuardian, err)
	}
	if err != nil {
		return nil, err
	}
	if guardian.SuspendedAt != nil || (guardian.BirthDate != nil && ageOn(*guardian.BirthDate, s.today()) < AdultAge) {
		return nil, apperrors.BadRequest(apperrors.CodeInvalidGuardian, nil)
	}
	return guardian, nil
}

// RequestGuardian lets an account that needs a guardian name one, or another one, with its own
// credentials: it cannot sign in until a guardian approves it.
func (s *Service) RequestGuardian(req *models.GuardianRequest) error {
	one, err := s.checkCredentials(req.Email, req.Password)
	if err != nil {
		return err
	}
	if !s.needsGuardian(one) {
		return apperrors.BadRequest(apperrors.CodeGuardianNotNeeded, nil)
	}

	guardian, err := s.eligibleGuardian(req.GuardianEmail, one.Email)
	if err != nil {
		return err
	}

	return s.Repo.SetGuardian(one.ID, &guardian.ID, nil)
}

// Dependents lists the accounts that still need the guardian, pending first.
func (s *Service) Dependents(guardianID string) ([]models.Dependent, error) {
	if _, err := s.GetActiveOneByID(guardianID); err != nil {
		return nil, err
	}
	s.deleteUnapproved()

	accounts, err := s.Repo.ReadDependents(guardianID)
	if err != nil {
		return nil, err
	}

	dependents := []models.Dependent{}
	for _, status := range []string{models.GuardianPending, models.GuardianApproved} {
		for index := range accounts {
			if s.guardianStatus(&accounts[index]) == status {
				dependents = append(dependents, dependentOf(&accounts[index], status))
			}
		}
	}
	return dependents, nil
}

// ApproveDependent records the guardian's declaration and consent for an account linked to them.
func (s *Service) ApproveDependent(guardianID, dependentID string, req *models.ApproveDependentRequest) (*models.Dependent, error) {
	guardian, err := s.GetActiveOneByID(guardianID)
	if err != nil {
		return nil, err
	}
	s.deleteUnapproved()
	if !req.Consent {
		return nil, apperrors.BadRequest(apperrors.CodeConsentRequired, nil)
	}

	birthDate := guardian.BirthDate
	newBirthDate := birthDate == nil
	if newBirthDate {
		parsed, err := s.parseBirthDate(req.BirthDate)
		if err != nil {
			return nil, err
		}
		birthDate = &parsed
	}
	if ageOn(*birthDate, s.today()) < AdultAge {
		return nil, apperrors.Forbidden(apperrors.CodeGuardianUnderage, nil)
	}

	dependent, err := s.linkedDependent(guardianID, dependentID)
	if err != nil {
		return nil, err
	}

	if newBirthDate {
		if err := s.Repo.SetBirthDate(guardianID, *birthDate); err != nil {
			return nil, err
		}
	}

	if dependent.GuardianApprovedAt == nil {
		approvedAt := s.now()
		if err := s.Repo.SetGuardian(dependent.ID, &guardianID, &approvedAt); err != nil {
			return nil, err
		}
		dependent.GuardianApprovedAt = &approvedAt
		dependent.ApprovalDeadline = nil
	}

	result := dependentOf(dependent, models.GuardianApproved)
	return &result, nil
}

// RemoveDependent refuses a pending request or undoes an approved link. The account stops working
// until another guardian approves it.
func (s *Service) RemoveDependent(guardianID, dependentID string) error {
	if _, err := s.GetActiveOneByID(guardianID); err != nil {
		return err
	}

	one, err := s.Repo.ReadOneByID(dependentID)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && (one.GuardianID == nil || *one.GuardianID != guardianID)) {
		return apperrors.NotFound(apperrors.CodeDependentNotFound, err)
	}
	if err != nil {
		return err
	}

	return s.Repo.SetGuardian(one.ID, nil, nil)
}

func (s *Service) linkedDependent(guardianID, dependentID string) (*models.User, error) {
	one, err := s.Repo.ReadOneByID(dependentID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.NotFound(apperrors.CodeDependentNotFound, err)
	}
	if err != nil {
		return nil, err
	}
	if one.GuardianID == nil || *one.GuardianID != guardianID || !s.needsGuardian(one) {
		return nil, apperrors.NotFound(apperrors.CodeDependentNotFound, nil)
	}
	return one, nil
}

// releaseGuardian clears the link of someone who reached GuardianAge, since it is no longer needed.
func (s *Service) releaseGuardian(one *models.User) {
	if one.GuardianID == nil || s.needsGuardian(one) {
		return
	}
	if err := s.Repo.SetGuardian(one.ID, nil, nil); err != nil {
		log.Printf("release guardian: %v", err)
		return
	}
	one.GuardianID = nil
	one.GuardianApprovedAt = nil
}

// deleteUnapproved deletes the accounts whose first approval did not come in time. It runs before the
// operations that would read them, so no scheduler is needed; a failure is retried on the next one.
func (s *Service) deleteUnapproved() {
	deleted, err := s.Repo.DeleteUnapproved(s.now(), s.today().AddDate(-GuardianAge, 0, 0))
	if err != nil {
		log.Printf("delete unapproved accounts: %v", err)
		return
	}
	if deleted > 0 {
		log.Printf("deleted %d accounts without a guardian's approval", deleted)
	}
}

// checkCredentials returns the account of an e-mail and password, refusing suspended accounts.
func (s *Service) checkCredentials(email, password string) (*models.User, error) {
	s.deleteUnapproved()
	one, err := s.Repo.ReadOneByEmail(strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		return nil, apperrors.Unauthorized(apperrors.CodeInvalidCredentials, err)
	}
	if !utils.CheckPasswordHash(password, one.Password) {
		return nil, apperrors.Unauthorized(apperrors.CodeInvalidCredentials, nil)
	}
	if one.SuspendedAt != nil {
		return nil, apperrors.Forbidden(apperrors.CodeAccountSuspended, nil)
	}
	return one, nil
}

func dependentOf(one *models.User, status string) models.Dependent {
	dependent := models.Dependent{
		ID:         one.ID,
		Name:       one.Name,
		Email:      one.Email,
		Status:     status,
		ApprovedAt: one.GuardianApprovedAt,
	}
	if status == models.GuardianPending && one.GuardianApprovedAt == nil {
		dependent.ApprovalDeadline = one.ApprovalDeadline
	}
	return dependent
}
