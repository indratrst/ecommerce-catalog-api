package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"ecommerce-catalog-api/domain"

	"github.com/google/uuid"
)

type capturedEmail struct {
	to      string
	subject string
	body    string
}

type captureEmailSender struct {
	messages chan capturedEmail
}

func (s *captureEmailSender) Send(_ context.Context, to, subject, htmlBody string) error {
	s.messages <- capturedEmail{to: to, subject: subject, body: htmlBody}
	return nil
}

func TestAsyncOrderNotifierSendsEmailInBackground(t *testing.T) {
	sender := &captureEmailSender{messages: make(chan capturedEmail, 1)}
	notifier := NewAsyncOrderNotifier(sender)
	defer notifier.Close()

	tracking := "JX1234567890"
	courier := "JNE"
	order := &domain.Order{
		ID:              uuid.New(),
		ExternalID:      stringPointer("INV-20261118-001"),
		CustomerName:    "Muhamad Nur Indra",
		CustomerEmail:   "buyer@example.com",
		ShippingCourier: &courier,
		TrackingNumber:  &tracking,
		TotalAmount:     350000,
	}

	notifier.NotifyOrderStatus(context.Background(), order, domain.OrderEmailShipped)

	select {
	case message := <-sender.messages:
		if message.to != "buyer@example.com" {
			t.Fatalf("email recipient = %q; want buyer@example.com", message.to)
		}
		if !strings.Contains(message.subject, "INV-20261118-001") {
			t.Fatalf("email subject = %q; want order number", message.subject)
		}
		if !strings.Contains(message.body, "JX1234567890") || !strings.Contains(message.body, "JNE") {
			t.Fatalf("email body is missing tracking or courier details")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for background email")
	}
}

func TestBuildOrderEmailRejectsUnknownEvent(t *testing.T) {
	order := domain.Order{ID: uuid.New(), CustomerEmail: "buyer@example.com"}
	if _, _, err := buildOrderEmail(order, domain.OrderEmailEvent("UNKNOWN")); err == nil {
		t.Fatal("buildOrderEmail() should reject unknown events")
	}
}

func TestSMTPConfigFromEnvGmailDefaults(t *testing.T) {
	t.Setenv("SMTP_HOST", "")
	t.Setenv("SMTP_PORT", "")
	t.Setenv("SMTP_FROM", "")
	t.Setenv("SMTP_USER", "sender@gmail.com")
	t.Setenv("SMTP_PASSWORD", "\"abcd efgh ijkl mnop\"")

	config := smtpConfigFromEnv()
	if config.Host != "smtp.gmail.com" || config.Port != "587" {
		t.Fatalf("SMTP host/port = %s:%s; want smtp.gmail.com:587", config.Host, config.Port)
	}
	if config.From != "sender@gmail.com" {
		t.Fatalf("SMTP from = %q; want sender@gmail.com", config.From)
	}
	if config.Password != "abcdefghijklmnop" {
		t.Fatalf("SMTP password was not cleaned; got %q", config.Password)
	}
}

func TestFormatRupiah(t *testing.T) {
	cases := map[int]string{
		0:       "Rp 0",
		1000:    "Rp 1.000",
		350000:  "Rp 350.000",
		1000000: "Rp 1.000.000",
	}
	for amount, want := range cases {
		if got := formatRupiah(amount); got != want {
			t.Fatalf("formatRupiah(%d) = %q; want %q", amount, got, want)
		}
	}
}
