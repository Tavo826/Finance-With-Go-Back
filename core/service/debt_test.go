package service

import (
	"context"
	"testing"

	"personal-finance/core/domain"
)

// --- mocks ---

type mockDebtRepo struct {
	debts   map[string]*domain.Debt
	nextId        int
	deleted       []string
	deletedByUser []string
}

func newMockDebtRepo(debts map[string]*domain.Debt) *mockDebtRepo {
	if debts == nil {
		debts = map[string]*domain.Debt{}
	}
	return &mockDebtRepo{debts: debts}
}

func (m *mockDebtRepo) GetDebtsByUserId(ctx context.Context, userId string, status string) ([]domain.Debt, error) {
	var result []domain.Debt
	for _, d := range m.debts {
		if d.UserId == userId && (status == "" || d.Status == status) {
			result = append(result, *d)
		}
	}
	return result, nil
}

func (m *mockDebtRepo) GetDebtById(ctx context.Context, id string) (*domain.Debt, error) {
	d, ok := m.debts[id]
	if !ok {
		return nil, domain.ErrDataNotFound
	}
	copy := *d
	return &copy, nil
}

func (m *mockDebtRepo) CreateDebt(ctx context.Context, debt *domain.Debt) (*domain.Debt, error) {
	m.nextId++
	debt.ID = "d" + string(rune('0'+m.nextId))
	copy := *debt
	m.debts[debt.ID] = &copy
	return debt, nil
}

func (m *mockDebtRepo) UpdateDebt(ctx context.Context, id string, updated *domain.Debt) (*domain.Debt, error) {
	copy := *updated
	m.debts[id] = &copy
	return updated, nil
}

func (m *mockDebtRepo) DeleteDebtsByUserId(ctx context.Context, userId string) error {
	m.deletedByUser = append(m.deletedByUser, userId)
	return nil
}

func (m *mockDebtRepo) DeleteDebt(ctx context.Context, id string) error {
	delete(m.debts, id)
	m.deleted = append(m.deleted, id)
	return nil
}

// --- helpers ---

func newServices(tRepo *mockTransactionRepo, oRepo *mockOriginRepo, dRepo *mockDebtRepo) (*TransactionService, *DebtService) {
	return NewTransactionService(tRepo, oRepo, dRepo, noopTxManager{}),
		NewDebtService(dRepo, tRepo, oRepo, noopTxManager{})
}

func payment(debtId, originId string, amount float64) *domain.Transaction {
	return &domain.Transaction{
		UserId:   "u1",
		DebtId:   strPtr(debtId),
		OriginId: strPtr(originId),
		Type:     domain.TransactionTypeDebt,
		Subject:  domain.DebtSubjectPayment,
		Amount:   amount,
	}
}

// --- CreateDebt ---

func TestCreateDebt_WithoutOrigin_OnlyRegistersDebt(t *testing.T) {
	tRepo := &mockTransactionRepo{}
	oRepo := newMockOriginRepo(map[string]*domain.Origin{})
	dRepo := newMockDebtRepo(nil)
	_, ds := newServices(tRepo, oRepo, dRepo)

	debt := &domain.Debt{UserId: "u1", Direction: domain.DebtDirectionLent, InitialAmount: 300}
	created, err := ds.CreateDebt(context.Background(), debt, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if created.Balance != 300 || created.InitialAmount != 300 || created.Status != domain.DebtStatusActive {
		t.Errorf("unexpected debt: %+v", created)
	}
	if len(tRepo.created) != 0 {
		t.Errorf("expected no transactions, got %d", len(tRepo.created))
	}
}

func TestCreateDebt_Lent_WithOrigin_MoneyLeavesOrigin(t *testing.T) {
	tRepo := &mockTransactionRepo{}
	oRepo := newMockOriginRepo(map[string]*domain.Origin{"o1": {ID: "o1", Total: 1000}})
	dRepo := newMockDebtRepo(nil)
	_, ds := newServices(tRepo, oRepo, dRepo)

	debt := &domain.Debt{UserId: "u1", Direction: domain.DebtDirectionLent, InitialAmount: 300}
	created, err := ds.CreateDebt(context.Background(), debt, "o1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := oRepo.origins["o1"].Total; got != 700 {
		t.Errorf("expected origin total 700, got %v", got)
	}
	stored := dRepo.debts[created.ID]
	if stored.Balance != 300 || stored.InitialAmount != 300 {
		t.Errorf("expected balance and initial 300, got %+v", stored)
	}
	if len(tRepo.created) != 1 || tRepo.created[0].Subject != domain.DebtSubjectOpening {
		t.Errorf("expected one opening transaction, got %+v", tRepo.created)
	}
}

func TestCreateDebt_Borrowed_WithOrigin_MoneyEntersOrigin(t *testing.T) {
	tRepo := &mockTransactionRepo{}
	oRepo := newMockOriginRepo(map[string]*domain.Origin{"o1": {ID: "o1", Total: 1000}})
	dRepo := newMockDebtRepo(nil)
	_, ds := newServices(tRepo, oRepo, dRepo)

	debt := &domain.Debt{UserId: "u1", Direction: domain.DebtDirectionBorrowed, InitialAmount: 250}
	if _, err := ds.CreateDebt(context.Background(), debt, "o1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := oRepo.origins["o1"].Total; got != 1250 {
		t.Errorf("expected origin total 1250, got %v", got)
	}
}

func TestCreateDebt_InvalidDirection(t *testing.T) {
	_, ds := newServices(&mockTransactionRepo{}, newMockOriginRepo(nil), newMockDebtRepo(nil))

	_, err := ds.CreateDebt(context.Background(), &domain.Debt{UserId: "u1", Direction: "Other", InitialAmount: 10}, "")
	if err != domain.ErrInvalidDebtDirection {
		t.Fatalf("expected ErrInvalidDebtDirection, got %v", err)
	}
}

// --- payments (Abono) through TransactionService ---

func TestPayment_Lent_MoneyEntersOrigin_BalanceDrops(t *testing.T) {
	oRepo := newMockOriginRepo(map[string]*domain.Origin{"o1": {ID: "o1", Total: 100}})
	dRepo := newMockDebtRepo(map[string]*domain.Debt{
		"d1": {ID: "d1", UserId: "u1", Direction: domain.DebtDirectionLent, InitialAmount: 300, Balance: 300, Status: domain.DebtStatusActive},
	})
	ts, _ := newServices(&mockTransactionRepo{}, oRepo, dRepo)

	if _, err := ts.CreateTransaction(context.Background(), payment("d1", "o1", 120)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := oRepo.origins["o1"].Total; got != 220 {
		t.Errorf("expected origin total 220, got %v", got)
	}
	if got := dRepo.debts["d1"]; got.Balance != 180 || got.Status != domain.DebtStatusActive {
		t.Errorf("expected active debt with balance 180, got %+v", got)
	}
}

func TestPayment_Borrowed_FullPayment_MarksPaid(t *testing.T) {
	oRepo := newMockOriginRepo(map[string]*domain.Origin{"o1": {ID: "o1", Total: 500}})
	dRepo := newMockDebtRepo(map[string]*domain.Debt{
		"d1": {ID: "d1", UserId: "u1", Direction: domain.DebtDirectionBorrowed, InitialAmount: 200, Balance: 200, Status: domain.DebtStatusActive},
	})
	ts, _ := newServices(&mockTransactionRepo{}, oRepo, dRepo)

	if _, err := ts.CreateTransaction(context.Background(), payment("d1", "o1", 200)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := oRepo.origins["o1"].Total; got != 300 {
		t.Errorf("expected origin total 300, got %v", got)
	}
	if got := dRepo.debts["d1"]; got.Balance != 0 || got.Status != domain.DebtStatusPaid {
		t.Errorf("expected paid debt with balance 0, got %+v", got)
	}
}

func TestPayment_Overpayment_Fails(t *testing.T) {
	oRepo := newMockOriginRepo(map[string]*domain.Origin{"o1": {ID: "o1", Total: 500}})
	dRepo := newMockDebtRepo(map[string]*domain.Debt{
		"d1": {ID: "d1", UserId: "u1", Direction: domain.DebtDirectionBorrowed, InitialAmount: 200, Balance: 50, Status: domain.DebtStatusActive},
	})
	ts, _ := newServices(&mockTransactionRepo{}, oRepo, dRepo)

	_, err := ts.CreateTransaction(context.Background(), payment("d1", "o1", 80))
	if err != domain.ErrDebtOverpayment {
		t.Fatalf("expected ErrDebtOverpayment, got %v", err)
	}
}

func TestPayment_WithoutDebt_Fails(t *testing.T) {
	ts, _ := newServices(&mockTransactionRepo{}, newMockOriginRepo(nil), newMockDebtRepo(nil))

	tx := &domain.Transaction{UserId: "u1", Type: domain.TransactionTypeDebt, Subject: domain.DebtSubjectPayment, Amount: 10}
	if _, err := ts.CreateTransaction(context.Background(), tx); err != domain.ErrDebtRequired {
		t.Fatalf("expected ErrDebtRequired, got %v", err)
	}
}

func TestPayment_OtherUsersDebt_Forbidden(t *testing.T) {
	dRepo := newMockDebtRepo(map[string]*domain.Debt{
		"d1": {ID: "d1", UserId: "someone-else", Direction: domain.DebtDirectionLent, Balance: 100, Status: domain.DebtStatusActive},
	})
	ts, _ := newServices(&mockTransactionRepo{}, newMockOriginRepo(map[string]*domain.Origin{"o1": {ID: "o1"}}), dRepo)

	if _, err := ts.CreateTransaction(context.Background(), payment("d1", "o1", 10)); err != domain.ErrForbidden {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestUpdatePayment_AmountChanges_ReconcilesDebtAndOrigin(t *testing.T) {
	actual := payment("d1", "o1", 100)
	updated := payment("d1", "o1", 40)

	oRepo := newMockOriginRepo(map[string]*domain.Origin{"o1": {ID: "o1", Total: 600}})
	dRepo := newMockDebtRepo(map[string]*domain.Debt{
		"d1": {ID: "d1", UserId: "u1", Direction: domain.DebtDirectionLent, InitialAmount: 300, Balance: 200, Status: domain.DebtStatusActive},
	})
	tRepo := &mockTransactionRepo{
		getByIdFunc: func(ctx context.Context, id string) (*domain.Transaction, error) { return actual, nil },
		updateFunc: func(ctx context.Context, id string, tx *domain.Transaction) (*domain.Transaction, error) {
			return tx, nil
		},
	}
	ts, _ := newServices(tRepo, oRepo, dRepo)

	if _, err := ts.UpdateTransaction(context.Background(), "t1", updated); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 60 less received: origin 600 - 60 = 540, debt 200 + 60 = 260
	if got := oRepo.origins["o1"].Total; got != 540 {
		t.Errorf("expected origin total 540, got %v", got)
	}
	if got := dRepo.debts["d1"].Balance; got != 260 {
		t.Errorf("expected debt balance 260, got %v", got)
	}
}

func TestDeletePayment_ReopensPaidDebt(t *testing.T) {
	stored := payment("d1", "o1", 200)

	oRepo := newMockOriginRepo(map[string]*domain.Origin{"o1": {ID: "o1", Total: 300}})
	dRepo := newMockDebtRepo(map[string]*domain.Debt{
		"d1": {ID: "d1", UserId: "u1", Direction: domain.DebtDirectionBorrowed, InitialAmount: 200, Balance: 0, Status: domain.DebtStatusPaid},
	})
	tRepo := &mockTransactionRepo{
		getByIdFunc: func(ctx context.Context, id string) (*domain.Transaction, error) { return stored, nil },
	}
	ts, _ := newServices(tRepo, oRepo, dRepo)

	if err := ts.DeleteTransaction(context.Background(), "t1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// the payment made is given back to the origin and the debt is pending again
	if got := oRepo.origins["o1"].Total; got != 500 {
		t.Errorf("expected origin total 500, got %v", got)
	}
	if got := dRepo.debts["d1"]; got.Balance != 200 || got.Status != domain.DebtStatusActive {
		t.Errorf("expected active debt with balance 200, got %+v", got)
	}
}

func TestDeleteOpeningTransaction_Fails(t *testing.T) {
	stored := &domain.Transaction{UserId: "u1", DebtId: strPtr("d1"), Type: domain.TransactionTypeDebt, Subject: domain.DebtSubjectOpening, Amount: 10}
	tRepo := &mockTransactionRepo{
		getByIdFunc: func(ctx context.Context, id string) (*domain.Transaction, error) { return stored, nil },
	}
	ts, _ := newServices(tRepo, newMockOriginRepo(nil), newMockDebtRepo(nil))

	if err := ts.DeleteTransaction(context.Background(), "t1"); err != domain.ErrDebtOpeningDelete {
		t.Fatalf("expected ErrDebtOpeningDelete, got %v", err)
	}
}

// --- increases (Aumento) through TransactionService ---

func increase(debtId, originId string, amount float64) *domain.Transaction {
	tx := payment(debtId, originId, amount)
	tx.Subject = domain.DebtSubjectIncrease
	if originId == "" {
		tx.OriginId = nil
	}
	return tx
}

func TestIncrease_WithoutOrigin_RaisesBalanceOnly(t *testing.T) {
	oRepo := newMockOriginRepo(map[string]*domain.Origin{"o1": {ID: "o1", Total: 500}})
	dRepo := newMockDebtRepo(map[string]*domain.Debt{
		"d1": {ID: "d1", UserId: "u1", Direction: domain.DebtDirectionBorrowed, InitialAmount: 200, Balance: 150, Status: domain.DebtStatusActive},
	})
	ts, _ := newServices(&mockTransactionRepo{}, oRepo, dRepo)

	if _, err := ts.CreateTransaction(context.Background(), increase("d1", "", 80)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := dRepo.debts["d1"]; got.Balance != 230 || got.InitialAmount != 200 {
		t.Errorf("expected balance 230 and initial amount 200, got %+v", got)
	}
	if got := oRepo.origins["o1"].Total; got != 500 {
		t.Errorf("expected origin total 500, got %v", got)
	}
}

func TestIncrease_WithOrigin_MovesMoneyByDirection(t *testing.T) {
	cases := map[string]float64{
		domain.DebtDirectionBorrowed: 580, // the user receives more money
		domain.DebtDirectionLent:     420, // the user lends more money
	}
	for direction, expected := range cases {
		oRepo := newMockOriginRepo(map[string]*domain.Origin{"o1": {ID: "o1", Total: 500}})
		dRepo := newMockDebtRepo(map[string]*domain.Debt{
			"d1": {ID: "d1", UserId: "u1", Direction: direction, InitialAmount: 200, Balance: 200, Status: domain.DebtStatusActive},
		})
		ts, _ := newServices(&mockTransactionRepo{}, oRepo, dRepo)

		if _, err := ts.CreateTransaction(context.Background(), increase("d1", "o1", 80)); err != nil {
			t.Fatalf("%s: unexpected error: %v", direction, err)
		}
		if got := oRepo.origins["o1"].Total; got != expected {
			t.Errorf("%s: expected origin total %v, got %v", direction, expected, got)
		}
		if got := dRepo.debts["d1"].Balance; got != 280 {
			t.Errorf("%s: expected balance 280, got %v", direction, got)
		}
	}
}

func TestIncrease_ReopensPaidDebt(t *testing.T) {
	dRepo := newMockDebtRepo(map[string]*domain.Debt{
		"d1": {ID: "d1", UserId: "u1", Direction: domain.DebtDirectionBorrowed, InitialAmount: 200, Balance: 0, Status: domain.DebtStatusPaid},
	})
	ts, _ := newServices(&mockTransactionRepo{}, newMockOriginRepo(nil), dRepo)

	if _, err := ts.CreateTransaction(context.Background(), increase("d1", "", 60)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := dRepo.debts["d1"]; got.Balance != 60 || got.Status != domain.DebtStatusActive {
		t.Errorf("expected active debt with balance 60, got %+v", got)
	}
}

func TestDeleteIncrease_RevertsBalance_UnlessAlreadyPaid(t *testing.T) {
	stored := increase("d1", "", 80)
	tRepo := &mockTransactionRepo{
		getByIdFunc: func(ctx context.Context, id string) (*domain.Transaction, error) { return stored, nil },
	}
	dRepo := newMockDebtRepo(map[string]*domain.Debt{
		"d1": {ID: "d1", UserId: "u1", Direction: domain.DebtDirectionBorrowed, InitialAmount: 200, Balance: 130, Status: domain.DebtStatusActive},
	})
	ts, _ := newServices(tRepo, newMockOriginRepo(nil), dRepo)

	if err := ts.DeleteTransaction(context.Background(), "t1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := dRepo.debts["d1"].Balance; got != 50 {
		t.Errorf("expected balance 50, got %v", got)
	}

	// only 50 pending: part of the 80 was already paid, so it cannot be removed
	if err := ts.DeleteTransaction(context.Background(), "t1"); err != domain.ErrDebtOverpayment {
		t.Errorf("expected ErrDebtOverpayment, got %v", err)
	}
}

// --- DeleteDebt ---

func TestDeleteDebt_RevertsOriginsOfAllItsTransactions(t *testing.T) {
	oRepo := newMockOriginRepo(map[string]*domain.Origin{"o1": {ID: "o1", Total: 820}})
	dRepo := newMockDebtRepo(map[string]*domain.Debt{
		"d1": {ID: "d1", UserId: "u1", Direction: domain.DebtDirectionLent, InitialAmount: 300, Balance: 180, Status: domain.DebtStatusActive},
	})
	opening := &domain.Transaction{UserId: "u1", DebtId: strPtr("d1"), OriginId: strPtr("o1"), Type: domain.TransactionTypeDebt, Subject: domain.DebtSubjectOpening, Amount: 300}
	tRepo := &mockTransactionRepo{
		byDebt: []domain.Transaction{*opening, *payment("d1", "o1", 120)},
	}
	_, ds := newServices(tRepo, oRepo, dRepo)

	if err := ds.DeleteDebt(context.Background(), "d1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// lent 300 (-300) and received 120 (+120): reverting gives the origin +180
	if got := oRepo.origins["o1"].Total; got != 1000 {
		t.Errorf("expected origin total 1000, got %v", got)
	}
	if _, ok := dRepo.debts["d1"]; ok {
		t.Errorf("expected debt to be deleted")
	}
	if len(tRepo.deletedByDebt) != 1 || tRepo.deletedByDebt[0] != "d1" {
		t.Errorf("expected the debt transactions to be deleted, got %v", tRepo.deletedByDebt)
	}
}

// --- report ---

func TestCalculateDebtSummary(t *testing.T) {
	debts := []domain.Debt{
		{ID: "d1", Direction: domain.DebtDirectionLent, Balance: 180, Status: domain.DebtStatusActive},
		{ID: "d2", Direction: domain.DebtDirectionBorrowed, Balance: 50, Status: domain.DebtStatusActive},
		{ID: "d3", Direction: domain.DebtDirectionBorrowed, Balance: 0, Status: domain.DebtStatusPaid},
	}
	transactions := []domain.Transaction{
		*payment("d1", "o1", 120),
		*payment("d3", "o1", 70),
		{Type: domain.TransactionTypeIncome, Amount: 1000},
	}

	summary := calculateDebtSummary(transactions, debts)

	if summary.PaymentsReceived != 120 || summary.PaymentsMade != 70 {
		t.Errorf("unexpected payments: %+v", summary)
	}
	if summary.PendingOwedToMe != 180 || summary.PendingIOwe != 50 || summary.ActiveDebts != 2 {
		t.Errorf("unexpected pending balances: %+v", summary)
	}
}

func TestReport_PurchasesOnDebtAreExpenses(t *testing.T) {
	debts := []domain.Debt{
		{ID: "card", Direction: domain.DebtDirectionBorrowed, Balance: 100, Status: domain.DebtStatusActive},
		{ID: "friend", Direction: domain.DebtDirectionLent, Balance: 100, Status: domain.DebtStatusActive},
	}
	purchase := increase("card", "", 80)
	purchase.OutputCategory = "Ni urgente ni importante"

	transactions := []domain.Transaction{
		{Type: domain.TransactionTypeIncome, Amount: 1000},
		{Type: domain.TransactionTypeOutput, Amount: 50, OutputCategory: "Ni urgente ni importante"},
		*purchase,
		*increase("card", "o1", 300),  // cash loan: enters an origin, not an expense
		*increase("friend", "", 200),  // money lent, not an expense
		*payment("card", "o1", 70),    // paying the card does not count the purchase twice
	}

	filtered := filterTransactionsByType(transactions, debts)
	income, expenses := calculateIncomeAndExpenses(filtered)
	if income != 1000 || expenses != 130 {
		t.Errorf("expected income 1000 and expenses 130, got %v and %v", income, expenses)
	}

	categories := calculateCategorySummary(filtered)
	if len(categories) != 1 || categories[0].TotalExpenses != 130 || categories[0].Count != 2 {
		t.Errorf("unexpected categories: %+v", categories)
	}

	summary := calculateDebtSummary(transactions, debts)
	if summary.PurchasesOnDebt != 80 || summary.PaymentsMade != 70 {
		t.Errorf("unexpected debt summary: %+v", summary)
	}
}
