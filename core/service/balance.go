package service

import (
	"context"
	"errors"
	"math"
	"personal-finance/core/domain"
	"personal-finance/core/port"
)

// balanceEffect is the signed impact a transaction has on the stored balances:
// origin totals, debt pending balances and debt initial amounts.
type balanceEffect struct {
	origins  map[string]float64
	debts    map[string]float64
	initials map[string]float64
}

func newBalanceEffect() balanceEffect {
	return balanceEffect{
		origins:  map[string]float64{},
		debts:    map[string]float64{},
		initials: map[string]float64{},
	}
}

// minus returns e - other, key by key.
func (e balanceEffect) minus(other balanceEffect) balanceEffect {
	result := newBalanceEffect()
	merge := func(dst, a, b map[string]float64) {
		for k, v := range a {
			dst[k] += v
		}
		for k, v := range b {
			dst[k] -= v
		}
	}
	merge(result.origins, e.origins, other.origins)
	merge(result.debts, e.debts, other.debts)
	merge(result.initials, e.initials, other.initials)
	return result
}

// negate returns the effect that undoes e.
func (e balanceEffect) negate() balanceEffect {
	return newBalanceEffect().minus(e)
}

// balanceManager computes and applies the effect of transactions on origins and debts.
// It is shared by TransactionService and DebtService so both follow the same rules.
type balanceManager struct {
	originRepo port.OriginRepository
	debtRepo   port.DebtRepository
}

func isSet(id *string) bool {
	return id != nil && *id != ""
}

func roundMoney(amount float64) float64 {
	return math.Round(amount*100) / 100
}

// effectOf returns how a transaction changes the balances:
//
//	Income   → origin +amount
//	Output   → origin -amount
//	Exchange → origin -amount, destination +amount
//	Debt     → depends on the debt direction and the subject:
//	             Préstamo, Lent:     origin -amount | debt balance and initial amount +amount
//	             Préstamo, Borrowed: origin +amount | debt balance and initial amount +amount
//	             Abono, Lent:        origin +amount | debt balance -amount
//	             Abono, Borrowed:    origin -amount | debt balance -amount
//	             Aumento, Lent:      origin -amount | debt balance +amount
//	             Aumento, Borrowed:  origin +amount | debt balance +amount
//
// The origin is optional: a credit card purchase is an increase without origin.
// Legacy Debt transactions without debt_id have no effect.
func (bm *balanceManager) effectOf(ctx context.Context, tx *domain.Transaction) (balanceEffect, error) {

	effect := newBalanceEffect()
	amount := tx.Amount

	switch tx.Type {

	case domain.TransactionTypeIncome:
		if isSet(tx.OriginId) {
			effect.origins[*tx.OriginId] += amount
		}

	case domain.TransactionTypeOutput:
		if isSet(tx.OriginId) {
			effect.origins[*tx.OriginId] -= amount
		}

	case domain.TransactionTypeExchange:
		if isSet(tx.OriginId) {
			effect.origins[*tx.OriginId] -= amount
		}
		if isSet(tx.DestinationId) {
			effect.origins[*tx.DestinationId] += amount
		}

	case domain.TransactionTypeDebt:
		if !isSet(tx.DebtId) {
			return effect, nil
		}

		debt, err := bm.getDebt(ctx, *tx.DebtId)
		if err != nil {
			return effect, err
		}
		if debt.UserId != tx.UserId {
			return effect, domain.ErrForbidden
		}

		// moneyIn: the money enters the origin (+1) or leaves it (-1)
		var moneyIn float64

		switch tx.Subject {
		case domain.DebtSubjectOpening, domain.DebtSubjectIncrease:
			moneyIn = 1
			if debt.Direction == domain.DebtDirectionLent {
				moneyIn = -1
			}
			effect.debts[debt.ID] += amount
			if tx.Subject == domain.DebtSubjectOpening {
				effect.initials[debt.ID] += amount
			}

		case domain.DebtSubjectPayment:
			moneyIn = -1
			if debt.Direction == domain.DebtDirectionLent {
				moneyIn = 1
			}
			effect.debts[debt.ID] -= amount

		default:
			return effect, domain.ErrInvalidDebtSubject
		}

		if isSet(tx.OriginId) {
			effect.origins[*tx.OriginId] += moneyIn * amount
		}
	}

	return effect, nil
}

// apply writes the effect to the stored origins and debts, skipping zero deltas.
// A debt whose pending balance would go below zero fails with ErrDebtOverpayment;
// a debt that reaches zero is marked as Paid, otherwise as Active.
func (bm *balanceManager) apply(ctx context.Context, effect balanceEffect) error {

	for originId, delta := range effect.origins {

		if roundMoney(delta) == 0 {
			continue
		}

		origin, err := bm.originRepo.GetOriginById(ctx, originId)
		if err != nil {
			return mapNotFound(err)
		}

		origin.Total = roundMoney(origin.Total + delta)

		if _, err := bm.originRepo.UpdateOrigin(ctx, originId, origin); err != nil {
			return domain.ErrInternal
		}
	}

	debtIds := map[string]bool{}
	for id := range effect.debts {
		debtIds[id] = true
	}
	for id := range effect.initials {
		debtIds[id] = true
	}

	for debtId := range debtIds {

		balanceDelta := roundMoney(effect.debts[debtId])
		initialDelta := roundMoney(effect.initials[debtId])

		if balanceDelta == 0 && initialDelta == 0 {
			continue
		}

		debt, err := bm.getDebt(ctx, debtId)
		if err != nil {
			return err
		}

		debt.Balance = roundMoney(debt.Balance + balanceDelta)
		debt.InitialAmount = roundMoney(debt.InitialAmount + initialDelta)

		if debt.Balance < 0 {
			return domain.ErrDebtOverpayment
		}

		if debt.Balance == 0 {
			debt.Status = domain.DebtStatusPaid
		} else {
			debt.Status = domain.DebtStatusActive
		}

		if _, err := bm.debtRepo.UpdateDebt(ctx, debtId, debt); err != nil {
			return domain.ErrInternal
		}
	}

	return nil
}

func (bm *balanceManager) getDebt(ctx context.Context, id string) (*domain.Debt, error) {

	debt, err := bm.debtRepo.GetDebtById(ctx, id)
	if err != nil {
		return nil, mapNotFound(err)
	}

	return debt, nil
}

// mapNotFound keeps not-found errors (so they become a 404) and hides the rest.
func mapNotFound(err error) error {
	if err == domain.ErrDataNotFound {
		return err
	}
	if errors.Is(err, domain.ErrDataNotFound) || err.Error() == domain.ErrNoDocuments.Error() {
		return domain.ErrNoDocuments
	}
	return domain.ErrInternal
}
