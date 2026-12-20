package models

import (
	"time"
)

const RoleUser = "user"

type User struct {
	ID               string     `gorm:"primaryKey" json:"id"`
	Name             string     `json:"name"`
	Email            string     `gorm:"unique" json:"email"`
	Password         string     `json:"password,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	CEP              string     `json:"cep"`
	City             string     `gorm:"type:varchar(255)" json:"city"`
	State            string     `gorm:"type:varchar(2)" json:"state"`
	Role             string     `gorm:"type:varchar(16);not null;default:user" json:"role"`
	SuspendedAt      *time.Time `json:"suspended_at"`
	SuspensionReason *string    `gorm:"type:varchar(500)" json:"suspension_reason"`
	TermsVersion     *string    `gorm:"type:varchar(32)" json:"terms_version"`
	TermsAcceptedAt  *time.Time `json:"terms_accepted_at"`
	// Accounts created before birth dates were asked have none; their owners declared the minimum age then.
	BirthDate *time.Time `gorm:"type:date" json:"-"`
	// GuardianID links an account under GuardianAge to the account of the adult responsible for it, who
	// approves the link; the link is cleared when the person reaches GuardianAge.
	GuardianID         *string    `gorm:"index" json:"-"`
	GuardianApprovedAt *time.Time `json:"-"`
	// ApprovalDeadline is when an account under GuardianAge that no guardian approved is deleted; the
	// first approval clears it for good.
	ApprovalDeadline *time.Time `gorm:"index" json:"-"`
}

// GuardianStatus values tell whether an account depends on a guardian's approval.
const (
	GuardianNotRequired = "not_required"
	GuardianPending     = "pending"
	GuardianApproved    = "approved"
	GuardianMissing     = "missing"
)

// UserResponse is the user representation exposed over HTTP, without the password hash.
type UserResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	CEP       string    `json:"cep"`
	City      string    `json:"city"`
	State     string    `json:"state"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	// BirthDate is YYYY-MM-DD, or null for accounts created before it was asked.
	BirthDate      *string          `json:"birth_date"`
	GuardianStatus string           `json:"guardian_status"`
	Guardian       *GuardianSummary `json:"guardian"`
}

// GuardianSummary identifies the guardian to the account that depends on them.
type GuardianSummary struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// NewUserResponse leaves Guardian empty: only the service knows the guardian's account.
func NewUserResponse(one *User, guardianStatus string) UserResponse {
	var birthDate *string
	if one.BirthDate != nil {
		formatted := one.BirthDate.Format(time.DateOnly)
		birthDate = &formatted
	}

	return UserResponse{
		ID:             one.ID,
		Name:           one.Name,
		Email:          one.Email,
		CEP:            one.CEP,
		City:           one.City,
		State:          one.State,
		Role:           one.Role,
		CreatedAt:      one.CreatedAt,
		UpdatedAt:      one.UpdatedAt,
		BirthDate:      birthDate,
		GuardianStatus: guardianStatus,
	}
}

// SignupRequest lists the only fields a client may set when creating an account.
type SignupRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	CEP      string `json:"cep"`
	City     string `json:"city"`
	State    string `json:"state"`
	// Version of the terms of use and privacy policy the user accepted, set by the frontend.
	TermsVersion string `json:"terms_version"`
	// BirthDate is YYYY-MM-DD. Under GuardianAge, GuardianEmail names the account of the adult who
	// must approve the new account.
	BirthDate     string `json:"birth_date"`
	GuardianEmail string `json:"guardian_email"`
}

// GuardianRequest lets an account waiting for a guardian name one, signing in with its own credentials.
type GuardianRequest struct {
	Email         string `json:"email"`
	Password      string `json:"password"`
	GuardianEmail string `json:"guardian_email"`
}

// ApproveDependentRequest carries the guardian's declaration and consent, and their birth date when
// the account has none.
type ApproveDependentRequest struct {
	Consent   bool   `json:"consent"`
	BirthDate string `json:"birth_date"`
}

// Dependent is an account under GuardianAge as its guardian sees it.
type Dependent struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Email      string     `json:"email"`
	Status     string     `json:"status"`
	ApprovedAt *time.Time `json:"approved_at"`
	// ApprovalDeadline is set while a never approved request waits; the account is deleted after it.
	ApprovalDeadline *time.Time `json:"approval_deadline,omitempty"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type UpdateProfileRequest struct {
	Name  string `json:"name"`
	CEP   string `json:"cep"`
	City  string `json:"city"`
	State string `json:"state"`
}
