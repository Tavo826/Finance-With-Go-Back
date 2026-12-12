package port

import (
	"context"
	"personal-finance/core/domain"
)

type DebtRepository interface {
	// GetDebtsByUserId lists the user's debts; an empty status returns all of them.
	GetDebtsByUserId(ctx context.Context, userId string, status string) ([]domain.Debt, error)
	GetDebtById(ctx context.Context, id string) (*domain.Debt, error)
	CreateDebt(ctx context.Context, debt *domain.Debt) (*domain.Debt, error)
	UpdateDebt(ctx context.Context, id string, updatedDebt *domain.Debt) (*domain.Debt, error)
	DeleteDebt(ctx context.Context, id string) error
	DeleteDebtsByUserId(ctx context.Context, userId string) error
}

type DebtService interface {
	GetDebtsByUserId(ctx context.Context, userId string, status string) ([]domain.Debt, error)
	GetDebtById(ctx context.Context, id string) (*domain.Debt, error)
	GetDebtTransactions(ctx context.Context, id string) ([]domain.Transaction, error)
	// CreateDebt registers the debt; if originId is not empty it also creates the
	// opening transaction and moves the origin balance, atomically.
	CreateDebt(ctx context.Context, debt *domain.Debt, originId string) (*domain.Debt, error)
	// UpdateDebt only changes descriptive fields (person/business and description).
	UpdateDebt(ctx context.Context, id string, debt *domain.Debt) (*domain.Debt, error)
	// DeleteDebt reverts the effect of all its transactions on the origins and deletes them with the debt.
	DeleteDebt(ctx context.Context, id string) error
}
