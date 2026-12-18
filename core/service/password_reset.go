package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"personal-finance/core/domain"
	"personal-finance/core/port"
	"strings"
	"time"
)

type PasswordResetService struct {
	repo        port.PasswordResetRepository
	mail        port.MailPasswordResetAdapter
	frontendURL string
}

func NewPasswordResetService(repo port.PasswordResetRepository, mail port.MailPasswordResetAdapter, frontendURL string) *PasswordResetService {
	return &PasswordResetService{
		repo:        repo,
		mail:        mail,
		frontendURL: strings.TrimRight(frontendURL, "/"),
	}
}

func (ps *PasswordResetService) RequestReset(ctx context.Context, email string) error {

	user, err := ps.repo.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrDataNotFound) {
			return nil
		}
		return domain.ErrInternal
	}

	token, err := newResetToken()
	if err != nil {
		return domain.ErrInternal
	}

	now := time.Now()
	reset := &domain.PasswordReset{
		TokenHash:   hashResetToken(token),
		RequestedAt: now,
		ExpiresAt:   now.Add(domain.PasswordResetDuration),
	}

	saved, err := ps.repo.SavePasswordReset(ctx, user.ID, reset, now.Add(-domain.PasswordResetCooldown))
	if err != nil {
		return domain.ErrInternal
	}
	if !saved {
		return nil
	}

	err = ps.mail.SendPasswordReset(domain.PasswordResetMail{
		Username:  user.Username,
		UserEmail: user.Email,
		Link:      ps.frontendURL + "/ResetPassword?token=" + token,
		Minutes:   int(domain.PasswordResetDuration.Minutes()),
	})
	if err != nil {
		slog.Error("error sending password reset email", "userId", user.ID, "error", err)
		// without this the cooldown would silently swallow an immediate retry
		if err := ps.repo.DeletePasswordReset(ctx, user.ID); err != nil {
			slog.Error("error deleting unsent password reset", "userId", user.ID, "error", err)
		}
		return domain.ErrInternal
	}

	return nil
}

func (ps *PasswordResetService) ResetPassword(ctx context.Context, token string, hashedPassword string) error {

	err := ps.repo.ResetPassword(ctx, hashResetToken(token), hashedPassword, time.Now())
	if err != nil {
		if errors.Is(err, domain.ErrInvalidResetToken) {
			return domain.ErrInvalidResetToken
		}
		return domain.ErrInternal
	}

	return nil
}

// newResetToken returns 256 random bits, safe to use in a URL.
func newResetToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

// hashResetToken uses a plain SHA-256: the token is random, so it needs no salt or slow hash.
func hashResetToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
