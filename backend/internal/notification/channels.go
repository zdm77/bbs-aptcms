package notification

import (
	"context"
	"crypto/tls"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/smtp"
	"strings"
	"time"

	"bbs-aptcms/backend/internal/config"
)

// EmailMessage — содержимое исходящего письма (канал доставки email).
type EmailMessage struct {
	To      string
	Subject string
	Body    string
}

// EmailSender — канал доставки email (п. 4.2.9 «опционально email»).
type EmailSender interface {
	Send(ctx context.Context, msg EmailMessage) error
}

// StubEmailSender — заглушка доставки email: логирует попытку и возвращает nil.
type StubEmailSender struct{}

// Send логирует попытку отправки без реальной рассылки.
func (StubEmailSender) Send(_ context.Context, msg EmailMessage) error {
	log.Printf("[notification][email stub] to=%q subject=%q", msg.To, msg.Subject)
	return nil
}

// SMTPEmailSender — канал реальной доставки через SMTP-сервер из config.SMTP.
// Настройки читаются при каждой отправке (config.Load), поэтому изменение
// SMTP в админке применяется без перезапуска сервера.
type SMTPEmailSender struct {
	load func() (config.SMTPConfig, error)
}

// NewSMTPEmailSender создаёт SMTPEmailSender. При load == nil настройки читаются
// из глобального config.Load.
func NewSMTPEmailSender(load func() (config.SMTPConfig, error)) *SMTPEmailSender {
	if load == nil {
		load = func() (config.SMTPConfig, error) {
			cfg, err := config.Load()
			if err != nil {
				return config.SMTPConfig{}, err
			}
			return cfg.SMTP, nil
		}
	}
	return &SMTPEmailSender{load: load}
}

// Send отправляет письмо через настроенный SMTP-сервер. Ошибки (включая
// не настроенный SMTP) мягкие: логируются и не обрушают вызывающий воркер.
func (s *SMTPEmailSender) Send(ctx context.Context, msg EmailMessage) error {
	if strings.TrimSpace(msg.To) == "" {
		return nil
	}

	cfg, err := s.load()
	if err != nil {
		slog.Error("[notification][email] ошибка чтения SMTP-конфига", "error", err)
		return nil
	}
	if strings.TrimSpace(cfg.Host) == "" || strings.TrimSpace(cfg.From) == "" {
		log.Printf("[notification][email] SMTP не настроен (host=%q from=%q) — письмо %q пропущено",
			cfg.Host, cfg.From, msg.To)
		return nil
	}

	addr := net.JoinHostPort(cfg.Host, fmt.Sprintf("%d", cfg.Port))

	var c *smtp.Client
	switch cfg.Port {
	case 465:
		// Неявный TLS.
		conn, dialErr := tls.Dial("tcp", addr, &tls.Config{ServerName: cfg.Host})
		if dialErr != nil {
			slog.Error("[notification][email] tls dial", "addr", addr, "error", dialErr)
			return nil
		}
		cli, clientErr := smtp.NewClient(conn, cfg.Host)
		if clientErr != nil {
			_ = conn.Close()
			slog.Error("[notification][email] smtp client", "addr", addr, "error", clientErr)
			return nil
		}
		c = cli
	default:
		// Обычный TCP: пробуем обновить до TLS (STARTTLS), если сервер поддерживает.
		conn, dialErr := net.Dial("tcp", addr)
		if dialErr != nil {
			slog.Error("[notification][email] dial", "addr", addr, "error", dialErr)
			return nil
		}
		cli, clientErr := smtp.NewClient(conn, cfg.Host)
		if clientErr != nil {
			_ = conn.Close()
			slog.Error("[notification][email] smtp client", "addr", addr, "error", clientErr)
			return nil
		}
		if ok, _ := cli.Extension("STARTTLS"); ok {
			if tlsErr := cli.StartTLS(&tls.Config{ServerName: cfg.Host}); tlsErr != nil {
				_ = cli.Close()
				slog.Error("[notification][email] starttls", "addr", addr, "error", tlsErr)
				return nil
			}
		}
		c = cli
	}
	defer c.Close()

	if user := strings.TrimSpace(cfg.User); user != "" {
		if err := c.Auth(smtp.PlainAuth("", user, cfg.Password, cfg.Host)); err != nil {
			slog.Error("[notification][email] auth", "addr", addr, "error", err)
			return nil
		}
	}

	if err := c.Mail(cfg.From); err != nil {
		slog.Error("[notification][email] mail from", "addr", addr, "error", err)
		return nil
	}
	if err := c.Rcpt(msg.To); err != nil {
		slog.Error("[notification][email] rcpt", "to", msg.To, "error", err)
		return nil
	}

	wc, err := c.Data()
	if err != nil {
		slog.Error("[notification][email] data", "addr", addr, "error", err)
		return nil
	}
	if _, err = wc.Write([]byte(composeMessage(cfg.From, msg))); err != nil {
		_ = wc.Close()
		slog.Error("[notification][email] write body", "error", err)
		return nil
	}
	if err = wc.Close(); err != nil {
		slog.Error("[notification][email] close body", "error", err)
		return nil
	}

	log.Printf("[notification][email] отправлено %q по %s", msg.Subject, msg.To)
	return c.Quit()
}

// composeMessage собирает plain-text письмо с корректными CRLF-заголовками.
func composeMessage(from string, msg EmailMessage) string {
	var b strings.Builder
	fmt.Fprintf(&b, "From: <%s>\r\n", from)
	fmt.Fprintf(&b, "To: <%s>\r\n", msg.To)
	fmt.Fprintf(&b, "Subject: %s\r\n", msg.Subject)
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=\"utf-8\"\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n")
	b.WriteString("\r\n")
	b.WriteString(msg.Body)
	return b.String()
}
