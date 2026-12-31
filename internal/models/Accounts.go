package models

import "time"

const (
	RoleAdmin = "admin"

	StatusActive    = "active"
	StatusSuspended = "suspended"
)

// Account is what the other services may know about an account to authorize and identify it.
type Account struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Email       string     `json:"email"`
	Role        string     `json:"role"`
	SuspendedAt *time.Time `json:"suspended_at"`
}

// AccountPlace is all the quiz receives, so an answer never travels with a name or an e-mail.
type AccountPlace struct {
	State     string `json:"state"`
	City      string `json:"city"`
	Suspended bool   `json:"suspended"`
}

type AccountPerson struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// ModeratedAccount is an account as the admin console shows it.
type ModeratedAccount struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	Email            string     `json:"email"`
	City             *string    `json:"city"`
	State            *string    `json:"state"`
	Role             string     `json:"role"`
	CreatedAt        time.Time  `json:"created_at"`
	SuspendedAt      *time.Time `json:"suspended_at"`
	SuspensionReason *string    `json:"suspension_reason"`
}

type AccountFilter struct {
	Query  string `json:"query"`
	Status string `json:"status"`
	Role   string `json:"role"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}

type AccountPage struct {
	Items []ModeratedAccount `json:"items"`
	Total int64              `json:"total"`
}

// AccountChange tells whether a moderation request changed the account.
type AccountChange struct {
	Changed bool             `json:"changed"`
	Account ModeratedAccount `json:"account"`
}

type AccountIDsRequest struct {
	IDs []string `json:"ids"`
}

type AccountEmailRequest struct {
	Email string `json:"email"`
}

type AccountSuspensionRequest struct {
	Reason      string    `json:"reason"`
	SuspendedAt time.Time `json:"suspended_at"`
}

type AccountRoleRequest struct {
	Role string `json:"role"`
}
