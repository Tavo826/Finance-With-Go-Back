package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"personal-finance/core/domain"
)

// mockPasswordResetRepo keeps one user and its pending reset, with the same rules as the Mongo queries.
type mockPasswordResetRepo struct {
	user   *domain.User
	getErr error
	reset  *domain.PasswordReset
}

func (m *mockPasswordResetRepo) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	if m.user == nil || m.user.Email != email {
		return nil, domain.ErrDataNotFound
	}
	return m.user, nil
}

func (m *mockPasswordResetRepo) SavePasswordReset(ctx context.Context, userId string, reset *domain.PasswordReset, notAfter time.Time) (bool, error) {
	if m.reset != nil && m.reset.RequestedAt.After(notAfter) {
		return false, nil
	}
	m.reset = reset
	return true, nil
}

func (m *mockPasswordResetRepo) DeletePasswordReset(ctx context.Context, userId string) error {
	m.reset = nil
	return nil
}

func (m *mockPasswordResetRepo) ResetPassword(ctx context.Context, tokenHash string, hashedPassword string, now time.Time) error {
	if m.reset == nil || m.reset.TokenHash != tokenHash || !m.reset.ExpiresAt.After(now) {
		return domain.ErrInvalidResetToken
	}
	m.user.Password = hashedPassword
	m.reset = nil
	return nil
}

type mockPasswordResetMail struct {
	err  error
	sent []domain.PasswordResetMail
}

func (m *mockPasswordResetMail) SendPasswordReset(data domain.PasswordResetMail) error {
	if m.err != nil {
		return m.err
	}
	m.sent = append(m.sent, data)
	return nil
}

func newPasswordResetFixture() (*mockPasswordResetRepo, *mockPasswordResetMail, *PasswordResetService) {
	repo := &mockPasswordResetRepo{user: &domain.User{ID: "u1", Username: "ana", Email: "ana@example.com", Password: "old"}}
	mail := &mockPasswordResetMail{}
	return repo, mail, NewPasswordResetService(repo, mail, "https://front.test/app/")
}

func tokenFromLink(t *testing.T, link string) string {
	t.Helper()
	token, ok := strings.CutPrefix(link, "https://front.test/app/ResetPassword?token=")
	if !ok || token == "" {
		t.Fatalf("unexpected link %q", link)
	}
	return token
}

func TestPasswordReset_LinkChangesPasswordOnlyOnce(t *testing.T) {
	repo, mail, ps := newPasswordResetFixture()
	ctx := context.Background()

	if err := ps.RequestReset(ctx, "ana@example.com"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(mail.sent) != 1 || mail.sent[0].UserEmail != "ana@example.com" {
		t.Fatalf("expected one email to the user, got %v", mail.sent)
	}

	token := tokenFromLink(t, mail.sent[0].Link)
	if repo.reset.TokenHash == token {
		t.Error("the token must not be stored in plain text")
	}

	if err := ps.ResetPassword(ctx, token, "new"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.user.Password != "new" {
		t.Errorf("expected the password to change, got %q", repo.user.Password)
	}

	if err := ps.ResetPassword(ctx, token, "other"); err != domain.ErrInvalidResetToken {
		t.Errorf("expected a used token to be rejected, got %v", err)
	}
	if repo.user.Password != "new" {
		t.Errorf("a used token changed the password to %q", repo.user.Password)
	}
}

func TestPasswordReset_ExpiredOrUnknownToken(t *testing.T) {
	repo, mail, ps := newPasswordResetFixture()
	ctx := context.Background()

	if err := ps.RequestReset(ctx, "ana@example.com"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := ps.ResetPassword(ctx, "unknown", "new"); err != domain.ErrInvalidResetToken {
		t.Errorf("expected ErrInvalidResetToken for an unknown token, got %v", err)
	}

	repo.reset.ExpiresAt = time.Now().Add(-time.Second)
	if err := ps.ResetPassword(ctx, tokenFromLink(t, mail.sent[0].Link), "new"); err != domain.ErrInvalidResetToken {
		t.Errorf("expected ErrInvalidResetToken for an expired token, got %v", err)
	}
	if repo.user.Password != "old" {
		t.Errorf("expected the password to stay the same, got %q", repo.user.Password)
	}
}

func TestRequestReset_UnknownEmail_SucceedsWithoutSending(t *testing.T) {
	_, mail, ps := newPasswordResetFixture()

	if err := ps.RequestReset(context.Background(), "nobody@example.com"); err != nil {
		t.Fatalf("an unknown email must not be revealed, got %v", err)
	}
	if len(mail.sent) != 0 {
		t.Errorf("expected no email, got %v", mail.sent)
	}
}

func TestRequestReset_DatabaseError(t *testing.T) {
	repo, _, ps := newPasswordResetFixture()
	repo.getErr = errors.New("connection lost")

	if err := ps.RequestReset(context.Background(), "ana@example.com"); err != domain.ErrInternal {
		t.Errorf("expected ErrInternal, got %v", err)
	}
}

func TestRequestReset_Cooldown(t *testing.T) {
	repo, mail, ps := newPasswordResetFixture()
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		if err := ps.RequestReset(ctx, "ana@example.com"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if len(mail.sent) != 1 {
		t.Fatalf("expected one email within the cooldown, got %d", len(mail.sent))
	}

	repo.reset.RequestedAt = time.Now().Add(-2 * domain.PasswordResetCooldown)
	if err := ps.RequestReset(ctx, "ana@example.com"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(mail.sent) != 2 {
		t.Fatalf("expected a second email after the cooldown, got %d", len(mail.sent))
	}
	if err := ps.ResetPassword(ctx, tokenFromLink(t, mail.sent[0].Link), "new"); err != domain.ErrInvalidResetToken {
		t.Errorf("expected the newer link to replace the older one, got %v", err)
	}
}

func TestRequestReset_MailFails_CanRetryImmediately(t *testing.T) {
	_, mail, ps := newPasswordResetFixture()
	ctx := context.Background()

	mail.err = errors.New("smtp unavailable")
	if err := ps.RequestReset(ctx, "ana@example.com"); err != domain.ErrInternal {
		t.Fatalf("expected ErrInternal, got %v", err)
	}

	mail.err = nil
	if err := ps.RequestReset(ctx, "ana@example.com"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(mail.sent) != 1 {
		t.Errorf("expected the retry to send the email, got %d", len(mail.sent))
	}
}
