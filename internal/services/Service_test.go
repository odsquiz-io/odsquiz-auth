package services

import (
	"strings"
	"testing"
	"time"

	"github.com/kauanpecanha/odsquiz-auth/internal/apperrors"
	"github.com/kauanpecanha/odsquiz-auth/internal/models"
	"github.com/kauanpecanha/odsquiz-auth/internal/utils"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type fakeRepository struct {
	created         *models.User
	user            *models.User
	passwordUpdates []string
}

func (r *fakeRepository) CreateOne(one *models.User) (*models.User, error) {
	r.created = one
	return one, nil
}

func (r *fakeRepository) ReadOneByID(string) (*models.User, error) {
	return nil, gorm.ErrRecordNotFound
}

func (r *fakeRepository) ReadOneByEmail(string) (*models.User, error) {
	if r.user == nil {
		return nil, gorm.ErrRecordNotFound
	}
	return r.user, nil
}

func (r *fakeRepository) UpdatePassword(_ string, hash string) error {
	r.passwordUpdates = append(r.passwordUpdates, hash)
	return nil
}

func (r *fakeRepository) UpdateProfile(one *models.User) (*models.User, error) {
	return one, nil
}

func (r *fakeRepository) ReadDependents(string) ([]models.User, error) { return nil, nil }

func (r *fakeRepository) SetGuardian(string, *string, *time.Time) error { return nil }

func (r *fakeRepository) SetBirthDate(string, time.Time) error { return nil }

func (r *fakeRepository) DeleteUnapproved(time.Time, time.Time) (int64, error) { return 0, nil }

func signupRequest(termsVersion string) *models.SignupRequest {
	return &models.SignupRequest{
		Name:         "Ana",
		Email:        "ana@example.com",
		Password:     "segredo123",
		CEP:          "28610000",
		City:         "Nova Friburgo",
		State:        "RJ",
		TermsVersion: termsVersion,
		BirthDate:    "1990-05-10",
	}
}

func TestCreateOneRejectsSignupWithoutAcceptedTerms(t *testing.T) {
	tests := []struct {
		name         string
		termsVersion string
		code         apperrors.Code
	}{
		{name: "missing", code: apperrors.CodeTermsNotAccepted},
		{name: "blank", termsVersion: "   ", code: apperrors.CodeTermsNotAccepted},
		{name: "too long", termsVersion: strings.Repeat("1", maxTermsVersionLength+1), code: apperrors.CodeInvalidRequest},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := &fakeRepository{}

			_, err := (&Service{Repo: repo}).CreateOne(signupRequest(test.termsVersion))

			appErr, ok := apperrors.From(err)
			if !ok || appErr.Kind != apperrors.KindBadRequest || appErr.Code != test.code {
				t.Fatalf("error = %v, want bad request %q", err, test.code)
			}
			if repo.created != nil {
				t.Fatal("account created without accepted terms")
			}
		})
	}
}

func TestCreateOneRecordsTermsAcceptance(t *testing.T) {
	repo := &fakeRepository{}
	before := time.Now()

	if _, err := (&Service{Repo: repo}).CreateOne(signupRequest(" 2026-11-20 ")); err != nil {
		t.Fatal(err)
	}

	created := repo.created
	if created.TermsVersion == nil || *created.TermsVersion != "2026-11-20" {
		t.Fatalf("terms version = %v, want 2026-11-20", created.TermsVersion)
	}
	if created.TermsAcceptedAt == nil || created.TermsAcceptedAt.Before(before) {
		t.Fatalf("terms accepted at = %v, want a time after %v", created.TermsAcceptedAt, before)
	}
	if created.Role != models.RoleUser {
		t.Fatalf("role = %q, want %q", created.Role, models.RoleUser)
	}
}

func loginWith(t *testing.T, hash string) *fakeRepository {
	t.Helper()
	for name, value := range map[string]string{"JWTSecret": "test", "DB_HOST": "db", "DB_PORT": "5432", "DB_USER": "test", "DB_NAME": "test"} {
		t.Setenv(name, value)
	}

	repo := &fakeRepository{user: &models.User{ID: "user-1", Email: "ana@example.com", Password: hash}}
	service := &Service{Repo: repo}
	if _, err := service.Login(&models.LoginRequest{Email: "ana@example.com", Password: "segredo123"}); err != nil {
		t.Fatalf("login failed: %v", err)
	}
	return repo
}

func TestLoginReplacesHashesOfAnotherCost(t *testing.T) {
	old, err := bcrypt.GenerateFromPassword([]byte("segredo123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}

	repo := loginWith(t, string(old))

	if len(repo.passwordUpdates) != 1 {
		t.Fatalf("got %d password updates, want 1", len(repo.passwordUpdates))
	}
	updated := []byte(repo.passwordUpdates[0])
	if cost, _ := bcrypt.Cost(updated); cost != utils.PasswordCost {
		t.Errorf("new hash has cost %d, want %d", cost, utils.PasswordCost)
	}
	if bcrypt.CompareHashAndPassword(updated, []byte("segredo123")) != nil {
		t.Error("new hash does not match the password")
	}
}

func TestLoginKeepsHashesOfTheCurrentCost(t *testing.T) {
	current, err := utils.HashPassword("segredo123")
	if err != nil {
		t.Fatal(err)
	}

	if repo := loginWith(t, current); len(repo.passwordUpdates) != 0 {
		t.Errorf("got %d password updates, want none", len(repo.passwordUpdates))
	}
}
