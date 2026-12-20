package repositories

import (
	"time"

	"github.com/google/uuid"
	"github.com/kauanpecanha/odsquiz-auth/internal/models"
	"gorm.io/gorm"
)

type Repository interface {
	CreateOne(one *models.User) (*models.User, error)
	ReadOneByID(id string) (*models.User, error)
	ReadOneByEmail(email string) (*models.User, error)
	UpdateProfile(one *models.User) (*models.User, error)
	UpdatePassword(id, hash string) error
	ReadDependents(guardianID string) ([]models.User, error)
	SetGuardian(id string, guardianID *string, approvedAt *time.Time) error
	SetBirthDate(id string, birthDate time.Time) error
	DeleteUnapproved(now, bornAfter time.Time) (int64, error)
}

type repository struct {
	DB *gorm.DB
}

func NewRepo(db *gorm.DB) Repository {
	return &repository{
		DB: db,
	}
}

func (r *repository) CreateOne(one *models.User) (*models.User, error) {
	one.ID = uuid.NewString()
	one.CreatedAt = time.Now()
	one.UpdatedAt = time.Now()

	err := r.DB.Create(one).Error
	if err != nil {
		return nil, err
	}

	return one, nil
}

func (r *repository) ReadOneByID(id string) (*models.User, error) {
	var one models.User

	err := r.DB.First(&one, "id = ?", id).Error
	if err != nil {
		return nil, err
	}

	return &one, nil
}

func (r *repository) ReadOneByEmail(email string) (*models.User, error) {
	var one models.User

	err := r.DB.First(&one, "email = ?", email).Error
	if err != nil {
		return nil, err
	}

	return &one, nil
}

func (r *repository) UpdateProfile(one *models.User) (*models.User, error) {
	one.UpdatedAt = time.Now()

	// Select also writes empty values, and every other column stays untouched.
	result := r.DB.Model(&models.User{}).
		Where("id = ?", one.ID).
		Select("name", "cep", "city", "state", "updated_at").
		Updates(one)

	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}

	return r.ReadOneByID(one.ID)
}

// UpdatePassword replaces the stored hash without touching updated_at, which tracks profile changes.
func (r *repository) UpdatePassword(id, hash string) error {
	return r.DB.Model(&models.User{}).Where("id = ?", id).UpdateColumn("password", hash).Error
}

// ReadDependents returns the accounts linked to a guardian, pending or approved.
func (r *repository) ReadDependents(guardianID string) ([]models.User, error) {
	var dependents []models.User
	err := r.DB.Where("guardian_id = ?", guardianID).Order("name, id").Find(&dependents).Error
	return dependents, err
}

// SetGuardian links an account to a guardian, approved or not, or clears the link with nil values.
// An approval also clears the approval deadline.
func (r *repository) SetGuardian(id string, guardianID *string, approvedAt *time.Time) error {
	columns := map[string]any{"guardian_id": guardianID, "guardian_approved_at": approvedAt}
	if approvedAt != nil {
		columns["approval_deadline"] = nil
	}
	result := r.DB.Model(&models.User{}).Where("id = ?", id).UpdateColumns(columns)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *repository) SetBirthDate(id string, birthDate time.Time) error {
	return r.DB.Model(&models.User{}).Where("id = ?", id).UpdateColumn("birth_date", birthDate).Error
}

// DeleteUnapproved deletes the accounts whose approval deadline passed without any approval, if their
// owners, born after bornAfter, still need a guardian.
func (r *repository) DeleteUnapproved(now, bornAfter time.Time) (int64, error) {
	result := r.DB.
		Where("approval_deadline < ? AND guardian_approved_at IS NULL AND birth_date > ?", now, bornAfter).
		Delete(&models.User{})
	return result.RowsAffected, result.Error
}
