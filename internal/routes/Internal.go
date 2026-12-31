package routes

import (
	"github.com/gofiber/fiber/v3"

	"github.com/kauanpecanha/odsquiz-auth/internal/handlers"
	"github.com/kauanpecanha/odsquiz-auth/internal/middleware"
	"github.com/kauanpecanha/odsquiz-auth/internal/repositories"
	"github.com/kauanpecanha/odsquiz-auth/internal/services"
	"github.com/kauanpecanha/odsquiz-auth/pkg/database"
)

// SetupInternal registers the routes of the other services. It must run before RequireOrigin: these
// calls come straight from Cloud Run, and the Worker never forwards /internal.
func SetupInternal(app *fiber.App, serviceToken string) {
	handler := &handlers.AccountsHandler{Service: &services.AccountsService{
		Repo:    repositories.NewAccountsRepo(database.DB.Db),
		Metrics: repositories.NewMetricsRepo(database.DB.Db),
	}}

	internal := app.Group("/internal", middleware.RequireService(serviceToken))
	internal.Post("/users/find", handler.Find)
	internal.Post("/users/lookup", handler.Lookup)
	internal.Post("/users/match-emails", handler.MatchEmails)
	internal.Post("/users/list", handler.List)
	internal.Get("/users/:id", handler.Account)
	internal.Get("/users/:id/place", handler.Place)
	internal.Get("/users/:id/dependents/:dependentId", handler.Dependent)
	internal.Post("/users/:id/suspend", handler.Suspend)
	internal.Post("/users/:id/reactivate", handler.Reactivate)
	internal.Put("/users/:id/role", handler.ChangeRole)
	internal.Post("/metrics/overview", handler.MetricsOverview)
	internal.Post("/metrics/timeseries", handler.MetricsSeries)
	internal.Post("/metrics/places", handler.MetricsPlaces)
}
