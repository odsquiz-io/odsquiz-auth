package repositories

import (
	"strings"
	"time"

	"github.com/kauanpecanha/odsquiz-auth/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	accountColumns = "id, COALESCE(name, '') AS name, COALESCE(email, '') AS email, role, suspended_at"

	moderatedAccountColumns = `id, COALESCE(name, '') AS name, COALESCE(email, '') AS email,
		NULLIF(city, '') AS city, NULLIF(state, '') AS state, role, created_at, suspended_at, suspension_reason`
)

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// AccountsRepository serves the reads and moderation the other services ask for.
type AccountsRepository interface {
	Transaction(fn func(repo AccountsRepository) error) error
	FindAccount(id string) (*models.Account, error)
	FindAccountByEmail(email string) (*models.Account, error)
	FindPlace(id string) (*models.AccountPlace, error)
	FindPeople(ids []string) ([]models.AccountPerson, error)
	MatchEmails(text string) ([]string, error)
	IsApprovedDependent(guardianID, id string) (bool, error)
	ListAccounts(filter models.AccountFilter) (*models.AccountPage, error)
	LockAccount(id string) (*models.Account, error)
	FindModerated(id string) (*models.ModeratedAccount, error)
	SetSuspension(id string, suspendedAt *time.Time, reason *string) error
	SetRole(id, role string) error
}

type accountsRepository struct {
	DB *gorm.DB
}

func NewAccountsRepo(db *gorm.DB) AccountsRepository {
	return &accountsRepository{DB: db}
}

func (r *accountsRepository) Transaction(fn func(repo AccountsRepository) error) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		return fn(&accountsRepository{DB: tx})
	})
}

func (r *accountsRepository) FindAccount(id string) (*models.Account, error) {
	return takeAccount(r.DB.Where("id = ?", id))
}

func (r *accountsRepository) FindAccountByEmail(email string) (*models.Account, error) {
	return takeAccount(r.DB.Where("LOWER(email) = LOWER(?)", email).Order("created_at, id"))
}

// LockAccount serializes concurrent moderation of the same account.
func (r *accountsRepository) LockAccount(id string) (*models.Account, error) {
	return takeAccount(r.DB.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id))
}

func takeAccount(query *gorm.DB) (*models.Account, error) {
	var account models.Account
	if err := query.Table("users").Select(accountColumns).Take(&account).Error; err != nil {
		return nil, err
	}
	return &account, nil
}

func (r *accountsRepository) FindPlace(id string) (*models.AccountPlace, error) {
	var place models.AccountPlace
	err := r.DB.Table("users").
		Select("COALESCE(UPPER(TRIM(state)), '') AS state, COALESCE(TRIM(city), '') AS city, suspended_at IS NOT NULL AS suspended").
		Where("id = ?", id).
		Take(&place).Error
	if err != nil {
		return nil, err
	}
	return &place, nil
}

func (r *accountsRepository) FindPeople(ids []string) ([]models.AccountPerson, error) {
	people := []models.AccountPerson{}
	if len(ids) == 0 {
		return people, nil
	}

	err := r.DB.Table("users").
		Select("id, COALESCE(name, '') AS name, COALESCE(email, '') AS email").
		Where("id IN ?", ids).
		Find(&people).Error
	return people, err
}

func (r *accountsRepository) MatchEmails(text string) ([]string, error) {
	ids := []string{}
	err := r.DB.Table("users").Where("email ILIKE ?", likePattern(text)).Pluck("id", &ids).Error
	return ids, err
}

// IsApprovedDependent reports whether id is an account under 16, counted on the date in Brazil, whose
// link to guardianID was approved.
func (r *accountsRepository) IsApprovedDependent(guardianID, id string) (bool, error) {
	var count int64
	err := r.DB.Table("users").
		Where("id = ? AND guardian_id = ? AND guardian_approved_at IS NOT NULL", id, guardianID).
		Where("birth_date > (now() AT TIME ZONE 'America/Sao_Paulo')::date - interval '16 years'").
		Count(&count).Error
	return count > 0, err
}

func (r *accountsRepository) ListAccounts(filter models.AccountFilter) (*models.AccountPage, error) {
	page := &models.AccountPage{Items: []models.ModeratedAccount{}}
	if err := r.filterAccounts(filter).Count(&page.Total).Error; err != nil {
		return nil, err
	}
	if int64(filter.Offset) >= page.Total {
		return page, nil
	}

	err := r.filterAccounts(filter).
		Select(moderatedAccountColumns).
		Order("created_at DESC, id DESC").
		Limit(filter.Limit).
		Offset(filter.Offset).
		Find(&page.Items).Error
	if err != nil {
		return nil, err
	}
	return page, nil
}

func (r *accountsRepository) filterAccounts(filter models.AccountFilter) *gorm.DB {
	query := r.DB.Table("users")
	if filter.Query != "" {
		pattern := likePattern(filter.Query)
		query = query.Where("(name ILIKE ? OR email ILIKE ?)", pattern, pattern)
	}
	if filter.Role != "" {
		query = query.Where("role = ?", filter.Role)
	}

	switch filter.Status {
	case models.StatusActive:
		return query.Where("suspended_at IS NULL")
	case models.StatusSuspended:
		return query.Where("suspended_at IS NOT NULL")
	default:
		return query
	}
}

func (r *accountsRepository) FindModerated(id string) (*models.ModeratedAccount, error) {
	var account models.ModeratedAccount
	if err := r.DB.Table("users").Select(moderatedAccountColumns).Where("id = ?", id).Take(&account).Error; err != nil {
		return nil, err
	}
	return &account, nil
}

func (r *accountsRepository) SetSuspension(id string, suspendedAt *time.Time, reason *string) error {
	return r.update(id, map[string]any{"suspended_at": suspendedAt, "suspension_reason": reason})
}

func (r *accountsRepository) SetRole(id, role string) error {
	return r.update(id, map[string]any{"role": role})
}

func (r *accountsRepository) update(id string, values map[string]any) error {
	values["updated_at"] = time.Now()

	result := r.DB.Table("users").Where("id = ?", id).Updates(values)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func likePattern(value string) string {
	return "%" + likeEscaper.Replace(value) + "%"
}
