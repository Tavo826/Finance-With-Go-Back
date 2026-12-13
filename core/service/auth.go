package service

import (
	"context"
	"errors"
	"log/slog"
	"mime/multipart"
	"personal-finance/core/domain"
	"personal-finance/core/port"
)

type AuthService struct {
	authRepo        port.AuthRepository
	transactionRepo port.TransactionRepository
	originRepo      port.OriginRepository
	debtRepo        port.DebtRepository
	fixedRepo       port.FixedExpenseRepository
	adapter         port.ImageAdapter
	txManager       port.TransactionManager
}

func NewAuthService(
	authRepo port.AuthRepository,
	transactionRepo port.TransactionRepository,
	originRepo port.OriginRepository,
	debtRepo port.DebtRepository,
	fixedRepo port.FixedExpenseRepository,
	adapter port.ImageAdapter,
	txManager port.TransactionManager,
) *AuthService {
	return &AuthService{
		authRepo:        authRepo,
		transactionRepo: transactionRepo,
		originRepo:      originRepo,
		debtRepo:        debtRepo,
		fixedRepo:       fixedRepo,
		adapter:         adapter,
		txManager:       txManager,
	}
}

func (as *AuthService) GetUserById(ctx context.Context, id string) (*domain.User, error) {

	user, err := as.authRepo.GetUserById(ctx, id)
	if err != nil {
		if err == domain.ErrDataNotFound {
			return nil, err
		}
		if errors.Is(err, domain.ErrDataNotFound) {
			return nil, domain.ErrDataNotFound
		}
		return nil, domain.ErrInternal
	}

	return user, nil
}

func (as *AuthService) CreateUser(ctx context.Context, user *domain.User) (*domain.User, error) {

	user, err := as.authRepo.CreateUser(ctx, user)
	if err != nil {
		if err == domain.ErrConflictingData {
			return nil, err
		}
		return nil, domain.ErrInternal
	}

	return user, nil
}

func (as *AuthService) UpdateUser(ctx context.Context, id string, user *domain.User) (*domain.User, error) {

	_, err := as.authRepo.UpdateUser(ctx, id, user)
	if err != nil {
		if err == domain.ErrConflictingData {
			return nil, err
		}
		if err == domain.ErrDataNotFound {
			return nil, domain.ErrDataNotFound
		}
		return nil, domain.ErrInternal
	}

	return user, nil
}

func (as *AuthService) UpdateUserProfileImage(ctx context.Context, file multipart.File, userId string) (*domain.Image, error) {

	uploadedImage, err := as.adapter.UploadImageFromFile(ctx, file, userId)
	if err != nil {
		return nil, err
	}

	return uploadedImage, nil
}

func (as *AuthService) DeleteUserProfileImage(ctx context.Context, publicId string) error {

	return as.adapter.DeleteImage(ctx, publicId)
}

func (as *AuthService) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {

	user, err := as.authRepo.GetUserByEmail(ctx, email)
	if err != nil {
		if err == domain.ErrDataNotFound {
			return nil, err
		}
		return nil, domain.ErrInternal
	}

	return user, nil
}

func (as *AuthService) VerifyUserEmail(ctx context.Context, email string) (bool, error) {

	_, err := as.authRepo.GetUserByEmail(ctx, email)

	if err != nil {
		if err == domain.ErrDataNotFound {
			return false, nil
		}
		if errors.Is(err, domain.ErrDataNotFound) {
			return false, nil
		}
		return true, domain.ErrInternal
	}

	return true, nil
}

// DeleteUser deletes the user and everything that belongs to it (transactions,
// debts, fixed expenses and origins) in a single atomic unit: either all of it is deleted or nothing is.
// After the database commit it deletes the profile image from the image storage;
// that cannot be rolled back with the database, so a failure there is only logged
// (the account is already gone and the request succeeds).
func (as *AuthService) DeleteUser(ctx context.Context, id string) error {

	user, err := as.GetUserById(ctx, id)
	if err != nil {
		return err
	}

	err = as.txManager.WithTransaction(ctx, func(txCtx context.Context) error {

		if err := as.authRepo.DeleteUser(txCtx, id); err != nil {
			if err == domain.ErrDataNotFound {
				return err
			}
			return domain.ErrInternal
		}

		if err := as.transactionRepo.DeleteTransactionsByUserId(txCtx, id); err != nil {
			return domain.ErrInternal
		}

		if err := as.debtRepo.DeleteDebtsByUserId(txCtx, id); err != nil {
			return domain.ErrInternal
		}

		if err := as.fixedRepo.DeleteFixedExpensesByUserId(txCtx, id); err != nil {
			return domain.ErrInternal
		}

		if err := as.originRepo.DeleteOriginsByUserId(txCtx, id); err != nil {
			return domain.ErrInternal
		}

		return nil
	})
	if err != nil {
		return err
	}

	if user.PublicIdImage != "" {
		if err := as.adapter.DeleteImage(ctx, user.PublicIdImage); err != nil {
			slog.Error("error deleting profile image of deleted user", "userId", id, "publicId", user.PublicIdImage, "error", err)
		}
	}

	return nil
}
