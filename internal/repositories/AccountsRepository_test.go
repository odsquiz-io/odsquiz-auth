package repositories

import (
	"slices"
	"strings"
	"testing"

	"github.com/kauanpecanha/odsquiz-auth/internal/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestAccountFiltersAreBound(t *testing.T) {
	db, err := gorm.Open(postgres.Open("host=localhost user=test dbname=test"), &gorm.Config{
		DryRun:               true,
		DisableAutomaticPing: true,
		Logger:               logger.Discard,
	})
	if err != nil {
		t.Fatal(err)
	}

	malicious := "x'); DROP TABLE users; --"
	repo := &accountsRepository{DB: db}
	statement := repo.filterAccounts(models.AccountFilter{
		Query: malicious + "%_", Status: models.StatusSuspended, Role: malicious,
	}).Find(&[]models.ModeratedAccount{}).Statement

	if strings.Contains(statement.SQL.String(), "DROP TABLE") {
		t.Fatalf("user input leaked into SQL: %s", statement.SQL.String())
	}
	if !strings.Contains(statement.SQL.String(), "suspended_at IS NOT NULL") {
		t.Fatalf("status filter missing: %s", statement.SQL.String())
	}
	if !slices.Contains(statement.Vars, any(`%x'); DROP TABLE users; --\%\_%`)) || !slices.Contains(statement.Vars, any(malicious)) {
		t.Fatalf("expected escaped and exact values as parameters, got %v", statement.Vars)
	}
}
