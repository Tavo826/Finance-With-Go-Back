package service

import (
	"context"
	"errors"
	"mime/multipart"
	"testing"

	"personal-finance/core/domain"
)

// mockAuthRepo only implements what DeleteUser needs; the other methods are unused here.
type mockAuthRepo struct {
	user      *domain.User // returned by GetUserById; nil means not found
	deleteErr error
	deleted   []string
}

func (m *mockAuthRepo) GetUserById(ctx context.Context, id string) (*domain.User, error) {
	if m.user == nil {
		return nil, domain.ErrDataNotFound
	}
	copy := *m.user
	return &copy, nil
}

func (m *mockAuthRepo) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	return nil, nil
}

func (m *mockAuthRepo) CreateUser(ctx context.Context, user *domain.User) (*domain.User, error) {
	return user, nil
}

func (m *mockAuthRepo) UpdateUser(ctx context.Context, id string, user *domain.User) (*domain.User, error) {
	return user, nil
}

func (m *mockAuthRepo) DeleteUser(ctx context.Context, id string) error {
	if m.deleteErr != nil {
		return m.deleteErr
	}
	m.deleted = append(m.deleted, id)
	return nil
}

type mockImageAdapter struct {
	deleteErr error
	deleted   []string
}

func (m *mockImageAdapter) UploadImageFromFile(ctx context.Context, file multipart.File, userId string) (*domain.Image, error) {
	return nil, nil
}

func (m *mockImageAdapter) DeleteImage(ctx context.Context, publicId string) error {
	m.deleted = append(m.deleted, publicId)
	return m.deleteErr
}

// recordingTxManager runs fn directly and remembers how many times it was used.
type recordingTxManager struct {
	calls int
}

func (r *recordingTxManager) WithTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	r.calls++
	return fn(ctx)
}

type authFixture struct {
	aRepo *mockAuthRepo
	tRepo *mockTransactionRepo
	oRepo *mockOriginRepo
	dRepo *mockDebtRepo
	fRepo *mockFixedExpenseRepo
	image *mockImageAdapter
	tm    *recordingTxManager
	as    *AuthService
}

func newAuthFixture(user *domain.User) *authFixture {
	f := &authFixture{
		aRepo: &mockAuthRepo{user: user},
		tRepo: &mockTransactionRepo{},
		oRepo: newMockOriginRepo(nil),
		dRepo: newMockDebtRepo(nil),
		fRepo: newMockFixedExpenseRepo(nil),
		image: &mockImageAdapter{},
		tm:    &recordingTxManager{},
	}
	f.as = NewAuthService(f.aRepo, f.tRepo, f.oRepo, f.dRepo, f.fRepo, f.image, f.tm)
	return f
}

func TestDeleteUser_DeletesTransactionsDebtsFixedExpensesAndOrigins(t *testing.T) {
	f := newAuthFixture(&domain.User{ID: "u1"})

	if err := f.as.DeleteUser(context.Background(), "u1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if f.tm.calls != 1 {
		t.Errorf("expected everything to run in one transaction, got %d calls", f.tm.calls)
	}
	for name, deleted := range map[string][]string{
		"user":          f.aRepo.deleted,
		"transactions":  f.tRepo.deletedByUser,
		"debts":         f.dRepo.deletedByUser,
		"fixedExpenses": f.fRepo.deletedByUser,
		"origins":       f.oRepo.deletedByUser,
	} {
		if len(deleted) != 1 || deleted[0] != "u1" {
			t.Errorf("expected %s of u1 to be deleted, got %v", name, deleted)
		}
	}
}

func TestDeleteUser_DeletesProfileImage(t *testing.T) {
	f := newAuthFixture(&domain.User{ID: "u1", PublicIdImage: "profile_images/user_u1"})

	if err := f.as.DeleteUser(context.Background(), "u1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(f.image.deleted) != 1 || f.image.deleted[0] != "profile_images/user_u1" {
		t.Errorf("expected the profile image to be deleted, got %v", f.image.deleted)
	}
}

func TestDeleteUser_WithoutProfileImage_DoesNotCallStorage(t *testing.T) {
	f := newAuthFixture(&domain.User{ID: "u1"})

	if err := f.as.DeleteUser(context.Background(), "u1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(f.image.deleted) != 0 {
		t.Errorf("expected no image deletion, got %v", f.image.deleted)
	}
}

// The database commit cannot be undone, so a storage failure must not fail the request.
func TestDeleteUser_ImageDeletionFails_StillSucceeds(t *testing.T) {
	f := newAuthFixture(&domain.User{ID: "u1", PublicIdImage: "profile_images/user_u1"})
	f.image.deleteErr = errors.New("cloudinary unavailable")

	if err := f.as.DeleteUser(context.Background(), "u1"); err != nil {
		t.Fatalf("expected success even if the image deletion fails, got %v", err)
	}

	if len(f.aRepo.deleted) != 1 {
		t.Errorf("expected the user to be deleted")
	}
}

func TestDeleteUser_UserNotFound_DeletesNothing(t *testing.T) {
	f := newAuthFixture(nil)

	if err := f.as.DeleteUser(context.Background(), "missing"); err != domain.ErrDataNotFound {
		t.Fatalf("expected ErrDataNotFound, got %v", err)
	}

	if f.tm.calls != 0 || len(f.image.deleted) != 0 {
		t.Errorf("expected nothing to be deleted, got %d transactions and images %v", f.tm.calls, f.image.deleted)
	}
}

// If the database part fails, the image must be kept: the account still exists.
func TestDeleteUser_DatabaseError_KeepsImage(t *testing.T) {
	f := newAuthFixture(&domain.User{ID: "u1", PublicIdImage: "profile_images/user_u1"})
	f.aRepo.deleteErr = errors.New("connection lost")

	if err := f.as.DeleteUser(context.Background(), "u1"); err != domain.ErrInternal {
		t.Fatalf("expected ErrInternal, got %v", err)
	}

	if len(f.image.deleted) != 0 {
		t.Errorf("expected the image to be kept, got %v", f.image.deleted)
	}
}
