package handlers

import (
	"github.com/gofiber/fiber/v3"
	"github.com/kauanpecanha/odsquiz-auth/internal/apperrors"
	"github.com/kauanpecanha/odsquiz-auth/internal/models"
	"github.com/kauanpecanha/odsquiz-auth/internal/services"
)

// AccountsHandler serves the internal routes, called only by the other services. Searches travel in
// the body, so names and e-mails stay out of the request logs.
type AccountsHandler struct {
	Service *services.AccountsService
}

func (h *AccountsHandler) Account(c fiber.Ctx) error {
	account, err := h.Service.Account(c.Params("id"))
	return respond(c, account, err)
}

func (h *AccountsHandler) Place(c fiber.Ctx) error {
	place, err := h.Service.Place(c.Params("id"))
	return respond(c, place, err)
}

func (h *AccountsHandler) Dependent(c fiber.Ctx) error {
	approved, err := h.Service.Repo.IsApprovedDependent(c.Params("id"), c.Params("dependentId"))
	return respond(c, fiber.Map{"approved": approved}, err)
}

func (h *AccountsHandler) Find(c fiber.Ctx) error {
	return withBody(c, func(request models.AccountEmailRequest) (*models.Account, error) {
		return h.Service.AccountByEmail(request.Email)
	})
}

func (h *AccountsHandler) Lookup(c fiber.Ctx) error {
	return withBody(c, func(request models.AccountIDsRequest) ([]models.AccountPerson, error) {
		return h.Service.Repo.FindPeople(request.IDs)
	})
}

func (h *AccountsHandler) MatchEmails(c fiber.Ctx) error {
	return withBody(c, func(request models.AccountEmailRequest) (models.AccountIDsRequest, error) {
		ids, err := h.Service.Repo.MatchEmails(request.Email)
		return models.AccountIDsRequest{IDs: ids}, err
	})
}

func (h *AccountsHandler) List(c fiber.Ctx) error {
	return withBody(c, h.Service.List)
}

func (h *AccountsHandler) Suspend(c fiber.Ctx) error {
	return withBody(c, func(request models.AccountSuspensionRequest) (*models.AccountChange, error) {
		return h.Service.Suspend(c.Params("id"), request)
	})
}

func (h *AccountsHandler) Reactivate(c fiber.Ctx) error {
	change, err := h.Service.Reactivate(c.Params("id"))
	return respond(c, change, err)
}

func (h *AccountsHandler) ChangeRole(c fiber.Ctx) error {
	return withBody(c, func(request models.AccountRoleRequest) (*models.AccountChange, error) {
		return h.Service.ChangeRole(c.Params("id"), request.Role)
	})
}

func (h *AccountsHandler) MetricsOverview(c fiber.Ctx) error {
	return withBody(c, h.Service.Metrics.Overview)
}

func (h *AccountsHandler) MetricsSeries(c fiber.Ctx) error {
	return withBody(c, h.Service.Signups)
}

func (h *AccountsHandler) MetricsPlaces(c fiber.Ctx) error {
	return withBody(c, h.Service.Metrics.Places)
}

func withBody[Request, Result any](c fiber.Ctx, handle func(Request) (Result, error)) error {
	var request Request
	if err := c.Bind().Body(&request); err != nil {
		return respondError(c, apperrors.BadRequest(apperrors.CodeInvalidRequest, err))
	}

	result, err := handle(request)
	return respond(c, result, err)
}

func respond(c fiber.Ctx, result any, err error) error {
	if err != nil {
		return respondError(c, err)
	}
	return c.Status(fiber.StatusOK).JSON(result)
}
