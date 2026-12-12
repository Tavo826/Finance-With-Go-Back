package http

import (
	"personal-finance/adapter/handler/http/dto"
	"personal-finance/core/domain"
	"personal-finance/core/port"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

type DebtHandler struct {
	service  port.DebtService
	validate *validator.Validate
}

func NewDebtHandler(service port.DebtService, validate *validator.Validate) *DebtHandler {
	return &DebtHandler{
		service,
		validate,
	}
}

func (dh *DebtHandler) GetDebtsByUserId(ctx *gin.Context) {

	var req dto.DebtFilterRequest
	if err := ctx.ShouldBindQuery(&req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	debts, err := dh.service.GetDebtsByUserId(ctx, req.UserId, req.Status)
	if err != nil {
		dto.HandleError(ctx, err)
		return
	}

	debtList := []dto.DebtResponse{}
	for _, debt := range debts {
		debtList = append(debtList, dto.NewDebtResponse(&debt))
	}

	dto.HandleSuccess(ctx, debtList)
}

func (dh *DebtHandler) GetDebtById(ctx *gin.Context) {

	var request dto.IdRequest
	if err := ctx.ShouldBindUri(&request); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	debt, err := dh.service.GetDebtById(ctx, request.ID)
	if err != nil {
		dto.HandleError(ctx, err)
		return
	}

	dto.HandleSuccess(ctx, dto.NewDebtResponse(debt))
}

func (dh *DebtHandler) GetDebtTransactions(ctx *gin.Context) {

	var request dto.IdRequest
	if err := ctx.ShouldBindUri(&request); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	transactions, err := dh.service.GetDebtTransactions(ctx, request.ID)
	if err != nil {
		dto.HandleError(ctx, err)
		return
	}

	transactionList := []dto.TransactionResponse{}
	for _, transaction := range transactions {
		transactionList = append(transactionList, dto.NewTransactionResponse(&transaction))
	}

	dto.HandleSuccess(ctx, transactionList)
}

func (dh *DebtHandler) CreateDebt(ctx *gin.Context) {

	var req dto.DebtRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	if err := dh.validate.Struct(req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	debt := domain.Debt{
		UserId:           req.UserId,
		PersonOrBusiness: req.PersonOrBusiness,
		Direction:        req.Direction,
		InitialAmount:    req.Amount,
		Description:      req.Description,
		CreatedAtString:  req.CreatedAtString,
	}

	created, err := dh.service.CreateDebt(ctx, &debt, req.OriginId)
	if err != nil {
		dto.HandleError(ctx, err)
		return
	}

	dto.HandleSuccess(ctx, dto.NewDebtResponse(created))
}

func (dh *DebtHandler) UpdateDebt(ctx *gin.Context) {

	var request dto.IdRequest
	if err := ctx.ShouldBindUri(&request); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	var req dto.DebtUpdateRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	if err := dh.validate.Struct(req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	debt := domain.Debt{
		PersonOrBusiness: req.PersonOrBusiness,
		Description:      req.Description,
		CreatedAtString:  req.CreatedAtString,
	}

	updated, err := dh.service.UpdateDebt(ctx, request.ID, &debt)
	if err != nil {
		dto.HandleError(ctx, err)
		return
	}

	dto.HandleSuccess(ctx, dto.NewDebtResponse(updated))
}

func (dh *DebtHandler) DeleteDebt(ctx *gin.Context) {

	var request dto.IdRequest
	if err := ctx.ShouldBindUri(&request); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	if err := dh.service.DeleteDebt(ctx, request.ID); err != nil {
		dto.HandleError(ctx, err)
		return
	}

	dto.HandleSuccess(ctx, nil)
}
