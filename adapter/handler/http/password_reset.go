package http

import (
	"personal-finance/adapter/handler/http/dto"
	"personal-finance/core/domain"
	"personal-finance/core/port"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

const (
	minPasswordLength = 6
	maxPasswordLength = 72 // bcrypt limit, in bytes
)

type PasswordResetHandler struct {
	service port.PasswordResetService
}

func NewPasswordResetHandler(service port.PasswordResetService) *PasswordResetHandler {
	return &PasswordResetHandler{
		service,
	}
}

// ForgotPassword answers the same whether or not the email has an account.
func (ph *PasswordResetHandler) ForgotPassword(ctx *gin.Context) {

	var req dto.ForgotPasswordRequest

	if err := ctx.ShouldBindJSON(&req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	if err := ph.service.RequestReset(ctx, req.Email); err != nil {
		dto.HandleError(ctx, err)
		return
	}

	dto.HandleSuccess(ctx, nil)
}

func (ph *PasswordResetHandler) ResetPassword(ctx *gin.Context) {

	var req dto.ResetPasswordRequest

	if err := ctx.ShouldBindJSON(&req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	if len(req.Password) < minPasswordLength || len(req.Password) > maxPasswordLength {
		dto.HandleError(ctx, domain.ErrInvalidPassword)
		return
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		dto.HandleError(ctx, domain.ErrInternal)
		return
	}

	if err := ph.service.ResetPassword(ctx, req.Token, string(hashedPassword)); err != nil {
		dto.HandleError(ctx, err)
		return
	}

	dto.HandleSuccess(ctx, nil)
}
