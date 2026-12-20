package services

import (
	"testing"
	"time"

	"github.com/kauanpecanha/odsquiz-auth/internal/apperrors"
	"github.com/kauanpecanha/odsquiz-auth/internal/models"
	"github.com/kauanpecanha/odsquiz-auth/internal/utils"
	"gorm.io/gorm"
)

// memoryRepository keeps accounts by id, enough for the guardian rules.
type memoryRepository struct {
	users map[string]*models.User
}

func newMemoryRepository(users ...*models.User) *memoryRepository {
	repo := &memoryRepository{users: map[string]*models.User{}}
	for _, one := range users {
		repo.users[one.ID] = one
	}
	return repo
}

func (r *memoryRepository) CreateOne(one *models.User) (*models.User, error) {
	one.ID = "new"
	r.users[one.ID] = one
	return one, nil
}

func (r *memoryRepository) ReadOneByID(id string) (*models.User, error) {
	if one, ok := r.users[id]; ok {
		copied := *one
		return &copied, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *memoryRepository) ReadOneByEmail(email string) (*models.User, error) {
	for _, one := range r.users {
		if one.Email == email {
			copied := *one
			return &copied, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *memoryRepository) UpdateProfile(one *models.User) (*models.User, error) { return one, nil }

func (r *memoryRepository) UpdatePassword(string, string) error { return nil }

func (r *memoryRepository) ReadDependents(guardianID string) ([]models.User, error) {
	var dependents []models.User
	for _, id := range []string{"minor", "teen", "grown", "other"} {
		if one, ok := r.users[id]; ok && one.GuardianID != nil && *one.GuardianID == guardianID {
			dependents = append(dependents, *one)
		}
	}
	return dependents, nil
}

func (r *memoryRepository) SetGuardian(id string, guardianID *string, approvedAt *time.Time) error {
	one, ok := r.users[id]
	if !ok {
		return gorm.ErrRecordNotFound
	}
	one.GuardianID, one.GuardianApprovedAt = guardianID, approvedAt
	if approvedAt != nil {
		one.ApprovalDeadline = nil
	}
	return nil
}

func (r *memoryRepository) SetBirthDate(id string, birthDate time.Time) error {
	r.users[id].BirthDate = &birthDate
	return nil
}

func (r *memoryRepository) DeleteUnapproved(now, bornAfter time.Time) (int64, error) {
	var deleted int64
	for id, one := range r.users {
		if one.ApprovalDeadline != nil && one.ApprovalDeadline.Before(now) && one.GuardianApprovedAt == nil &&
			one.BirthDate != nil && one.BirthDate.After(bornAfter) {
			delete(r.users, id)
			deleted++
		}
	}
	return deleted, nil
}

// fixedNow is noon in Brazil on 2026-12-20.
var fixedNow = time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)

func date(value string) *time.Time {
	parsed, err := time.Parse(time.DateOnly, value)
	if err != nil {
		panic(err)
	}
	return &parsed
}

func text(value string) *string { return &value }

func guardianService(users ...*models.User) (*Service, *memoryRepository) {
	repo := newMemoryRepository(users...)
	return &Service{Repo: repo, Now: func() time.Time { return fixedNow }}, repo
}

func adult() *models.User {
	return &models.User{ID: "adult", Email: "maria@example.com", Name: "Maria", BirthDate: date("1980-03-02")}
}

func wantCode(t *testing.T, err error, code apperrors.Code) {
	t.Helper()
	appErr, ok := apperrors.From(err)
	if !ok || appErr.Code != code {
		t.Fatalf("error = %v, want %q", err, code)
	}
}

func minorSignup(guardianEmail string) *models.SignupRequest {
	req := signupRequest("2026-12-20")
	req.BirthDate = "2014-06-01"
	req.GuardianEmail = guardianEmail
	return req
}

func TestAgeOn(t *testing.T) {
	tests := []struct {
		birth, today string
		want         int
	}{
		{"2010-12-20", "2026-12-20", 16},
		{"2010-12-21", "2026-12-20", 15},
		{"2008-02-29", "2026-02-28", 17},
		{"2008-02-29", "2026-03-01", 18},
	}
	for _, test := range tests {
		if got := ageOn(*date(test.birth), *date(test.today)); got != test.want {
			t.Errorf("ageOn(%s, %s) = %d, want %d", test.birth, test.today, got, test.want)
		}
	}
}

func TestSignupRejectsInvalidBirthDates(t *testing.T) {
	for _, value := range []string{"", "20/05/2010", "2026-12-21", "1900-01-01"} {
		service, _ := guardianService()
		req := signupRequest("2026-12-20")
		req.BirthDate = value
		_, err := service.CreateOne(req)
		wantCode(t, err, apperrors.CodeInvalidBirthDate)
	}
}

func TestSignupOfAnAdultNeedsNoGuardian(t *testing.T) {
	service, repo := guardianService()
	req := signupRequest("2026-12-20")
	req.GuardianEmail = "ignored@example.com"

	response, err := service.CreateOne(req)
	if err != nil {
		t.Fatal(err)
	}
	if response.GuardianStatus != models.GuardianNotRequired || repo.users["new"].GuardianID != nil {
		t.Fatalf("status %q, guardian %v: want no guardian", response.GuardianStatus, repo.users["new"].GuardianID)
	}
	if response.BirthDate == nil || *response.BirthDate != "1990-05-10" {
		t.Fatalf("birth date = %v, want 1990-05-10", response.BirthDate)
	}
}

func TestSignupUnderSixteenWaitsForTheGuardian(t *testing.T) {
	service, repo := guardianService(adult())

	response, err := service.CreateOne(minorSignup(" Maria@Example.com "))
	if err != nil {
		t.Fatal(err)
	}
	created := repo.users["new"]
	if response.GuardianStatus != models.GuardianPending || created.GuardianID == nil || *created.GuardianID != "adult" || created.GuardianApprovedAt != nil {
		t.Fatalf("status %q, created %+v: want a pending link to adult", response.GuardianStatus, created)
	}
	if want := fixedNow.AddDate(0, 0, ApprovalDays); created.ApprovalDeadline == nil || !created.ApprovalDeadline.Equal(want) {
		t.Fatalf("approval deadline = %v, want %v", created.ApprovalDeadline, want)
	}
}

func TestSignupUnderSixteenRefusesInvalidGuardians(t *testing.T) {
	teenager := &models.User{ID: "teen", Email: "teen@example.com", BirthDate: date("2010-01-01")}
	suspended := &models.User{ID: "suspended", Email: "suspended@example.com", SuspendedAt: &fixedNow}
	tests := map[string]apperrors.Code{
		"":                      apperrors.CodeGuardianRequired,
		"nobody@example.com":    apperrors.CodeInvalidGuardian,
		"teen@example.com":      apperrors.CodeInvalidGuardian,
		"suspended@example.com": apperrors.CodeInvalidGuardian,
		"ana@example.com":       apperrors.CodeInvalidGuardian,
	}
	for email, code := range tests {
		service, repo := guardianService(teenager, suspended)
		_, err := service.CreateOne(minorSignup(email))
		wantCode(t, err, code)
		if _, ok := repo.users["new"]; ok {
			t.Fatalf("%q: account created", email)
		}
	}
}

func TestLoginWaitsForTheGuardian(t *testing.T) {
	for name, value := range map[string]string{"JWTSecret": "test", "DB_HOST": "db", "DB_PORT": "5432", "DB_USER": "test", "DB_NAME": "test"} {
		t.Setenv(name, value)
	}
	hash, err := utils.HashPassword("segredo123")
	if err != nil {
		t.Fatal(err)
	}
	minor := func(guardianID *string, approvedAt *time.Time) *models.User {
		return &models.User{ID: "minor", Email: "bia@example.com", Password: hash, BirthDate: date("2014-06-01"), GuardianID: guardianID, GuardianApprovedAt: approvedAt}
	}
	login := &models.LoginRequest{Email: "bia@example.com", Password: "segredo123"}

	service, _ := guardianService(minor(nil, nil))
	_, err = service.Login(login)
	wantCode(t, err, apperrors.CodeGuardianRequired)

	service, _ = guardianService(minor(text("adult"), nil))
	_, err = service.Login(login)
	wantCode(t, err, apperrors.CodeGuardianPending)

	service, _ = guardianService(minor(text("adult"), &fixedNow))
	if _, err := service.Login(login); err != nil {
		t.Fatalf("approved minor: %v", err)
	}

	// At 16 the link is no longer needed and is cleared.
	grown := minor(text("adult"), nil)
	grown.BirthDate = date("2010-12-20")
	service, repo := guardianService(grown)
	if _, err := service.Login(login); err != nil {
		t.Fatalf("sixteen-year-old: %v", err)
	}
	if repo.users["minor"].GuardianID != nil {
		t.Fatal("the link of a sixteen-year-old was kept")
	}
}

func TestRequestGuardian(t *testing.T) {
	hash, err := utils.HashPassword("segredo123")
	if err != nil {
		t.Fatal(err)
	}
	minor := &models.User{ID: "minor", Email: "bia@example.com", Password: hash, BirthDate: date("2014-06-01")}
	grown := &models.User{ID: "grown", Email: "rui@example.com", Password: hash, BirthDate: date("2000-06-01")}
	service, repo := guardianService(adult(), minor, grown)

	err = service.RequestGuardian(&models.GuardianRequest{Email: "bia@example.com", Password: "errada123", GuardianEmail: "maria@example.com"})
	wantCode(t, err, apperrors.CodeInvalidCredentials)

	err = service.RequestGuardian(&models.GuardianRequest{Email: "rui@example.com", Password: "segredo123", GuardianEmail: "maria@example.com"})
	wantCode(t, err, apperrors.CodeGuardianNotNeeded)

	if err := service.RequestGuardian(&models.GuardianRequest{Email: "bia@example.com", Password: "segredo123", GuardianEmail: "maria@example.com"}); err != nil {
		t.Fatal(err)
	}
	if got := repo.users["minor"]; got.GuardianID == nil || *got.GuardianID != "adult" || got.GuardianApprovedAt != nil {
		t.Fatalf("minor = %+v, want a pending link to adult", got)
	}
}

func TestApproveDependent(t *testing.T) {
	pending := func() *models.User {
		return &models.User{ID: "minor", Name: "Bia", Email: "bia@example.com", BirthDate: date("2014-06-01"), GuardianID: text("adult")}
	}

	service, _ := guardianService(adult(), pending())
	_, err := service.ApproveDependent("adult", "minor", &models.ApproveDependentRequest{})
	wantCode(t, err, apperrors.CodeConsentRequired)

	service, _ = guardianService(adult(), pending())
	_, err = service.ApproveDependent("adult", "other", &models.ApproveDependentRequest{Consent: true})
	wantCode(t, err, apperrors.CodeDependentNotFound)

	young := adult()
	young.BirthDate = date("2010-01-01")
	service, _ = guardianService(young, pending())
	_, err = service.ApproveDependent("adult", "minor", &models.ApproveDependentRequest{Consent: true})
	wantCode(t, err, apperrors.CodeGuardianUnderage)

	// A guardian created before birth dates were asked gives theirs when approving.
	legacy := adult()
	legacy.BirthDate = nil
	service, repo := guardianService(legacy, pending())
	_, err = service.ApproveDependent("adult", "minor", &models.ApproveDependentRequest{Consent: true})
	wantCode(t, err, apperrors.CodeInvalidBirthDate)

	dependent, err := service.ApproveDependent("adult", "minor", &models.ApproveDependentRequest{Consent: true, BirthDate: "1985-07-15"})
	if err != nil {
		t.Fatal(err)
	}
	if dependent.Status != models.GuardianApproved || repo.users["minor"].GuardianApprovedAt == nil {
		t.Fatalf("dependent = %+v, want approved", dependent)
	}
	if got := repo.users["adult"].BirthDate; got == nil || !got.Equal(*date("1985-07-15")) {
		t.Fatalf("guardian birth date = %v, want 1985-07-15", got)
	}
}

func TestDependentsAndRemoval(t *testing.T) {
	approved := &models.User{ID: "teen", Name: "Caio", BirthDate: date("2012-01-01"), GuardianID: text("adult"), GuardianApprovedAt: &fixedNow}
	pending := &models.User{ID: "minor", Name: "Bia", BirthDate: date("2014-06-01"), GuardianID: text("adult")}
	grown := &models.User{ID: "grown", Name: "Rui", BirthDate: date("2000-06-01"), GuardianID: text("adult"), GuardianApprovedAt: &fixedNow}
	other := &models.User{ID: "other", Name: "Lia", BirthDate: date("2014-06-01"), GuardianID: text("someone")}
	service, repo := guardianService(adult(), approved, pending, grown, other)

	dependents, err := service.Dependents("adult")
	if err != nil {
		t.Fatal(err)
	}
	if len(dependents) != 2 || dependents[0].ID != "minor" || dependents[0].Status != models.GuardianPending || dependents[1].ID != "teen" || dependents[1].Status != models.GuardianApproved {
		t.Fatalf("dependents = %+v, want the pending minor then the approved teen", dependents)
	}

	wantCode(t, service.RemoveDependent("adult", "other"), apperrors.CodeDependentNotFound)

	if err := service.RemoveDependent("adult", "teen"); err != nil {
		t.Fatal(err)
	}
	if repo.users["teen"].GuardianID != nil || repo.users["teen"].GuardianApprovedAt != nil {
		t.Fatal("the link was kept")
	}
	if _, err := service.Me("teen"); err == nil {
		t.Fatal("an unlinked minor kept access")
	} else {
		wantCode(t, err, apperrors.CodeGuardianRequired)
	}
}

func TestUnapprovedAccountsAreDeleted(t *testing.T) {
	past, future := fixedNow.Add(-time.Hour), fixedNow.Add(time.Hour)
	hash, err := utils.HashPassword("senha-forte-123")
	if err != nil {
		t.Fatal(err)
	}
	expired := &models.User{ID: "minor", Email: "bia@example.com", Password: hash, BirthDate: date("2014-06-01"), GuardianID: text("adult"), ApprovalDeadline: &past}
	waiting := &models.User{ID: "teen", Name: "Caio", BirthDate: date("2012-01-01"), GuardianID: text("adult"), ApprovalDeadline: &future}
	grown := &models.User{ID: "grown", BirthDate: date("2010-01-01"), ApprovalDeadline: &past}
	unlinked := &models.User{ID: "other", BirthDate: date("2014-06-01")}
	service, repo := guardianService(adult(), expired, waiting, grown, unlinked)

	dependents, err := service.Dependents("adult")
	if err != nil {
		t.Fatal(err)
	}
	if len(dependents) != 1 || dependents[0].ID != "teen" || dependents[0].ApprovalDeadline == nil || !dependents[0].ApprovalDeadline.Equal(future) {
		t.Fatalf("dependents = %+v, want only the request still in time, with its deadline", dependents)
	}
	for _, id := range []string{"teen", "grown", "other"} {
		if _, ok := repo.users[id]; !ok {
			t.Fatalf("account %q was deleted", id)
		}
	}

	_, err = service.Login(&models.LoginRequest{Email: "bia@example.com", Password: "senha-forte-123"})
	wantCode(t, err, apperrors.CodeInvalidCredentials)
}

func TestApprovalKeepsTheAccountAfterTheDeadline(t *testing.T) {
	deadline := fixedNow.Add(time.Hour)
	minor := &models.User{ID: "minor", Name: "Bia", BirthDate: date("2014-06-01"), GuardianID: text("adult"), ApprovalDeadline: &deadline}
	service, repo := guardianService(adult(), minor)

	approved, err := service.ApproveDependent("adult", "minor", &models.ApproveDependentRequest{Consent: true})
	if err != nil {
		t.Fatal(err)
	}
	if approved.ApprovalDeadline != nil {
		t.Fatalf("approved dependent = %+v, want no deadline", approved)
	}

	service.Now = func() time.Time { return fixedNow.AddDate(0, 0, ApprovalDays+1) }
	if err := service.RemoveDependent("adult", "minor"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Dependents("adult"); err != nil {
		t.Fatal(err)
	}
	if _, ok := repo.users["minor"]; !ok {
		t.Fatal("an account approved once was deleted after the link was undone")
	}
}
