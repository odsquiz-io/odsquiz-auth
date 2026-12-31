package repositories

import (
	"fmt"
	"strings"

	"github.com/kauanpecanha/odsquiz-auth/internal/models"
	"gorm.io/gorm"
)

type MetricsRepository interface {
	Overview(filter models.MetricsFilter) (*models.MetricsOverview, error)
	Series(filter models.MetricsFilter) ([]models.MetricsPoint, error)
	Places(filter models.MetricsFilter) ([]models.MetricsPlace, error)
}

type metricsRepository struct {
	DB *gorm.DB
}

func NewMetricsRepo(db *gorm.DB) MetricsRepository {
	return &metricsRepository{DB: db}
}

// Queries are assembled only from the constant fragments below; filter values are always bound by
// name through metricsParams. Every @name is wrapped in parentheses so GORM ends the name there.

const metricsActiveUser = "u.suspended_at IS NULL"

func metricsParams(filter models.MetricsFilter) map[string]any {
	params := map[string]any{
		"state":    filter.State,
		"city":     filter.City,
		"interval": filter.Interval,
	}
	if filter.From != nil {
		params["from"] = *filter.From
	}
	if filter.To != nil {
		params["to"] = filter.To.AddDate(0, 0, 1)
	}
	return params
}

// raw binds the params only when the query names one: GORM appends unused values as extra arguments.
func (r *metricsRepository) raw(query string, filter models.MetricsFilter) *gorm.DB {
	if strings.Contains(query, "@") {
		return r.DB.Raw(query, metricsParams(filter))
	}
	return r.DB.Raw(query)
}

func metricsUserPlace(filter models.MetricsFilter) []string {
	var conditions []string
	if filter.State != "" {
		conditions = append(conditions, "(UPPER(TRIM(u.state)) = @state)")
	}
	if filter.City != "" {
		conditions = append(conditions, "(LOWER(TRIM(u.city)) = LOWER(@city))")
	}
	return conditions
}

func metricsPeriod(filter models.MetricsFilter) []string {
	var conditions []string
	if filter.From != nil {
		conditions = append(conditions, "(u.created_at >= @from)")
	}
	if filter.To != nil {
		conditions = append(conditions, "(u.created_at < @to)")
	}
	return conditions
}

func metricsAnd(groups ...[]string) string {
	var conditions []string
	for _, group := range groups {
		conditions = append(conditions, group...)
	}
	if len(conditions) == 0 {
		return "TRUE"
	}
	return strings.Join(conditions, " AND ")
}

const metricsOverviewSQL = `
SELECT
	COUNT(*) AS total,
	COUNT(*) FILTER (WHERE u.suspended_at IS NULL) AS active,
	COUNT(*) FILTER (WHERE u.suspended_at IS NOT NULL) AS suspended,
	COUNT(*) FILTER (WHERE u.suspended_at IS NULL AND u.role = 'admin') AS admins,
	COUNT(*) FILTER (WHERE %s) AS new
FROM users u
WHERE %s`

func (r *metricsRepository) Overview(filter models.MetricsFilter) (*models.MetricsOverview, error) {
	query := fmt.Sprintf(metricsOverviewSQL,
		metricsAnd([]string{metricsActiveUser}, metricsPeriod(filter)),
		metricsAnd(metricsUserPlace(filter)),
	)

	var overview models.MetricsOverview
	if err := r.raw(query, filter).Scan(&overview).Error; err != nil {
		return nil, err
	}
	return &overview, nil
}

const metricsSeriesSQL = `
SELECT
	to_char(date_trunc(@interval, u.created_at AT TIME ZONE 'America/Sao_Paulo'), 'YYYY-MM-DD') AS date,
	COUNT(*) AS value
FROM users u
WHERE %s
GROUP BY 1
ORDER BY 1`

// Series returns only the non-empty buckets of signups, ordered by date.
func (r *metricsRepository) Series(filter models.MetricsFilter) ([]models.MetricsPoint, error) {
	query := fmt.Sprintf(metricsSeriesSQL,
		metricsAnd([]string{metricsActiveUser}, metricsUserPlace(filter), metricsPeriod(filter)),
	)

	points := []models.MetricsPoint{}
	err := r.raw(query, filter).Scan(&points).Error
	return points, err
}

const metricsPlacesSQL = `
SELECT COALESCE(UPPER(TRIM(u.state)), '') AS state, COALESCE(TRIM(u.city), '') AS city, COUNT(*) AS count
FROM users u
WHERE %s
GROUP BY 1, 2`

func (r *metricsRepository) Places(filter models.MetricsFilter) ([]models.MetricsPlace, error) {
	query := fmt.Sprintf(metricsPlacesSQL, metricsAnd([]string{metricsActiveUser}, metricsUserPlace(filter)))

	places := []models.MetricsPlace{}
	err := r.raw(query, filter).Scan(&places).Error
	return places, err
}
