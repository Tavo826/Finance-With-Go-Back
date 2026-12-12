package service

import (
	"context"
	"testing"

	"personal-finance/core/domain"
)

// --- mocks ---

type mockTransactionRepo struct {
	getByIdFunc func(ctx context.Context, id string) (*domain.Transaction, error)
	updateFunc  func(ctx context.Context, id string, tx *domain.Transaction) (*domain.Transaction, error)

	byDebt        []domain.Transaction // transactions returned by GetTransactionsByDebtId
	created       []domain.Transaction
	deleted       []string
	deletedByDebt []string
	deletedByUser []string
}

func (m *mockTransactionRepo) GetTransactionsByUserId(ctx context.Context, page, limit uint64, userId string) ([]domain.Transaction, int64, int, error) {
	return nil, 0, 0, nil
}

func (m *mockTransactionRepo) GetTransactionsByDate(ctx context.Context, userId string, page, limit uint64, year int, month int) ([]domain.Transaction, int64, int, error) {
	return nil, 0, 0, nil
}

func (m *mockTransactionRepo) GetTransactionsByType(ctx context.Context, userId string, page, limit uint64, transaction_type string) ([]domain.Transaction, int64, int, error) {
	return nil, 0, 0, nil
}

func (m *mockTransactionRepo) GetTransactionById(ctx context.Context, id string) (*domain.Transaction, error) {
	return m.getByIdFunc(ctx, id)
}

func (m *mockTransactionRepo) CreateTransaction(ctx context.Context, tx *domain.Transaction) (*domain.Transaction, error) {
	m.created = append(m.created, *tx)
	return tx, nil
}

func (m *mockTransactionRepo) UpdateTransaction(ctx context.Context, id string, tx *domain.Transaction) (*domain.Transaction, error) {
	return m.updateFunc(ctx, id, tx)
}

func (m *mockTransactionRepo) DeleteTransaction(ctx context.Context, id string) error {
	m.deleted = append(m.deleted, id)
	return nil
}

func (m *mockTransactionRepo) DeleteTransactionsByUserId(ctx context.Context, id string) error {
	m.deletedByUser = append(m.deletedByUser, id)
	return nil
}

func (m *mockTransactionRepo) GetTransactionsByDebtId(ctx context.Context, debtId string) ([]domain.Transaction, error) {
	var result []domain.Transaction
	for _, tx := range m.byDebt {
		if tx.DebtId != nil && *tx.DebtId == debtId {
			result = append(result, tx)
		}
	}
	return result, nil
}

func (m *mockTransactionRepo) DeleteTransactionsByDebtId(ctx context.Context, debtId string) error {
	m.deletedByDebt = append(m.deletedByDebt, debtId)
	return nil
}

type originUpdateCall struct {
	id     string
	typ    string
	amount float64
	total  float64 // resulting Total after applying the delta
}

type mockOriginRepo struct {
	origins   map[string]*domain.Origin
	getErr        error
	updateLog     []originUpdateCall
	deletedByUser []string
}

func newMockOriginRepo(origins map[string]*domain.Origin) *mockOriginRepo {
	return &mockOriginRepo{origins: origins}
}

func (m *mockOriginRepo) GetOriginsByUserId(ctx context.Context, userId string) ([]domain.Origin, error) {
	return nil, nil
}

func (m *mockOriginRepo) GetOriginById(ctx context.Context, id string) (*domain.Origin, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	o, ok := m.origins[id]
	if !ok {
		return nil, domain.ErrDataNotFound
	}
	copy := *o
	return &copy, nil
}

func (m *mockOriginRepo) CreateOrigin(ctx context.Context, origin *domain.Origin) (*domain.Origin, error) {
	return origin, nil
}

func (m *mockOriginRepo) UpdateOrigin(ctx context.Context, id string, updated *domain.Origin) (*domain.Origin, error) {
	m.origins[id] = updated
	return updated, nil
}

func (m *mockOriginRepo) DeleteOrigin(ctx context.Context, id string) error {
	return nil
}

func (m *mockOriginRepo) DeleteOriginsByUserId(ctx context.Context, userId string) error {
	m.deletedByUser = append(m.deletedByUser, userId)
	return nil
}

// noopTxManager runs fn directly against the given ctx, without any real
// transactional guarantees - sufficient for unit tests against in-memory mocks.
type noopTxManager struct{}

func (noopTxManager) WithTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

// --- helpers ---

func strPtr(s string) *string { return &s }

func newTransactionService(tRepo *mockTransactionRepo, oRepo *mockOriginRepo) *TransactionService {
	return NewTransactionService(tRepo, oRepo, newMockDebtRepo(nil), noopTxManager{})
}

// --- UpdateTotalOrigin ---

func TestUpdateTotalOrigin_Income(t *testing.T) {
	oRepo := newMockOriginRepo(map[string]*domain.Origin{
		"o1": {ID: "o1", Total: 100},
	})
	ts := newTransactionService(&mockTransactionRepo{}, oRepo)

	if err := ts.UpdateTotalOrigin(context.Background(), "o1", "Income", 50); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := oRepo.origins["o1"].Total; got != 150 {
		t.Errorf("expected total 150, got %v", got)
	}
}

func TestUpdateTotalOrigin_Output(t *testing.T) {
	oRepo := newMockOriginRepo(map[string]*domain.Origin{
		"o1": {ID: "o1", Total: 100},
	})
	ts := newTransactionService(&mockTransactionRepo{}, oRepo)

	if err := ts.UpdateTotalOrigin(context.Background(), "o1", "Output", 30); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := oRepo.origins["o1"].Total; got != 70 {
		t.Errorf("expected total 70, got %v", got)
	}
}

func TestUpdateTotalOrigin_OriginNotFound(t *testing.T) {
	oRepo := newMockOriginRepo(map[string]*domain.Origin{})
	ts := newTransactionService(&mockTransactionRepo{}, oRepo)

	err := ts.UpdateTotalOrigin(context.Background(), "missing", "Income", 10)
	if err != domain.ErrDataNotFound {
		t.Fatalf("expected ErrDataNotFound, got %v", err)
	}
}

// --- UpdateTransaction / reconcileOriginBalance ---

func TestUpdateTransaction_SameOrigin_TypeChanges(t *testing.T) {
	actual := &domain.Transaction{OriginId: strPtr("o1"), Type: "Income", Amount: 100}
	updated := &domain.Transaction{OriginId: strPtr("o1"), Type: "Output", Amount: 50}

	oRepo := newMockOriginRepo(map[string]*domain.Origin{
		"o1": {ID: "o1", Total: 200},
	})
	tRepo := &mockTransactionRepo{
		getByIdFunc: func(ctx context.Context, id string) (*domain.Transaction, error) { return actual, nil },
		updateFunc: func(ctx context.Context, id string, tx *domain.Transaction) (*domain.Transaction, error) {
			return tx, nil
		},
	}
	ts := newTransactionService(tRepo, oRepo)

	if _, err := ts.UpdateTransaction(context.Background(), "t1", updated); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// undo the +100 income, apply the -50 output => 200 - 100 - 50 = 50
	if got := oRepo.origins["o1"].Total; got != 50 {
		t.Errorf("expected total 50, got %v", got)
	}
}

func TestUpdateTransaction_SameOrigin_AmountIncreases(t *testing.T) {
	actual := &domain.Transaction{OriginId: strPtr("o1"), Type: "Income", Amount: 100}
	updated := &domain.Transaction{OriginId: strPtr("o1"), Type: "Income", Amount: 150}

	oRepo := newMockOriginRepo(map[string]*domain.Origin{
		"o1": {ID: "o1", Total: 500},
	})
	tRepo := &mockTransactionRepo{
		getByIdFunc: func(ctx context.Context, id string) (*domain.Transaction, error) { return actual, nil },
		updateFunc: func(ctx context.Context, id string, tx *domain.Transaction) (*domain.Transaction, error) {
			return tx, nil
		},
	}
	ts := newTransactionService(tRepo, oRepo)

	if _, err := ts.UpdateTransaction(context.Background(), "t1", updated); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// only the +50 delta should be applied => 500 + 50 = 550
	if got := oRepo.origins["o1"].Total; got != 550 {
		t.Errorf("expected total 550, got %v", got)
	}
}

func TestUpdateTransaction_SameOrigin_AmountDecreases(t *testing.T) {
	actual := &domain.Transaction{OriginId: strPtr("o1"), Type: "Income", Amount: 150}
	updated := &domain.Transaction{OriginId: strPtr("o1"), Type: "Income", Amount: 100}

	oRepo := newMockOriginRepo(map[string]*domain.Origin{
		"o1": {ID: "o1", Total: 500},
	})
	tRepo := &mockTransactionRepo{
		getByIdFunc: func(ctx context.Context, id string) (*domain.Transaction, error) { return actual, nil },
		updateFunc: func(ctx context.Context, id string, tx *domain.Transaction) (*domain.Transaction, error) {
			return tx, nil
		},
	}
	ts := newTransactionService(tRepo, oRepo)

	if _, err := ts.UpdateTransaction(context.Background(), "t1", updated); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// only the -50 delta should be applied => 500 - 50 = 450
	if got := oRepo.origins["o1"].Total; got != 450 {
		t.Errorf("expected total 450, got %v", got)
	}
}

func TestUpdateTransaction_SameOrigin_NoChange_SkipsUpdate(t *testing.T) {
	actual := &domain.Transaction{OriginId: strPtr("o1"), Type: "Income", Amount: 100}
	updated := &domain.Transaction{OriginId: strPtr("o1"), Type: "Income", Amount: 100}

	// GetOriginById would return ErrDataNotFound if called; origins map is empty
	// on purpose so the test fails loudly if reconciliation wrongly touches the origin.
	oRepo := newMockOriginRepo(map[string]*domain.Origin{})
	tRepo := &mockTransactionRepo{
		getByIdFunc: func(ctx context.Context, id string) (*domain.Transaction, error) { return actual, nil },
		updateFunc: func(ctx context.Context, id string, tx *domain.Transaction) (*domain.Transaction, error) {
			return tx, nil
		},
	}
	ts := newTransactionService(tRepo, oRepo)

	if _, err := ts.UpdateTransaction(context.Background(), "t1", updated); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdateTransaction_OriginChanges(t *testing.T) {
	actual := &domain.Transaction{OriginId: strPtr("o1"), Type: "Income", Amount: 100}
	updated := &domain.Transaction{OriginId: strPtr("o2"), Type: "Output", Amount: 40}

	oRepo := newMockOriginRepo(map[string]*domain.Origin{
		"o1": {ID: "o1", Total: 300},
		"o2": {ID: "o2", Total: 500},
	})
	tRepo := &mockTransactionRepo{
		getByIdFunc: func(ctx context.Context, id string) (*domain.Transaction, error) { return actual, nil },
		updateFunc: func(ctx context.Context, id string, tx *domain.Transaction) (*domain.Transaction, error) {
			return tx, nil
		},
	}
	ts := newTransactionService(tRepo, oRepo)

	if _, err := ts.UpdateTransaction(context.Background(), "t1", updated); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// o1 loses the reverted +100 income => 300 - 100 = 200
	if got := oRepo.origins["o1"].Total; got != 200 {
		t.Errorf("expected o1 total 200, got %v", got)
	}
	// o2 gets the new -40 output applied => 500 - 40 = 460
	if got := oRepo.origins["o2"].Total; got != 460 {
		t.Errorf("expected o2 total 460, got %v", got)
	}
}

// A stored transaction without origin (OriginId == nil) used to crash
// reconcileOriginBalance with a nil dereference; now the new origin just gets
// the full effect of the updated transaction.
func TestUpdateTransaction_NilActualOriginId(t *testing.T) {
	actual := &domain.Transaction{OriginId: nil, Type: "Income", Amount: 100}
	updated := &domain.Transaction{OriginId: strPtr("o1"), Type: "Income", Amount: 100}

	oRepo := newMockOriginRepo(map[string]*domain.Origin{
		"o1": {ID: "o1", Total: 0},
	})
	tRepo := &mockTransactionRepo{
		getByIdFunc: func(ctx context.Context, id string) (*domain.Transaction, error) { return actual, nil },
		updateFunc: func(ctx context.Context, id string, tx *domain.Transaction) (*domain.Transaction, error) {
			return tx, nil
		},
	}
	ts := newTransactionService(tRepo, oRepo)

	if _, err := ts.UpdateTransaction(context.Background(), "t1", updated); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := oRepo.origins["o1"].Total; got != 100 {
		t.Errorf("expected o1 total 100, got %v", got)
	}
}

// --- Exchange ---

func TestDeleteTransaction_Exchange_RevertsBothOrigins(t *testing.T) {
	stored := &domain.Transaction{OriginId: strPtr("o1"), DestinationId: strPtr("o2"), Type: "Exchange", Amount: 40}

	oRepo := newMockOriginRepo(map[string]*domain.Origin{
		"o1": {ID: "o1", Total: 60},
		"o2": {ID: "o2", Total: 140},
	})
	tRepo := &mockTransactionRepo{
		getByIdFunc: func(ctx context.Context, id string) (*domain.Transaction, error) { return stored, nil },
	}
	ts := newTransactionService(tRepo, oRepo)

	if err := ts.DeleteTransaction(context.Background(), "t1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := oRepo.origins["o1"].Total; got != 100 {
		t.Errorf("expected o1 total 100, got %v", got)
	}
	if got := oRepo.origins["o2"].Total; got != 100 {
		t.Errorf("expected o2 total 100, got %v", got)
	}
}

// Legacy Debt transactions (no debt_id) never moved the origin, so deleting
// them must not move it either (it used to subtract the amount).
func TestDeleteTransaction_LegacyDebt_NoEffect(t *testing.T) {
	stored := &domain.Transaction{OriginId: strPtr("o1"), Type: "Debt", Subject: "Presté dinero", Amount: 50}

	oRepo := newMockOriginRepo(map[string]*domain.Origin{
		"o1": {ID: "o1", Total: 100},
	})
	tRepo := &mockTransactionRepo{
		getByIdFunc: func(ctx context.Context, id string) (*domain.Transaction, error) { return stored, nil },
	}
	ts := newTransactionService(tRepo, oRepo)

	if err := ts.DeleteTransaction(context.Background(), "t1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := oRepo.origins["o1"].Total; got != 100 {
		t.Errorf("expected o1 total 100, got %v", got)
	}
}