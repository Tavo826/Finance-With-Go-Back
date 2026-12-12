package dto

import (
	"personal-finance/core/domain"
	"time"
)

type DebtFilterRequest struct {
	UserId string `form:"user_id" binding:"required"`
	Status string `form:"status" binding:"omitempty,oneof=Active Paid"`
}

// DebtRequest creates a debt. OriginId is optional: when set, the opening
// transaction is created and the origin balance moves.
type DebtRequest struct {
	UserId           string  `json:"user_id" validate:"required"`
	PersonOrBusiness string  `json:"person_business" validate:"required"`
	Direction        string  `json:"direction" validate:"required,oneof=Lent Borrowed"`
	Amount           float64 `json:"amount" validate:"required,gt=0"`
	Description      string  `json:"description"`
	CreatedAtString  string  `json:"created" validate:"required"`
	OriginId         string  `json:"origin_id"`
}

// DebtUpdateRequest only carries the descriptive fields: amounts change through transactions.
type DebtUpdateRequest struct {
	PersonOrBusiness string `json:"person_business" validate:"required"`
	Description      string `json:"description"`
	CreatedAtString  string `json:"created"`
}

type DebtResponse struct {
	ID               string    `json:"_id"`
	UserId           string    `json:"user_id"`
	PersonOrBusiness string    `json:"person_business"`
	Direction        string    `json:"direction"`
	InitialAmount    float64   `json:"initial_amount"`
	Balance          float64   `json:"balance"`
	Status           string    `json:"status"`
	Description      string    `json:"description"`
	CreatedAtString  string    `json:"created"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at,omitempty"`
}

func NewDebtResponse(debt *domain.Debt) DebtResponse {

	return DebtResponse{
		ID:               debt.ID,
		UserId:           debt.UserId,
		PersonOrBusiness: debt.PersonOrBusiness,
		Direction:        debt.Direction,
		InitialAmount:    debt.InitialAmount,
		Balance:          debt.Balance,
		Status:           debt.Status,
		Description:      debt.Description,
		CreatedAtString:  debt.CreatedAtString,
		CreatedAt:        debt.CreatedAt,
		UpdatedAt:        debt.UpdatedAt,
	}
}
