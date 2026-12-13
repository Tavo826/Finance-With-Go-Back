package dto

import (
	"personal-finance/core/domain"
	"time"
)

type FixedExpenseRequest struct {
	Name        string  `json:"name" validate:"required"`
	Amount      float64 `json:"amount" validate:"required,gt=0"`
	DueDay      int     `json:"due_day" validate:"gte=0,lte=31"`
	Description string  `json:"description"`
}

// FixedExpensePaidRequest uses a pointer so a missing "paid" is rejected while false is accepted.
type FixedExpensePaidRequest struct {
	Paid *bool `json:"paid" validate:"required"`
}

type FixedExpenseResponse struct {
	ID          string    `json:"_id"`
	UserId      string    `json:"user_id"`
	Name        string    `json:"name"`
	Amount      float64   `json:"amount"`
	DueDay      int       `json:"due_day"`
	Description string    `json:"description"`
	Paid        bool      `json:"paid"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at,omitempty"`
}

func NewFixedExpenseResponse(expense *domain.FixedExpense) FixedExpenseResponse {

	return FixedExpenseResponse{
		ID:          expense.ID,
		UserId:      expense.UserId,
		Name:        expense.Name,
		Amount:      expense.Amount,
		DueDay:      expense.DueDay,
		Description: expense.Description,
		Paid:        expense.Paid,
		CreatedAt:   expense.CreatedAt,
		UpdatedAt:   expense.UpdatedAt,
	}
}
