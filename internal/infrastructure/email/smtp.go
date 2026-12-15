package email

import (
	"context"
	"fmt"
	"net"
	"net/smtp"
	"strconv"
)

// SMTPSender sends confirmation emails through an SMTP server.
type SMTPSender struct {
	host     string
	port     int
	username string
	password string
	from     string
}

// NewSMTPSender creates an SMTP confirmation-code sender.
func NewSMTPSender(host string, port int, username, password, from string) *SMTPSender {
	return &SMTPSender{
		host:     host,
		port:     port,
		username: username,
		password: password,
		from:     from,
	}
}

// Send delivers a six-digit account confirmation code.
func (s *SMTPSender) Send(ctx context.Context, recipient, code string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	address := net.JoinHostPort(s.host, strconv.Itoa(s.port))
	var auth smtp.Auth
	if s.username != "" {
		auth = smtp.PlainAuth("", s.username, s.password, s.host)
	}

	message := []byte(
		"From: " + s.from + "\r\n" +
			"To: " + recipient + "\r\n" +
			"Subject: Votre code de confirmation\r\n" +
			"MIME-Version: 1.0\r\n" +
			"Content-Type: text/plain; charset=UTF-8\r\n" +
			"\r\n" +
			"Votre code de confirmation est : " + code + "\r\n" +
			"Ce code expire dans 15 minutes.\r\n",
	)
	if err := smtp.SendMail(address, auth, s.from, []string{recipient}, message); err != nil {
		return fmt.Errorf("send email to %s: %w", recipient, err)
	}
	return nil
}

// SendPasswordReset delivers a six-digit password reset code.
func (s *SMTPSender) SendPasswordReset(ctx context.Context, recipient, code string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	address := net.JoinHostPort(s.host, strconv.Itoa(s.port))
	var auth smtp.Auth
	if s.username != "" {
		auth = smtp.PlainAuth("", s.username, s.password, s.host)
	}

	message := []byte(
		"From: " + s.from + "\r\n" +
			"To: " + recipient + "\r\n" +
			"Subject: Votre code de réinitialisation\r\n" +
			"MIME-Version: 1.0\r\n" +
			"Content-Type: text/plain; charset=UTF-8\r\n" +
			"\r\n" +
			"Votre code de réinitialisation est : " + code + "\r\n" +
			"Ce code expire dans 15 minutes.\r\n",
	)
	if err := smtp.SendMail(address, auth, s.from, []string{recipient}, message); err != nil {
		return fmt.Errorf("send password reset email to %s: %w", recipient, err)
	}
	return nil
}
