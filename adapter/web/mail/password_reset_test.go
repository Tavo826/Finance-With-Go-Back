package mail

import (
	"strings"
	"testing"

	"personal-finance/core/domain"
)

func TestPasswordResetTemplate(t *testing.T) {
	link := "https://front.test/app/ResetPassword?token=a-b_c"

	var body strings.Builder
	err := passwordResetTemplate.Execute(&body, domain.PasswordResetMail{Username: "<b>ana</b>", Link: link, Minutes: 30})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(body.String(), `href="`+link+`"`) {
		t.Errorf("expected the link to be intact in:\n%s", body.String())
	}
	if strings.Contains(body.String(), "<b>ana</b>") {
		t.Error("expected the username to be escaped")
	}
}
