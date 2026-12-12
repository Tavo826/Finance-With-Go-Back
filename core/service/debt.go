package service

import (
	"context"
	"personal-finance/core/domain"
	"personal-finance/core/port"
	"time"
)

type DebtService struct {
	debtRepo        port.DebtRepository
	transactionRepo port.TransactionRepository
	txManager       port.TransactionManager
	balances        *balanceManager
}

func NewDebtService(
	debtRepo port.DebtRepository,
	transactionRepo port.TransactionRepository,
	originRepo port.OriginRepository,
	txManager port.TransactionManager,
) *DebtService {

	return &DebtService{
		debtRepo:        debtRepo,
		transactionRepo: transactionRepo,
		txManager:       txManager,
		balances:        &balanceManager{originRepo: originRepo, debtRepo: debtRepo},
	}
}

func (ds *DebtService) GetDebtsByUserId(ctx context.Context, userId string, status string) ([]domain.Debt, error) {

	debts, err := ds.debtRepo.GetDebtsByUserId(ctx, userId, status)
	if err != nil {
		return nil, domain.ErrInternal
	}

	return debts, nil
}

func (ds *DebtService) GetDebtById(ctx context.Context, id string) (*domain.Debt, error) {

	return ds.balances.getDebt(ctx, id)
}

func (ds *DebtService) GetDebtTransactions(ctx context.Context, id string) ([]domain.Transaction, error) {

	if _, err := ds.balances.getDebt(ctx, id); err != nil {
		return nil, err
	}

	transactions, err := ds.transactionRepo.GetTransactionsByDebtId(ctx, id)
	if err != nil {
		return nil, domain.ErrInternal
	}

	return transactions, nil
}

// CreateDebt registers a new debt. Without originId only the debt is stored, with
// its balance equal to the initial amount. With originId it also creates the
// opening transaction (type Debt, subject Préstamo), which moves the origin
// balance (out if the user lent, in if the user borrowed), all atomically.
func (ds *DebtService) CreateDebt(ctx context.Context, debt *domain.Debt, originId string) (*domain.Debt, error) {

	if !domain.IsValidDebtDirection(debt.Direction) {
		return nil, domain.ErrInvalidDebtDirection
	}

	amount := roundMoney(debt.InitialAmount)
	if amount <= 0 {
		return nil, domain.ErrInvalidAmount
	}

	now := time.Now()
	debt.Status = domain.DebtStatusActive
	debt.CreatedAt = now
	debt.UpdatedAt = now

	if originId == "" {

		debt.InitialAmount = amount
		debt.Balance = amount

		created, err := ds.debtRepo.CreateDebt(ctx, debt)
		if err != nil {
			return nil, domain.ErrInternal
		}

		return created, nil
	}

	err := ds.txManager.WithTransaction(ctx, func(txCtx context.Context) error {

		// The debt starts at zero: applying the opening transaction's effect
		// sets its balance and initial amount and moves the origin balance.
		debt.InitialAmount = 0
		debt.Balance = 0

		created, err := ds.debtRepo.CreateDebt(txCtx, debt)
		if err != nil {
			return domain.ErrInternal
		}
		*debt = *created

		debtId := debt.ID
		origin := originId

		opening := &domain.Transaction{
			UserId:           debt.UserId,
			OriginId:         &origin,
			DebtId:           &debtId,
			Amount:           amount,
			Type:             domain.TransactionTypeDebt,
			Subject:          domain.DebtSubjectOpening,
			PersonOrBusiness: debt.PersonOrBusiness,
			Description:      debt.Description,
			CreatedAtString:  debt.CreatedAtString,
			CreatedAt:        now,
			UpdatedAt:        now,
		}

		effect, err := ds.balances.effectOf(txCtx, opening)
		if err != nil {
			return err
		}

		if _, err := ds.transactionRepo.CreateTransaction(txCtx, opening); err != nil {
			return domain.ErrInternal
		}

		if err := ds.balances.apply(txCtx, effect); err != nil {
			return err
		}

		debt.InitialAmount = amount
		debt.Balance = amount

		return nil
	})
	if err != nil {
		return nil, err
	}

	return debt, nil
}

// UpdateDebt changes only the descriptive fields. Amounts change through transactions.
func (ds *DebtService) UpdateDebt(ctx context.Context, id string, debt *domain.Debt) (*domain.Debt, error) {

	actual, err := ds.balances.getDebt(ctx, id)
	if err != nil {
		return nil, err
	}

	actual.PersonOrBusiness = debt.PersonOrBusiness
	actual.Description = debt.Description
	if debt.CreatedAtString != "" {
		actual.CreatedAtString = debt.CreatedAtString
	}
	actual.UpdatedAt = time.Now()

	updated, err := ds.debtRepo.UpdateDebt(ctx, id, actual)
	if err != nil {
		if err == domain.ErrDataNotFound {
			return nil, err
		}
		return nil, domain.ErrInternal
	}

	return updated, nil
}

// DeleteDebt reverts the effect of every transaction of the debt on the origins,
// deletes those transactions and then the debt, atomically.
func (ds *DebtService) DeleteDebt(ctx context.Context, id string) error {

	return ds.txManager.WithTransaction(ctx, func(txCtx context.Context) error {

		if _, err := ds.balances.getDebt(txCtx, id); err != nil {
			return err
		}

		transactions, err := ds.transactionRepo.GetTransactionsByDebtId(txCtx, id)
		if err != nil {
			return domain.ErrInternal
		}

		originsEffect := newBalanceEffect()

		for i := range transactions {
			effect, err := ds.balances.effectOf(txCtx, &transactions[i])
			if err != nil {
				return err
			}
			// only the origins are reverted: the debt itself is going to be deleted
			for originId, delta := range effect.origins {
				originsEffect.origins[originId] -= delta
			}
		}

		if err := ds.balances.apply(txCtx, originsEffect); err != nil {
			return err
		}

		if err := ds.transactionRepo.DeleteTransactionsByDebtId(txCtx, id); err != nil {
			return domain.ErrInternal
		}

		return ds.debtRepo.DeleteDebt(txCtx, id)
	})
}
