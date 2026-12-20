package handlers

import (
	"github.com/gofiber/fiber/v3"
	"github.com/kauanpecanha/odsquiz-auth/internal/apperrors"
	"github.com/kauanpecanha/odsquiz-auth/internal/middleware"
	"github.com/kauanpecanha/odsquiz-auth/internal/models"
	"github.com/kauanpecanha/odsquiz-auth/internal/services"
)

type Handler struct {
	Service *services.Service
}

func (h *Handler) CreateOne(c fiber.Ctx) error {
	req := new(models.SignupRequest)
	if err := c.Bind().Body(req); err != nil {
		return respondError(c, apperrors.BadRequest(
			apperrors.CodeInvalidRequest,
			err,
		))
	}

	createdOne, err := h.Service.CreateOne(req)
	if err != nil {
		return respondError(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(createdOne)
}

func (h *Handler) Login(c fiber.Ctx) error {
	one := new(models.LoginRequest)
	if err := c.Bind().Body(one); err != nil {
		return respondError(c, apperrors.BadRequest(
			apperrors.CodeInvalidRequest,
			err,
		))
	}

	token, err := h.Service.Login(one)
	if err != nil {
		return respondError(c, err)
	}

	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{
		"token": token,
	})
}

// Me returns the authenticated user, resolved from the validated token subject.
func (h *Handler) Me(c fiber.Ctx) error {
	userID, _ := c.Locals(middleware.ContextUserID).(string)
	if userID == "" {
		return respondError(c, apperrors.Unauthorized(
			apperrors.CodeInvalidCredentials,
			nil,
		))
	}

	one, err := h.Service.Me(userID)
	if err != nil {
		return respondError(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(one)
}

// UpdateMe replaces the authenticated user's editable fields; omitted fields are cleared.
func (h *Handler) UpdateMe(c fiber.Ctx) error {
	userID, _ := c.Locals(middleware.ContextUserID).(string)
	if userID == "" {
		return respondError(c, apperrors.Unauthorized(
			apperrors.CodeInvalidCredentials,
			nil,
		))
	}

	req := new(models.UpdateProfileRequest)
	if err := c.Bind().Body(req); err != nil {
		return respondError(c, apperrors.BadRequest(
			apperrors.CodeInvalidRequest,
			err,
		))
	}

	updatedOne, err := h.Service.UpdateProfile(userID, req)
	if err != nil {
		return respondError(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(updatedOne)
}

// RequestGuardian names the guardian of an account that cannot sign in until one approves it.
func (h *Handler) RequestGuardian(c fiber.Ctx) error {
	req := new(models.GuardianRequest)
	if err := c.Bind().Body(req); err != nil {
		return respondError(c, apperrors.BadRequest(apperrors.CodeInvalidRequest, err))
	}

	if err := h.Service.RequestGuardian(req); err != nil {
		return respondError(c, err)
	}

	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"guardian_status": models.GuardianPending})
}

func (h *Handler) Dependents(c fiber.Ctx) error {
	userID, _ := c.Locals(middleware.ContextUserID).(string)
	if userID == "" {
		return respondError(c, apperrors.Unauthorized(apperrors.CodeInvalidCredentials, nil))
	}

	dependents, err := h.Service.Dependents(userID)
	if err != nil {
		return respondError(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{"items": dependents})
}

func (h *Handler) ApproveDependent(c fiber.Ctx) error {
	userID, _ := c.Locals(middleware.ContextUserID).(string)
	if userID == "" {
		return respondError(c, apperrors.Unauthorized(apperrors.CodeInvalidCredentials, nil))
	}

	req := new(models.ApproveDependentRequest)
	if err := c.Bind().Body(req); err != nil {
		return respondError(c, apperrors.BadRequest(apperrors.CodeInvalidRequest, err))
	}

	dependent, err := h.Service.ApproveDependent(userID, c.Params("id"), req)
	if err != nil {
		return respondError(c, err)
	}

	return c.Status(fiber.StatusOK).JSON(dependent)
}

func (h *Handler) RemoveDependent(c fiber.Ctx) error {
	userID, _ := c.Locals(middleware.ContextUserID).(string)
	if userID == "" {
		return respondError(c, apperrors.Unauthorized(apperrors.CodeInvalidCredentials, nil))
	}

	if err := h.Service.RemoveDependent(userID, c.Params("id")); err != nil {
		return respondError(c, err)
	}

	return c.SendStatus(fiber.StatusNoContent)
}

type errorResponse struct {
	Code apperrors.Code `json:"code"`
}

func respondError(c fiber.Ctx, err error) error {
	appErr, ok := apperrors.From(err)
	if !ok {
		appErr = apperrors.Internal(err)
	}

	return c.Status(statusFor(appErr.Kind)).JSON(errorResponse{
		Code: appErr.Code,
	})
}

func statusFor(kind apperrors.Kind) int {
	switch kind {
	case apperrors.KindBadRequest:
		return fiber.StatusBadRequest
	case apperrors.KindUnauthorized:
		return fiber.StatusUnauthorized
	case apperrors.KindForbidden:
		return fiber.StatusForbidden
	case apperrors.KindNotFound:
		return fiber.StatusNotFound
	case apperrors.KindConflict:
		return fiber.StatusConflict
	default:
		return fiber.StatusInternalServerError
	}
}
