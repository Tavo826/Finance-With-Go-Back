package mail

import (
	"crypto/tls"
	"html/template"
	"personal-finance/adapter/config"
	"strconv"

	"github.com/wneessen/go-mail"
)

// sendHTML renders the template with data and sends it through the configured SMTP server.
func sendHTML(config *config.Mail, username string, email string, subject string, htmlTpl *template.Template, data any) error {

	message := mail.NewMsg()

	if err := message.EnvelopeFrom(config.Username); err != nil {
		return err
	}
	if err := message.FromFormat("Personal finance", config.Username); err != nil {
		return err
	}
	if err := message.AddToFormat(username, email); err != nil {
		return err
	}

	message.Subject(subject)
	if err := message.AddAlternativeHTMLTemplate(htmlTpl, data); err != nil {
		return err
	}

	port, err := strconv.Atoi(config.Port)
	if err != nil {
		return err
	}

	client, err := mail.NewClient(
		config.Host,
		mail.WithPort(port),
		mail.WithSMTPAuth(mail.SMTPAuthPlain),
		mail.WithTLSConfig(&tls.Config{ServerName: config.Host}),
		mail.WithUsername(config.Username),
		mail.WithPassword(config.Password))
	if err != nil {
		return err
	}

	return client.DialAndSend(message)
}
