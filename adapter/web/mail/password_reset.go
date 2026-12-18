package mail

import (
	"html/template"
	"personal-finance/adapter/config"
	"personal-finance/core/domain"
)

type MailPasswordResetAdapter struct {
	config *config.Mail
}

func NewMailPasswordResetAdapter(config *config.Mail) *MailPasswordResetAdapter {
	return &MailPasswordResetAdapter{
		config,
	}
}

var passwordResetTemplate = template.Must(template.New("passwordReset").Parse(`<p>Hi {{.Username}},</p>

<p>We received a request to reset the password of your Personal Finance account.</p>

<p><a href="{{.Link}}" target="_blank" style="display: inline-block; padding: 12px 20px; background-color: #198754; color: #ffffff; text-decoration: none; border-radius: 3px; font-family: Arial, sans-serif;">Reset password</a></p>

<p>If the button does not work, copy this link into your browser:<br>{{.Link}}</p>

<p>The link expires in {{.Minutes}} minutes and can only be used once.</p>

<p>If you did not request this, you can ignore this email: your password will not change.</p>`))

func (pa *MailPasswordResetAdapter) SendPasswordReset(data domain.PasswordResetMail) error {
	return sendHTML(pa.config, data.Username, data.UserEmail, "Reset your Personal Finance password", passwordResetTemplate, data)
}
