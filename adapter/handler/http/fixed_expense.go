package http

import (
	"personal-finance/adapter/handler/http/dto"
	"personal-finance/core/domain"
	"personal-finance/core/port"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

// FixedExpenseHandler serves the fixed monthly expenses. The user always comes
// from the token (userID set by the auth middleware), never from the request.
type FixedExpenseHandler struct {
	service  port.FixedExpenseService
	validate *validator.Validate
}

func NewFixedExpenseHandler(service port.FixedExpenseService, validate *validator.Validate) *FixedExpenseHandler {
	return &FixedExpenseHandler{
		service,
		validate,
	}
}

func (fh *FixedExpenseHandler) GetFixedExpenses(ctx *gin.Context) {

	expenses, err := fh.service.GetFixedExpensesByUserId(ctx, ctx.GetString("userID"))
	if err != nil {
		dto.HandleError(ctx, err)
		return
	}

	expenseList := []dto.FixedExpenseResponse{}
	for i := range expenses {
		expenseList = append(expenseList, dto.NewFixedExpenseResponse(&expenses[i]))
	}

	dto.HandleSuccess(ctx, expenseList)
}

func (fh *FixedExpenseHandler) GetFixedExpenseById(ctx *gin.Context) {

	var request dto.IdRequest
	if err := ctx.ShouldBindUri(&request); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	expense, err := fh.service.GetFixedExpenseById(ctx, ctx.GetString("userID"), request.ID)
	if err != nil {
		dto.HandleError(ctx, err)
		return
	}

	dto.HandleSuccess(ctx, dto.NewFixedExpenseResponse(expense))
}

func (fh *FixedExpenseHandler) CreateFixedExpense(ctx *gin.Context) {

	var req dto.FixedExpenseRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	if err := fh.validate.Struct(req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	expense := domain.FixedExpense{
		UserId:      ctx.GetString("userID"),
		Name:        req.Name,
		Amount:      req.Amount,
		DueDay:      req.DueDay,
		Description: req.Description,
	}

	created, err := fh.service.CreateFixedExpense(ctx, &expense)
	if err != nil {
		dto.HandleError(ctx, err)
		return
	}

	dto.HandleSuccess(ctx, dto.NewFixedExpenseResponse(created))
}

func (fh *FixedExpenseHandler) UpdateFixedExpense(ctx *gin.Context) {

	var request dto.IdRequest
	if err := ctx.ShouldBindUri(&request); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	var req dto.FixedExpenseRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	if err := fh.validate.Struct(req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	expense := domain.FixedExpense{
		Name:        req.Name,
		Amount:      req.Amount,
		DueDay:      req.DueDay,
		Description: req.Description,
	}

	updated, err := fh.service.UpdateFixedExpense(ctx, ctx.GetString("userID"), request.ID, &expense)
	if err != nil {
		dto.HandleError(ctx, err)
		return
	}

	dto.HandleSuccess(ctx, dto.NewFixedExpenseResponse(updated))
}

func (fh *FixedExpenseHandler) SetFixedExpensePaid(ctx *gin.Context) {

	var request dto.IdRequest
	if err := ctx.ShouldBindUri(&request); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	var req dto.FixedExpensePaidRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	if err := fh.validate.Struct(req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	expense, err := fh.service.SetPaid(ctx, ctx.GetString("userID"), request.ID, *req.Paid)
	if err != nil {
		dto.HandleError(ctx, err)
		return
	}

	dto.HandleSuccess(ctx, dto.NewFixedExpenseResponse(expense))
}

// ResetFixedExpensesPaid unchecks all the user's fixed expenses.
func (fh *FixedExpenseHandler) ResetFixedExpensesPaid(ctx *gin.Context) {

	if err := fh.service.ResetPaid(ctx, ctx.GetString("userID")); err != nil {
		dto.HandleError(ctx, err)
		return
	}

	dto.HandleSuccess(ctx, nil)
}

func (fh *FixedExpenseHandler) DeleteFixedExpense(ctx *gin.Context) {

	var request dto.IdRequest
	if err := ctx.ShouldBindUri(&request); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	if err := fh.service.DeleteFixedExpense(ctx, ctx.GetString("userID"), request.ID); err != nil {
		dto.HandleError(ctx, err)
		return
	}

	dto.HandleSuccess(ctx, nil)
}
