package service

import (
	"context"
	"testing"

	"personal-finance/core/domain"
)

// --- mock ---

type mockFixedExpenseRepo struct {
	expenses      map[string]*domain.FixedExpense
	nextId        int
	deletedByUser []string
}

func newMockFixedExpenseRepo(expenses map[string]*domain.FixedExpense) *mockFixedExpenseRepo {
	if expenses == nil {
		expenses = map[string]*domain.FixedExpense{}
	}
	return &mockFixedExpenseRepo{expenses: expenses}
}

func (m *mockFixedExpenseRepo) GetFixedExpensesByUserId(ctx context.Context, userId string) ([]domain.FixedExpense, error) {
	var result []domain.FixedExpense
	for _, e := range m.expenses {
		if e.UserId == userId {
			result = append(result, *e)
		}
	}
	return result, nil
}

func (m *mockFixedExpenseRepo) GetFixedExpenseById(ctx context.Context, id string) (*domain.FixedExpense, error) {
	e, ok := m.expenses[id]
	if !ok {
		return nil, domain.ErrDataNotFound
	}
	copy := *e
	return &copy, nil
}

func (m *mockFixedExpenseRepo) CreateFixedExpense(ctx context.Context, expense *domain.FixedExpense) (*domain.FixedExpense, error) {
	m.nextId++
	expense.ID = "f" + string(rune('0'+m.nextId))
	copy := *expense
	m.expenses[expense.ID] = &copy
	return expense, nil
}

func (m *mockFixedExpenseRepo) UpdateFixedExpense(ctx context.Context, id string, expense *domain.FixedExpense) (*domain.FixedExpense, error) {
	e, ok := m.expenses[id]
	if !ok {
		return nil, domain.ErrDataNotFound
	}
	e.Name, e.Amount, e.DueDay, e.Description = expense.Name, expense.Amount, expense.DueDay, expense.Description
	return expense, nil
}

func (m *mockFixedExpenseRepo) SetPaid(ctx context.Context, id string, paid bool) error {
	e, ok := m.expenses[id]
	if !ok {
		return domain.ErrDataNotFound
	}
	e.Paid = paid
	return nil
}

func (m *mockFixedExpenseRepo) ResetPaid(ctx context.Context, userId string) error {
	for _, e := range m.expenses {
		if e.UserId == userId {
			e.Paid = false
		}
	}
	return nil
}

func (m *mockFixedExpenseRepo) DeleteFixedExpense(ctx context.Context, id string) error {
	if _, ok := m.expenses[id]; !ok {
		return domain.ErrDataNotFound
	}
	delete(m.expenses, id)
	return nil
}

func (m *mockFixedExpenseRepo) DeleteFixedExpensesByUserId(ctx context.Context, userId string) error {
	m.deletedByUser = append(m.deletedByUser, userId)
	return nil
}

func newFixedExpenseFixture() (*mockFixedExpenseRepo, *FixedExpenseService) {
	repo := newMockFixedExpenseRepo(map[string]*domain.FixedExpense{
		"f1": {ID: "f1", UserId: "u1", Name: "Arriendo", Amount: 1000, DueDay: 5, Paid: true},
		"f2": {ID: "f2", UserId: "u1", Name: "Internet", Amount: 80, DueDay: 10},
		"f3": {ID: "f3", UserId: "u2", Name: "Gimnasio", Amount: 50, Paid: true},
	})
	return repo, NewFixedExpenseService(repo)
}

// --- tests ---

func TestCreateFixedExpense_StartsUnpaid(t *testing.T) {
	_, fs := newFixedExpenseFixture()

	created, err := fs.CreateFixedExpense(context.Background(), &domain.FixedExpense{UserId: "u1", Name: "Internet", Amount: 99.999, DueDay: 10})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if created.Amount != 100 {
		t.Errorf("expected the amount rounded to 100, got %v", created.Amount)
	}
	if created.Paid {
		t.Errorf("a new fixed expense should start unpaid")
	}
}

func TestCreateFixedExpense_Validation(t *testing.T) {
	_, fs := newFixedExpenseFixture()
	ctx := context.Background()

	if _, err := fs.CreateFixedExpense(ctx, &domain.FixedExpense{UserId: "u1", Name: "x", Amount: 0}); err != domain.ErrInvalidAmount {
		t.Errorf("expected ErrInvalidAmount, got %v", err)
	}
	if _, err := fs.CreateFixedExpense(ctx, &domain.FixedExpense{UserId: "u1", Name: "x", Amount: 10, DueDay: 32}); err != domain.ErrInvalidDueDay {
		t.Errorf("expected ErrInvalidDueDay, got %v", err)
	}
}

func TestSetPaid_ChecksAndUnchecks(t *testing.T) {
	repo, fs := newFixedExpenseFixture()
	ctx := context.Background()

	expense, err := fs.SetPaid(ctx, "u1", "f2", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !expense.Paid || !repo.expenses["f2"].Paid {
		t.Errorf("expected f2 paid")
	}

	expense, err = fs.SetPaid(ctx, "u1", "f2", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if expense.Paid || repo.expenses["f2"].Paid {
		t.Errorf("expected f2 unpaid")
	}
}

func TestResetPaid_OnlyUnchecksTheUserExpenses(t *testing.T) {
	repo, fs := newFixedExpenseFixture()

	if err := fs.ResetPaid(context.Background(), "u1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.expenses["f1"].Paid || repo.expenses["f2"].Paid {
		t.Errorf("expected all the u1 expenses unpaid")
	}
	if !repo.expenses["f3"].Paid {
		t.Errorf("the expenses of other users must not change")
	}
}

func TestFixedExpense_OtherUserIsForbidden(t *testing.T) {
	repo, fs := newFixedExpenseFixture()
	ctx := context.Background()

	if _, err := fs.GetFixedExpenseById(ctx, "u2", "f1"); err != domain.ErrForbidden {
		t.Errorf("get: expected ErrForbidden, got %v", err)
	}
	if _, err := fs.SetPaid(ctx, "u2", "f1", true); err != domain.ErrForbidden {
		t.Errorf("set paid: expected ErrForbidden, got %v", err)
	}
	if _, err := fs.UpdateFixedExpense(ctx, "u2", "f1", &domain.FixedExpense{Name: "x", Amount: 1}); err != domain.ErrForbidden {
		t.Errorf("update: expected ErrForbidden, got %v", err)
	}
	if err := fs.DeleteFixedExpense(ctx, "u2", "f1"); err != domain.ErrForbidden {
		t.Errorf("delete: expected ErrForbidden, got %v", err)
	}
	if _, ok := repo.expenses["f1"]; !ok {
		t.Errorf("the expense should not be deleted")
	}
}

func TestUpdateFixedExpense_KeepsPaidState(t *testing.T) {
	repo, fs := newFixedExpenseFixture()

	_, err := fs.UpdateFixedExpense(context.Background(), "u1", "f1", &domain.FixedExpense{Name: "Arriendo casa", Amount: 1200, DueDay: 1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	e := repo.expenses["f1"]
	if e.Name != "Arriendo casa" || e.Amount != 1200 || e.DueDay != 1 {
		t.Errorf("fields not updated: %+v", e)
	}
	if !e.Paid {
		t.Errorf("the paid state should be kept")
	}
}
