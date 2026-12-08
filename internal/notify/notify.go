// Package notify delivers transactional messages (currently platform invites).
//
// The default sender is a no-op: invitations still return the token/link to the
// caller, so the system works without SMTP configured.
package notify

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

type Message struct {
	To      string
	Subject string
	Text    string
	// Kind groups messages for throttling (e.g. "platform_invite").
	Kind string
}

// Sender is the minimal interface so tests and future channels (SMS, webhook)
// can plug in without touching handlers.
type Sender interface {
	Send(ctx context.Context, msg Message) error
}

// Noop logs the message instead of sending it.
type Noop struct{}

func (Noop) Send(_ context.Context, msg Message) error {
	log.Printf("notify: (noop) to=%s subject=%q", msg.To, msg.Subject)
	return nil
}

// SMTP sends plain-text mail over SMTP with STARTTLS (default) or implicit TLS.
type SMTP struct {
	Addr     string // host:port
	Host     string
	User     string
	Password string
	From     string
	TLSMode  string // starttls | implicit | none
	Timeout  time.Duration
}

func NewSMTP(addr, user, password, from, tlsMode string) *SMTP {
	host := addr
	if h, _, err := net.SplitHostPort(addr); err == nil {
		host = h
	}
	if tlsMode == "" {
		tlsMode = "starttls"
	}
	return &SMTP{Addr: addr, Host: host, User: user, Password: password, From: from, TLSMode: tlsMode, Timeout: 10 * time.Second}
}

func (s *SMTP) Send(ctx context.Context, msg Message) error {
	if s.Addr == "" {
		return fmt.Errorf("smtp address is not configured")
	}
	dialer := &net.Dialer{Timeout: s.Timeout}
	var conn net.Conn
	var err error
	if s.TLSMode == "implicit" {
		conn, err = tls.DialWithDialer(dialer, "tcp", s.Addr, &tls.Config{ServerName: s.Host})
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", s.Addr)
	}
	if err != nil {
		return fmt.Errorf("smtp dial: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(s.Timeout))

	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return fmt.Errorf("smtp client: %w", err)
	}
	defer c.Close()
	if s.TLSMode == "starttls" {
		// Never downgrade to plaintext: if the server cannot upgrade, stop.
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return fmt.Errorf("smtp starttls: server does not offer STARTTLS")
		}
		if err := c.StartTLS(&tls.Config{ServerName: s.Host}); err != nil {
			return fmt.Errorf("smtp starttls: %w", err)
		}
	}
	if s.User != "" {
		if err := c.Auth(smtp.PlainAuth("", s.User, s.Password, s.Host)); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}
	if err := c.Mail(envelopeAddress(s.From)); err != nil {
		return fmt.Errorf("smtp mail from: %w", err)
	}
	if err := c.Rcpt(msg.To); err != nil {
		return fmt.Errorf("smtp rcpt: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := w.Write(buildRFC822(s.From, msg)); err != nil {
		return fmt.Errorf("smtp write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp close: %w", err)
	}
	return c.Quit()
}

// envelopeAddress is the bare MAIL FROM address: smtp.Mail rejects a display
// name, although the From header keeps it.
func envelopeAddress(from string) string {
	if a, err := mail.ParseAddress(from); err == nil {
		return a.Address
	}
	return from
}

// headerValue strips CR/LF so a subject or address taken from user input can
// never inject extra headers or a second message.
func headerValue(v string) string {
	return strings.ReplaceAll(strings.ReplaceAll(v, "\r", " "), "\n", " ")
}

func buildRFC822(from string, msg Message) []byte {
	fromAddr := headerValue(from)
	replyTo := fromAddr
	if a, err := mail.ParseAddress(fromAddr); err == nil {
		replyTo = a.Address
	}
	var b strings.Builder
	b.WriteString("From: " + fromAddr + "\r\n")
	b.WriteString("To: " + headerValue(msg.To) + "\r\n")
	b.WriteString("Subject: " + headerValue(msg.Subject) + "\r\n")
	b.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("Message-ID: <" + messageID() + ">\r\n")
	b.WriteString("Reply-To: " + replyTo + "\r\n")
	b.WriteString("X-Mailer: IAM\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("\r\n")
	b.WriteString(msg.Text)
	b.WriteString("\r\n")
	return []byte(b.String())
}

func messageID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d@iam", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf) + "@iam"
}
