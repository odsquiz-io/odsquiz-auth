package services

import (
	"errors"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/kauanpecanha/odsquiz-auth/internal/apperrors"
	"github.com/kauanpecanha/odsquiz-auth/internal/models"
	"github.com/kauanpecanha/odsquiz-auth/internal/repositories"
	"github.com/kauanpecanha/odsquiz-auth/internal/utils"
	"gorm.io/gorm"
)

var nonDigits = regexp.MustCompile(`\D`)

// maxTermsVersionLength matches the users.terms_version column.
const maxTermsVersionLength = 32

type Service struct {
	Repo repositories.Repository
	Now  func() time.Time
}

func (s *Service) CreateOne(req *models.SignupRequest) (*models.UserResponse, error) {
	termsVersion := strings.TrimSpace(req.TermsVersion)
	if termsVersion == "" {
		return nil, apperrors.BadRequest(apperrors.CodeTermsNotAccepted, nil)
	}
	if len(termsVersion) > maxTermsVersionLength {
		return nil, apperrors.BadRequest(apperrors.CodeInvalidRequest, nil)
	}

	name, ok := normalizeName(req.Name)
	if !ok {
		return nil, apperrors.BadRequest(apperrors.CodeInvalidName, nil)
	}

	email, ok := normalizeEmail(req.Email)
	if !ok {
		return nil, apperrors.BadRequest(apperrors.CodeInvalidEmail, nil)
	}

	if !validPassword(req.Password) {
		return nil, apperrors.BadRequest(apperrors.CodeInvalidPassword, nil)
	}

	cep, city, state, err := normalizeLocation(req.CEP, req.City, req.State, false)
	if err != nil {
		return nil, err
	}

	birthDate, err := s.parseBirthDate(req.BirthDate)
	if err != nil {
		return nil, err
	}

	// Under GuardianAge the account waits for the approval of an adult who already has an account, and
	// it is deleted if none comes within ApprovalDays.
	var guardianID *string
	var approvalDeadline *time.Time
	if ageOn(birthDate, s.today()) < GuardianAge {
		if strings.TrimSpace(req.GuardianEmail) == "" {
			return nil, apperrors.BadRequest(apperrors.CodeGuardianRequired, nil)
		}
		guardian, err := s.eligibleGuardian(req.GuardianEmail, email)
		if err != nil {
			return nil, err
		}
		guardianID = &guardian.ID
		deadline := s.now().AddDate(0, 0, ApprovalDays)
		approvalDeadline = &deadline
	}

	hashedPassword, err := utils.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}

	acceptedAt := s.now()
	one := &models.User{
		Name:             name,
		Email:            email,
		Password:         hashedPassword,
		CEP:              cep,
		City:             city,
		State:            state,
		Role:             models.RoleUser,
		TermsVersion:     &termsVersion,
		TermsAcceptedAt:  &acceptedAt,
		BirthDate:        &birthDate,
		GuardianID:       guardianID,
		ApprovalDeadline: approvalDeadline,
	}

	s.deleteUnapproved()
	createdOne, err := s.Repo.CreateOne(one)
	if err != nil {
		return nil, mapUserWriteError(err)
	}

	response := models.NewUserResponse(createdOne, s.guardianStatus(createdOne))
	return &response, nil
}

func (s *Service) Login(one *models.LoginRequest) (string, error) {
	dbUser, err := s.checkCredentials(one.Email, one.Password)
	if err != nil {
		return "", err
	}

	s.releaseGuardian(dbUser)
	if err := s.checkGuardian(dbUser); err != nil {
		return "", err
	}

	// A hash made with another cost is replaced while the password is at hand; a failure keeps the old one.
	if utils.NeedsRehash(dbUser.Password) {
		if err := s.rehash(dbUser.ID, one.Password); err != nil {
			log.Printf("rehash password: %v", err)
		}
	}

	token, err := utils.CreateToken(dbUser.ID, dbUser.Email)
	if err != nil {
		return "", err
	}

	return token, nil
}

func (s *Service) rehash(id, password string) error {
	hash, err := utils.HashPassword(password)
	if err != nil {
		return err
	}

	return s.Repo.UpdatePassword(id, hash)
}

// GetActiveOneByID returns the user, rejecting suspended accounts and accounts waiting for a guardian.
func (s *Service) GetActiveOneByID(id string) (*models.User, error) {
	one, err := s.Repo.ReadOneByID(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.NotFound(apperrors.CodeUserNotFound, err)
	}
	if err != nil {
		return nil, err
	}

	if one.SuspendedAt != nil {
		return nil, apperrors.Forbidden(apperrors.CodeAccountSuspended, nil)
	}

	s.releaseGuardian(one)
	if err := s.checkGuardian(one); err != nil {
		return nil, err
	}

	return one, nil
}

// Me returns the active user with the guardian it depends on, if any.
func (s *Service) Me(id string) (*models.UserResponse, error) {
	one, err := s.GetActiveOneByID(id)
	if err != nil {
		return nil, err
	}
	return s.response(one)
}

func (s *Service) response(one *models.User) (*models.UserResponse, error) {
	response := models.NewUserResponse(one, s.guardianStatus(one))
	if response.GuardianStatus == models.GuardianApproved {
		guardian, err := s.Repo.ReadOneByID(*one.GuardianID)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		if guardian != nil {
			response.Guardian = &models.GuardianSummary{Name: guardian.Name, Email: guardian.Email}
		}
	}
	return &response, nil
}

func (s *Service) UpdateProfile(id string, req *models.UpdateProfileRequest) (*models.UserResponse, error) {
	if _, err := s.GetActiveOneByID(id); err != nil {
		return nil, err
	}

	name, ok := normalizeName(req.Name)
	if !ok {
		return nil, apperrors.BadRequest(apperrors.CodeInvalidName, nil)
	}

	cep, city, state, err := normalizeLocation(req.CEP, req.City, req.State, true)
	if err != nil {
		return nil, err
	}

	one := &models.User{ID: id, Name: name, CEP: cep, City: city, State: state}

	updatedOne, err := s.Repo.UpdateProfile(one)
	if err != nil {
		return nil, mapUserWriteError(err)
	}

	return s.response(updatedOne)
}

func mapUserWriteError(err error) error {
	switch {
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return apperrors.Conflict(
			apperrors.CodeEmailAlreadyExists,
			err,
		)
	case errors.Is(err, gorm.ErrRecordNotFound):
		return apperrors.NotFound(apperrors.CodeUserNotFound, err)
	default:
		return err
	}
}
