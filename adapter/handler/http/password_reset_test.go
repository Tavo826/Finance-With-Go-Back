package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"personal-finance/adapter/config"
	"personal-finance/core/domain"

	"golang.org/x/crypto/bcrypt"
)

type mockPasswordResetService struct {
	err            error
	email          string
	token          string
	hashedPassword string
}

func (m *mockPasswordResetService) RequestReset(ctx context.Context, email string) error {
	m.email = email
	return m.err
}

func (m *mockPasswordResetService) ResetPassword(ctx context.Context, token string, hashedPassword string) error {
	m.token, m.hashedPassword = token, hashedPassword
	return m.err
}

// post calls the real router without a token: both routes must be public.
func post(t *testing.T, service *mockPasswordResetService, path string, body string) int {
	t.Helper()

	cfg := &config.Container{
		App:   &config.App{AllowedOrigins: "http://localhost:4200"},
		Token: &config.Token{JwtSecret: "secret"},
	}
	router, err := NewRouter(cfg, TransactionHandler{}, AuthHandler{}, OriginHandler{}, ReportHandler{}, DebtHandler{}, FixedExpenseHandler{}, *NewPasswordResetHandler(service))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/v1/users/"+path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	return recorder.Code
}

func TestForgotPassword(t *testing.T) {
	service := &mockPasswordResetService{}
	if code := post(t, service, "forgot-password", `{"email":"ana@example.com"}`); code != http.StatusOK {
		t.Errorf("expected 200, got %d", code)
	}
	if service.email != "ana@example.com" {
		t.Errorf("unexpected email %q", service.email)
	}

	if code := post(t, service, "forgot-password", `{"email":"nope"}`); code != http.StatusBadRequest {
		t.Errorf("expected 400 for an invalid email, got %d", code)
	}
}

func TestResetPassword(t *testing.T) {
	service := &mockPasswordResetService{}
	if code := post(t, service, "reset-password", `{"token":"abc","password":"secret1"}`); code != http.StatusOK {
		t.Errorf("expected 200, got %d", code)
	}
	if service.token != "abc" {
		t.Errorf("unexpected token %q", service.token)
	}
	// Login compares with bcrypt
	if err := bcrypt.CompareHashAndPassword([]byte(service.hashedPassword), []byte("secret1")); err != nil {
		t.Errorf("the new password would not log in: %v", err)
	}
}

func TestResetPassword_Rejected(t *testing.T) {
	for name, body := range map[string]string{
		"short password": `{"token":"abc","password":"12345"}`,
		"long password":  `{"token":"abc","password":"` + strings.Repeat("a", 73) + `"}`,
		"missing token":  `{"password":"secret1"}`,
	} {
		service := &mockPasswordResetService{}
		if code := post(t, service, "reset-password", body); code != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d", name, code)
		}
		if service.hashedPassword != "" {
			t.Errorf("%s: the service must not be called", name)
		}
	}

	service := &mockPasswordResetService{err: domain.ErrInvalidResetToken}
	if code := post(t, service, "reset-password", `{"token":"abc","password":"secret1"}`); code != http.StatusBadRequest {
		t.Errorf("expected 400 for an invalid token, got %d", code)
	}
}
