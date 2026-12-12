package http

import (
	"personal-finance/adapter/handler/http/dto"
	"personal-finance/core/domain"
	"personal-finance/core/port"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

type TransactionHandler struct {
	service  port.TransactionService
	validate *validator.Validate
}

func NewTransactionHandler(service port.TransactionService, validate *validator.Validate) *TransactionHandler {
	return &TransactionHandler{
		service,
		validate,
	}
}

func (th *TransactionHandler) GetStatus(ctx *gin.Context) {

	response := th.service.GetStatus(ctx)
	dto.HandleSuccess(ctx, response)
}

func (th *TransactionHandler) GetTransactionsByUserId(ctx *gin.Context) {

	var req dto.TransactionByUserRequest
	var transactionList []dto.TransactionResponse

	if err := ctx.Bind(&req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	transactions, totalDocuments, totalPages, err := th.service.GetTransactionsByUserId(ctx, req.Page, req.Limit, req.UserId)
	if err != nil {
		dto.HandleError(ctx, err)
		return
	}

	for _, transaction := range transactions {
		transactionList = append(transactionList, dto.NewTransactionResponse(&transaction))
	}

	if transactionList == nil {
		transactionList = []dto.TransactionResponse{}
	}

	response := dto.NewPaginatedResponse(
		req.Page,
		req.Limit,
		totalDocuments,
		totalPages,
		transactionList,
	)

	dto.HandleSuccess(ctx, response)
}

func (th *TransactionHandler) GetTransactionsByDate(ctx *gin.Context) {

	var req dto.DateFilterRequest
	var transactionList []dto.TransactionResponse

	if err := ctx.Bind(&req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	transactions, totalDocuments, totalPages, err := th.service.GetTransactionsByDate(ctx, req.UserId, req.Page, req.Limit, req.Year, req.Month)
	if err != nil {
		dto.HandleError(ctx, err)
		return
	}

	for _, transaction := range transactions {
		transactionList = append(transactionList, dto.NewTransactionResponse(&transaction))
	}

	if transactionList == nil {
		transactionList = []dto.TransactionResponse{}
	}

	response := dto.NewPaginatedResponse(
		req.Page,
		req.Limit,
		totalDocuments,
		totalPages,
		transactionList,
	)

	dto.HandleSuccess(ctx, response)
}

func (th *TransactionHandler) GetTransactionsByType(ctx *gin.Context) {

	var req dto.TypeFilterRequest
	var transactionList []dto.TransactionResponse

	if err := ctx.Bind(&req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	transactions, totalDocuments, totalPages, err := th.service.GetTransactionsByType(ctx, req.UserId, req.Page, req.Limit, req.Type)
	if err != nil {
		dto.HandleError(ctx, err)
		return
	}

	for _, transaction := range transactions {
		transactionList = append(transactionList, dto.NewTransactionResponse(&transaction))
	}

	if transactionList == nil {
		transactionList = []dto.TransactionResponse{}
	}

	response := dto.NewPaginatedResponse(
		req.Page,
		req.Limit,
		totalDocuments,
		totalPages,
		transactionList,
	)

	dto.HandleSuccess(ctx, response)
}

func (th *TransactionHandler) GetTransactionById(ctx *gin.Context) {
	var request dto.IdRequest
	if err := ctx.ShouldBindUri(&request); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	transaction, err := th.service.GetTransactionById(ctx, request.ID)
	if err != nil {
		dto.HandleError(ctx, err)
		return
	}

	response := dto.NewTransactionResponse(transaction)

	dto.HandleSuccess(ctx, response)
}

func (th *TransactionHandler) CreateTransactionExchange(ctx *gin.Context) {

	var req dto.TransactionRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	if err := th.validate.Struct(req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	transaction := newDomainTransaction(req, time.Now())

	_, err := th.service.CreateTransactionExchange(ctx, &transaction)
	if err != nil {
		dto.HandleError(ctx, err)
		return
	}

	response := dto.NewTransactionResponse(&transaction)

	dto.HandleSuccess(ctx, response)
}

func (th *TransactionHandler) CreateTransaction(ctx *gin.Context) {

	var req dto.TransactionRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	if err := th.validate.Struct(req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	transaction := newDomainTransaction(req, time.Now())

	_, err := th.service.CreateTransaction(ctx, &transaction)
	if err != nil {
		dto.HandleError(ctx, err)
		return
	}

	response := dto.NewTransactionResponse(&transaction)

	dto.HandleSuccess(ctx, response)
}

func (th *TransactionHandler) UpdateTransaction(ctx *gin.Context) {

	var req dto.TransactionRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	if err := th.validate.Struct(req); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	id := ctx.Param("id")

	updatedTransaction := newDomainTransaction(req, req.CreatedAt)

	_, err := th.service.UpdateTransaction(ctx, id, &updatedTransaction)
	if err != nil {
		dto.HandleError(ctx, err)
		return
	}

	response := dto.NewTransactionResponse(&updatedTransaction)

	dto.HandleSuccess(ctx, response)
}

func (th *TransactionHandler) DeleteTransaction(ctx *gin.Context) {

	var request dto.IdRequest
	if err := ctx.ShouldBindUri(&request); err != nil {
		dto.ValidationError(ctx, err)
		return
	}

	err := th.service.DeleteTransaction(ctx, request.ID)
	if err != nil {
		dto.HandleError(ctx, err)
		return
	}

	dto.HandleSuccess(ctx, nil)
}

// newDomainTransaction maps the request to the domain model. Empty optional
// references (origin, destination, debt) are left as nil.
func newDomainTransaction(req dto.TransactionRequest, createdAt time.Time) domain.Transaction {

	optional := func(value string) *string {
		if value == "" {
			return nil
		}
		return &value
	}

	return domain.Transaction{
		Amount:           req.Amount,
		UserId:           req.UserId,
		OriginId:         optional(req.OriginId),
		DestinationId:    optional(req.DestinationId),
		DebtId:           optional(req.DebtId),
		Type:             req.Type,
		Subject:          req.Subject,
		OutputCategory:   req.OutputCategory,
		PersonOrBusiness: req.PersonOrBusiness,
		Description:      req.Description,
		CreatedAtString:  req.CreatedAtString,
		CreatedAt:        createdAt,
		UpdatedAt:        time.Now(),
	}
}
