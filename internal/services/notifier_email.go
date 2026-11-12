package services

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
)

const smtpTimeout = 10 * time.Second

// SMTPNotifier sends alert emails via standard net/smtp with STARTTLS support and a 10s timeout.
type SMTPNotifier struct {
	host     string
	port     string
	user     string
	password string
	from     string
}

// NewSMTPNotifier constructs an SMTPNotifier from AlertConfig.
func NewSMTPNotifier(cfg AlertConfig) *SMTPNotifier {
	port := cfg.SMTPPort
	if port == "" {
		port = "587"
	}
	from := cfg.SMTPFrom
	if from == "" {
		from = cfg.SMTPUser
	}
	return &SMTPNotifier{
		host:     cfg.SMTPHost,
		port:     port,
		user:     cfg.SMTPUser,
		password: cfg.SMTPPassword,
		from:     from,
	}
}

// Channel returns "email".
func (n *SMTPNotifier) Channel() string {
	return models.AlertChannelEmail
}

// Send dispatches an email to the recipient using net/smtp with STARTTLS if advertised.
func (n *SMTPNotifier) Send(to, subject, body string) error {
	if n.host == "" {
		return errors.New("SMTP_HOST is not configured")
	}
	if n.from == "" {
		return errors.New("SMTP_FROM is not configured")
	}

	cleanTo := sanitizeHeader(to)
	cleanSubject := sanitizeHeader(subject)
	cleanFrom := sanitizeHeader(n.from)

	addr := net.JoinHostPort(n.host, n.port)
	conn, err := net.DialTimeout("tcp", addr, smtpTimeout)
	if err != nil {
		return fmt.Errorf("smtp dial failed: %w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(smtpTimeout))

	client, err := smtp.NewClient(conn, n.host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp client init failed: %w", err)
	}
	defer client.Close()

	if ok, _ := client.Extension("STARTTLS"); ok {
		tlsCfg := &tls.Config{
			ServerName: n.host,
			MinVersion: tls.VersionTLS12,
		}
		if err := client.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("smtp starttls failed: %w", err)
		}
	}

	if n.user != "" && n.password != "" {
		auth := smtp.PlainAuth("", n.user, n.password, n.host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("smtp authentication failed: %w", err)
		}
	}

	if err := client.Mail(cleanFrom); err != nil {
		return fmt.Errorf("smtp MAIL FROM failed: %w", err)
	}
	if err := client.Rcpt(cleanTo); err != nil {
		return fmt.Errorf("smtp RCPT TO failed: %w", err)
	}

	wc, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp DATA failed: %w", err)
	}

	msg := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=\"UTF-8\"\r\n\r\n%s\r\n",
		cleanFrom, cleanTo, cleanSubject, body,
	)

	if _, err := wc.Write([]byte(msg)); err != nil {
		_ = wc.Close()
		return fmt.Errorf("smtp write body failed: %w", err)
	}
	if err := wc.Close(); err != nil {
		return fmt.Errorf("smtp close data writer failed: %w", err)
	}

	return client.Quit()
}

func sanitizeHeader(val string) string {
	val = strings.ReplaceAll(val, "\r", "")
	val = strings.ReplaceAll(val, "\n", "")
	return strings.TrimSpace(val)
}
