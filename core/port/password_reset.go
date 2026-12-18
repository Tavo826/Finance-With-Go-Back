package port

import (
	"context"
	"personal-finance/core/domain"
	"time"
)

type PasswordResetRepository interface {
	GetUserByEmail(ctx context.Context, email string) (*domain.User, error)
	// SavePasswordReset stores the reset, replacing any previous one, unless the user
	// already requested one after notAfter. It reports whether it was stored.
	SavePasswordReset(ctx context.Context, userId string, reset *domain.PasswordReset, notAfter time.Time) (bool, error)
	DeletePasswordReset(ctx context.Context, userId string) error
	// ResetPassword sets the password of the user that owns the token hash and consumes
	// the token, atomically. It returns ErrInvalidResetToken if it is unknown or expired at now.
	ResetPassword(ctx context.Context, tokenHash string, hashedPassword string, now time.Time) error
}

type PasswordResetService interface {
	// RequestReset emails a reset link. It succeeds without sending anything if the
	// email has no account or a link was just sent.
	RequestReset(ctx context.Context, email string) error
	ResetPassword(ctx context.Context, token string, hashedPassword string) error
}

type MailPasswordResetAdapter interface {
	SendPasswordReset(data domain.PasswordResetMail) error
}
