package mail

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	netmail "net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"strings"
	"time"
)

const (
	defaultTimeout = 15 * time.Second
	maxTimeout     = 20 * time.Second
)

type Sender struct {
	Host, Port, Username, Password, From, TLSMode string
	Timeout                                       time.Duration
}

func FromEnv() (*Sender, error) {
	s := &Sender{Host: os.Getenv("SMTP_HOST"), Port: os.Getenv("SMTP_PORT"), Username: os.Getenv("SMTP_USERNAME"), Password: os.Getenv("SMTP_PASSWORD"), From: os.Getenv("SMTP_FROM"), TLSMode: os.Getenv("SMTP_TLS_MODE")}
	s.Timeout = defaultTimeout
	if value := os.Getenv("SMTP_TIMEOUT"); value != "" {
		timeout, err := time.ParseDuration(value)
		if err != nil || timeout <= 0 || timeout > maxTimeout {
			return nil, errors.New("SMTP_TIMEOUT must be a positive duration of at most 20s")
		}
		s.Timeout = timeout
	}
	if s.Host == "" {
		return s, nil
	}
	if s.Port == "" {
		s.Port = "587"
	}
	if s.TLSMode == "" {
		s.TLSMode = "starttls"
	}
	if s.TLSMode != "starttls" && s.TLSMode != "tls" && s.TLSMode != "none" {
		return nil, errors.New("SMTP_TLS_MODE must be starttls, tls or none")
	}
	from, err := netmail.ParseAddress(s.From)
	if err != nil || strings.ContainsAny(s.From, "\r\n") {
		return nil, errors.New("SMTP_FROM must be a valid mailbox")
	}
	s.From = from.Address
	return s, nil
}

func (s *Sender) SendCode(ctx context.Context, to, code string) error {
	body := fmt.Sprintf("Код подтверждения регистрации в Связи: %s\r\n\r\nКод действует 10 минут. Если вы не регистрировались, проигнорируйте это письмо.\r\n", code)
	return s.send(ctx, to, "Registration confirmation - Svyaz", body)
}

func (s *Sender) SendLoginNotification(ctx context.Context, to string, signedInAt time.Time) error {
	moscowTime := signedInAt.In(time.FixedZone("MSK", 3*60*60))
	body := fmt.Sprintf("Выполнен вход в ваш аккаунт в Связи.\r\n\r\nДата и время входа: %s (МСК).\r\n\r\nЕсли это были не вы, смените пароль в настройках аккаунта.\r\n", moscowTime.Format("02.01.2006 15:04:05"))
	return s.send(ctx, to, "Новый вход в аккаунт — Связь", body)
}

func (s *Sender) send(ctx context.Context, to, subject, body string) error {
	if s == nil || s.Host == "" {
		return errors.New("SMTP_HOST is not configured")
	}
	if _, err := netmail.ParseAddress(to); err != nil || strings.ContainsAny(to, "\r\n") {
		return errors.New("invalid recipient")
	}
	ctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	address := net.JoinHostPort(s.Host, s.Port)
	tlsConfig := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	dialer := &net.Dialer{}
	var conn net.Conn
	var err error
	if s.TLSMode == "tls" {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: tlsConfig}).DialContext(ctx, "tcp", address)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return failed(ctx, "dial", err)
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	if err = conn.SetDeadline(deadline); err != nil {
		return failed(ctx, "deadline", err)
	}
	client, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return failed(ctx, "greeting", err)
	}
	defer client.Close()
	if s.TLSMode == "starttls" {
		if err = client.StartTLS(tlsConfig); err != nil {
			return failed(ctx, "starttls", err)
		}
	}
	if s.Username != "" {
		if err = client.Auth(smtp.PlainAuth("", s.Username, s.Password, s.Host)); err != nil {
			return failed(ctx, "authenticate", err)
		}
	}
	if err = client.Mail(s.From); err != nil {
		return failed(ctx, "mail_from", err)
	}
	if err = client.Rcpt(to); err != nil {
		return failed(ctx, "recipient", err)
	}
	writer, err := client.Data()
	if err != nil {
		return failed(ctx, "data", err)
	}
	message := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s", s.From, to, mime.QEncoding.Encode("UTF-8", subject), body)
	if _, err = writer.Write([]byte(message)); err != nil {
		return failed(ctx, "write", err)
	}
	if err = writer.Close(); err != nil {
		return failed(ctx, "accept", err)
	}
	_ = client.Quit()
	return nil
}

func failed(ctx context.Context, stage string, err error) error {
	category := "transport"
	var networkError net.Error
	var reply *textproto.Error
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.As(err, &networkError) && networkError.Timeout():
		category = "timeout"
	case errors.Is(ctx.Err(), context.Canceled):
		category = "canceled"
	case errors.As(err, &reply):
		category = fmt.Sprintf("smtp_%d", reply.Code)
	}
	slog.WarnContext(ctx, "SMTP delivery failed", "stage", stage, "category", category)
	return fmt.Errorf("SMTP %s: %s", stage, category)
}
