package port

import (
	"context"
	"personal-finance/core/domain"
)

type FixedExpenseRepository interface {
	GetFixedExpensesByUserId(ctx context.Context, userId string) ([]domain.FixedExpense, error)
	GetFixedExpenseById(ctx context.Context, id string) (*domain.FixedExpense, error)
	CreateFixedExpense(ctx context.Context, expense *domain.FixedExpense) (*domain.FixedExpense, error)
	// UpdateFixedExpense changes the descriptive fields (name, amount, due day, description).
	UpdateFixedExpense(ctx context.Context, id string, expense *domain.FixedExpense) (*domain.FixedExpense, error)
	SetPaid(ctx context.Context, id string, paid bool) error
	// ResetPaid marks all the user's fixed expenses as unpaid.
	ResetPaid(ctx context.Context, userId string) error
	DeleteFixedExpense(ctx context.Context, id string) error
	DeleteFixedExpensesByUserId(ctx context.Context, userId string) error
}

// FixedExpenseService manages the user's fixed monthly expenses. Every method that
// receives an id checks that the expense belongs to userId (ErrForbidden otherwise).
type FixedExpenseService interface {
	GetFixedExpensesByUserId(ctx context.Context, userId string) ([]domain.FixedExpense, error)
	GetFixedExpenseById(ctx context.Context, userId string, id string) (*domain.FixedExpense, error)
	CreateFixedExpense(ctx context.Context, expense *domain.FixedExpense) (*domain.FixedExpense, error)
	UpdateFixedExpense(ctx context.Context, userId string, id string, expense *domain.FixedExpense) (*domain.FixedExpense, error)
	// SetPaid marks (or unmarks) the expense as paid.
	SetPaid(ctx context.Context, userId string, id string, paid bool) (*domain.FixedExpense, error)
	// ResetPaid unchecks all the user's fixed expenses (e.g. at the start of a month).
	ResetPaid(ctx context.Context, userId string) error
	DeleteFixedExpense(ctx context.Context, userId string, id string) error
}
