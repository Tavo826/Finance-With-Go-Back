package service

import (
	"context"
	"errors"
	"personal-finance/core/domain"
	"personal-finance/core/port"
)

type TransactionService struct {
	transactionRepo port.TransactionRepository
	originRepo      port.OriginRepository
	txManager       port.TransactionManager
	balances        *balanceManager
}

func NewTransactionService(
	transactionRepo port.TransactionRepository,
	originRepo port.OriginRepository,
	debtRepo port.DebtRepository,
	txManager port.TransactionManager,
) *TransactionService {

	return &TransactionService{
		transactionRepo: transactionRepo,
		originRepo:      originRepo,
		txManager:       txManager,
		balances:        &balanceManager{originRepo: originRepo, debtRepo: debtRepo},
	}
}

func (ts *TransactionService) GetStatus(ctx context.Context) string {

	return "OK"
}

func (ts *TransactionService) GetTransactionsByUserId(ctx context.Context, page, limit uint64, userId string) ([]domain.Transaction, int64, int, error) {

	transactions, totalDocuments, totalPages, err := ts.transactionRepo.GetTransactionsByUserId(ctx, page, limit, userId)
	if err != nil {
		return nil, 0, 0, domain.ErrInternal
	}

	return transactions, totalDocuments, totalPages, nil
}

func (ts *TransactionService) GetTransactionsByDate(
	ctx context.Context,
	userId string,
	page, limit uint64,
	year int,
	month int,
) ([]domain.Transaction, int64, int, error) {

	transactions, totalDocuments, totalPages, err := ts.transactionRepo.GetTransactionsByDate(ctx, userId, page, limit, year, month)
	if err != nil {
		return nil, 0, 0, domain.ErrInternal
	}

	return transactions, totalDocuments, totalPages, nil
}

func (ts *TransactionService) GetTransactionsByType(
	ctx context.Context,
	userId string,
	page, limit uint64,
	transaction_type string,
) ([]domain.Transaction, int64, int, error) {

	transactions, totalDocuments, totalPages, err := ts.transactionRepo.GetTransactionsByType(ctx, userId, page, limit, transaction_type)
	if err != nil {
		return nil, 0, 0, domain.ErrInternal
	}

	return transactions, totalDocuments, totalPages, nil
}

func (ts *TransactionService) GetTransactionById(ctx context.Context, id string) (*domain.Transaction, error) {

	transaction, err := ts.transactionRepo.GetTransactionById(ctx, id)
	if err != nil {
		if err == domain.ErrDataNotFound {
			return nil, err
		}
		if errors.Is(err, domain.ErrDataNotFound) {
			return nil, domain.ErrNoDocuments
		}
		return nil, domain.ErrInternal
	}

	return transaction, nil
}

// validateTransaction checks the rules that depend on the transaction type.
func validateTransaction(transaction *domain.Transaction) error {

	if transaction.Amount <= 0 {
		return domain.ErrInvalidAmount
	}

	if transaction.Type == domain.TransactionTypeDebt {
		if !isSet(transaction.DebtId) {
			return domain.ErrDebtRequired
		}
		if !domain.IsValidDebtSubject(transaction.Subject) {
			return domain.ErrInvalidDebtSubject
		}
	} else {
		// only debt transactions can reference a debt
		transaction.DebtId = nil
	}

	if transaction.Type != domain.TransactionTypeExchange {
		// only exchanges have a destination
		transaction.DestinationId = nil
	}

	return nil
}

// CreateTransaction inserts the transaction and applies its effect on the
// origin(s) and debt (if any) atomically: either all writes commit or none does.
// A debt payment (type Debt, subject Abono) lowers the debt pending balance and
// fails with ErrDebtOverpayment if it exceeds it. A debt increase (subject Aumento)
// raises it and reopens the debt if it was paid.
func (ts *TransactionService) CreateTransaction(ctx context.Context, transaction *domain.Transaction) (*domain.Transaction, error) {

	if err := validateTransaction(transaction); err != nil {
		return nil, err
	}

	err := ts.txManager.WithTransaction(ctx, func(txCtx context.Context) error {

		effect, err := ts.balances.effectOf(txCtx, transaction)
		if err != nil {
			return err
		}

		created, err := ts.transactionRepo.CreateTransaction(txCtx, transaction)
		if err != nil {
			if err == domain.ErrConflictingData {
				return err
			}
			return domain.ErrInternal
		}
		*transaction = *created

		return ts.balances.apply(txCtx, effect)
	})
	if err != nil {
		return nil, err
	}

	return transaction, nil
}

// CreateTransactionExchange moves money from origin_id to destination_id.
// It is kept as its own endpoint; the balance rules are the same as CreateTransaction.
func (ts *TransactionService) CreateTransactionExchange(ctx context.Context, transaction *domain.Transaction) (*domain.Transaction, error) {

	transaction.Type = domain.TransactionTypeExchange

	return ts.CreateTransaction(ctx, transaction)
}

// UpdateTransaction reverts the effect of the stored transaction and applies the
// effect of the updated one (only the net difference is written), atomically.
func (ts *TransactionService) UpdateTransaction(ctx context.Context, id string, transaction *domain.Transaction) (*domain.Transaction, error) {

	if err := validateTransaction(transaction); err != nil {
		return nil, err
	}

	err := ts.txManager.WithTransaction(ctx, func(txCtx context.Context) error {

		actualTransaction, err := ts.GetTransactionById(txCtx, id)
		if err != nil {
			return err
		}

		if err := ts.reconcileBalances(txCtx, actualTransaction, transaction); err != nil {
			return err
		}

		_, err = ts.transactionRepo.UpdateTransaction(txCtx, id, transaction)
		if err != nil {
			if err == domain.ErrConflictingData {
				return err
			}
			if err == domain.ErrDataNotFound {
				return domain.ErrDataNotFound
			}
			return domain.ErrInternal
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	transaction.ID = id

	return transaction, nil
}

// reconcileBalances applies (effect of updated) - (effect of actual) on the
// affected origins and debts: origin, destination, debt, type and/or amount changes.
func (ts *TransactionService) reconcileBalances(ctx context.Context, actualTransaction *domain.Transaction, updatedTransaction *domain.Transaction) error {

	oldEffect, err := ts.balances.effectOf(ctx, actualTransaction)
	if err != nil {
		return err
	}

	newEffect, err := ts.balances.effectOf(ctx, updatedTransaction)
	if err != nil {
		return err
	}

	return ts.balances.apply(ctx, newEffect.minus(oldEffect))
}

func (ts *TransactionService) UpdateTotalOrigin(ctx context.Context, originId string, transactionType string, amount float64) error {

	origin, err := ts.originRepo.GetOriginById(ctx, originId)
	if err != nil {
		if err == domain.ErrDataNotFound {
			return err
		}
		if errors.Is(err, domain.ErrDataNotFound) {
			return domain.ErrNoDocuments
		}
		return domain.ErrInternal
	}

	if transactionType == domain.TransactionTypeIncome {
		origin.Total += amount
	} else if transactionType == domain.TransactionTypeOutput {
		origin.Total -= amount
	}

	_, err = ts.originRepo.UpdateOrigin(ctx, originId, origin)
	if err != nil {
		return domain.ErrInternal
	}

	return nil
}

// DeleteTransaction reverts the transaction's effect on its origin(s) and debt
// (if any) and deletes it atomically. The opening transaction of a debt cannot
// be deleted on its own: the debt has to be deleted instead.
func (ts *TransactionService) DeleteTransaction(ctx context.Context, id string) error {

	return ts.txManager.WithTransaction(ctx, func(txCtx context.Context) error {

		transaction, err := ts.GetTransactionById(txCtx, id)
		if err != nil {
			return err
		}

		if transaction.Type == domain.TransactionTypeDebt &&
			isSet(transaction.DebtId) &&
			transaction.Subject == domain.DebtSubjectOpening {
			return domain.ErrDebtOpeningDelete
		}

		effect, err := ts.balances.effectOf(txCtx, transaction)
		if err != nil {
			return err
		}

		if err := ts.balances.apply(txCtx, effect.negate()); err != nil {
			return err
		}

		return ts.transactionRepo.DeleteTransaction(txCtx, id)
	})
}
