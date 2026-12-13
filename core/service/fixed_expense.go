package service

import (
	"context"
	"personal-finance/core/domain"
	"personal-finance/core/port"
	"time"
)

// FixedExpenseService manages the fixed monthly expenses. It is independent of the
// origins, transactions and debts: marking an expense as paid moves no balance.
type FixedExpenseService struct {
	repo port.FixedExpenseRepository
}

func NewFixedExpenseService(repo port.FixedExpenseRepository) *FixedExpenseService {
	return &FixedExpenseService{repo}
}

func (fs *FixedExpenseService) GetFixedExpensesByUserId(ctx context.Context, userId string) ([]domain.FixedExpense, error) {

	expenses, err := fs.repo.GetFixedExpensesByUserId(ctx, userId)
	if err != nil {
		return nil, domain.ErrInternal
	}

	return expenses, nil
}

func (fs *FixedExpenseService) GetFixedExpenseById(ctx context.Context, userId string, id string) (*domain.FixedExpense, error) {

	expense, err := fs.repo.GetFixedExpenseById(ctx, id)
	if err != nil {
		return nil, domain.ErrDataNotFound
	}

	if expense.UserId != userId {
		return nil, domain.ErrForbidden
	}

	return expense, nil
}

func (fs *FixedExpenseService) CreateFixedExpense(ctx context.Context, expense *domain.FixedExpense) (*domain.FixedExpense, error) {

	if err := validateFixedExpense(expense); err != nil {
		return nil, err
	}

	now := time.Now()
	expense.Amount = roundMoney(expense.Amount)
	expense.Paid = false
	expense.CreatedAt = now
	expense.UpdatedAt = now

	created, err := fs.repo.CreateFixedExpense(ctx, expense)
	if err != nil {
		return nil, domain.ErrInternal
	}

	return created, nil
}

// UpdateFixedExpense changes the name, amount, due day and description. The paid
// state is kept: it only changes through SetPaid and ResetPaid.
func (fs *FixedExpenseService) UpdateFixedExpense(ctx context.Context, userId string, id string, expense *domain.FixedExpense) (*domain.FixedExpense, error) {

	if err := validateFixedExpense(expense); err != nil {
		return nil, err
	}

	actual, err := fs.GetFixedExpenseById(ctx, userId, id)
	if err != nil {
		return nil, err
	}

	actual.Name = expense.Name
	actual.Amount = roundMoney(expense.Amount)
	actual.DueDay = expense.DueDay
	actual.Description = expense.Description
	actual.UpdatedAt = time.Now()

	updated, err := fs.repo.UpdateFixedExpense(ctx, id, actual)
	if err != nil {
		if err == domain.ErrDataNotFound {
			return nil, err
		}
		return nil, domain.ErrInternal
	}

	return updated, nil
}

func (fs *FixedExpenseService) SetPaid(ctx context.Context, userId string, id string, paid bool) (*domain.FixedExpense, error) {

	if _, err := fs.GetFixedExpenseById(ctx, userId, id); err != nil {
		return nil, err
	}

	if err := fs.repo.SetPaid(ctx, id, paid); err != nil {
		if err == domain.ErrDataNotFound {
			return nil, err
		}
		return nil, domain.ErrInternal
	}

	return fs.GetFixedExpenseById(ctx, userId, id)
}

func (fs *FixedExpenseService) ResetPaid(ctx context.Context, userId string) error {

	if err := fs.repo.ResetPaid(ctx, userId); err != nil {
		return domain.ErrInternal
	}

	return nil
}

func (fs *FixedExpenseService) DeleteFixedExpense(ctx context.Context, userId string, id string) error {

	if _, err := fs.GetFixedExpenseById(ctx, userId, id); err != nil {
		return err
	}

	if err := fs.repo.DeleteFixedExpense(ctx, id); err != nil {
		if err == domain.ErrDataNotFound {
			return err
		}
		return domain.ErrInternal
	}

	return nil
}

func validateFixedExpense(expense *domain.FixedExpense) error {

	if roundMoney(expense.Amount) <= 0 {
		return domain.ErrInvalidAmount
	}

	if expense.DueDay < 0 || expense.DueDay > 31 {
		return domain.ErrInvalidDueDay
	}

	return nil
}
