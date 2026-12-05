package service

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"html/template"
	"log"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"ecommerce-catalog-api/domain"
)

// EmailSender adalah abstraksi pengiriman satu email agar mudah diganti dan
// diuji tanpa koneksi SMTP nyata.
type EmailSender interface {
	Send(ctx context.Context, to, subject, htmlBody string) error
}

type smtpConfig struct {
	Host     string
	Port     string
	Username string
	Password string
	From     string
	FromName string
	UseTLS   bool
}

func smtpConfigFromEnv() smtpConfig {
	host := cleanEnvValue("SMTP_HOST")
	username := cleanEnvValue("SMTP_USER")
	port := cleanEnvValue("SMTP_PORT")
	if port == "" {
		port = "587"
	}
	isGmail := strings.HasSuffix(strings.ToLower(username), "@gmail.com")
	if host == "" && isGmail {
		host = "smtp.gmail.com"
	}
	from := cleanEnvValue("SMTP_FROM")
	if from == "" {
		from = username
	}
	fromName := cleanEnvValue("SMTP_FROM_NAME")
	if fromName == "" {
		fromName = "Ecommerce Catalog"
	}
	useTLS := strings.EqualFold(cleanEnvValue("SMTP_TLS"), "true") || port == "465"

	password := cleanEnvValue("SMTP_PASSWORD")
	if isGmail {
		// Google menampilkan App Password dengan spasi, tetapi SMTP mengharapkan
		// 16 karakter tanpa spasi.
		password = strings.ReplaceAll(password, " ", "")
	}

	return smtpConfig{
		Host:     host,
		Port:     port,
		Username: username,
		Password: password,
		From:     from,
		FromName: fromName,
		UseTLS:   useTLS,
	}
}

func cleanEnvValue(key string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if len(value) >= 2 {
		if (value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'') {
			value = strings.TrimSpace(value[1 : len(value)-1])
		}
	}
	return value
}

type smtpEmailSender struct {
	config smtpConfig
}

func newSMTPEmailSender(config smtpConfig) *smtpEmailSender {
	return &smtpEmailSender{config: config}
}

func (s *smtpEmailSender) Send(ctx context.Context, to, subject, htmlBody string) error {
	fromAddress, err := mail.ParseAddress(s.config.From)
	if err != nil {
		return fmt.Errorf("invalid SMTP_FROM: %w", err)
	}
	toAddress, err := mail.ParseAddress(to)
	if err != nil {
		return fmt.Errorf("invalid recipient email: %w", err)
	}

	host := s.config.Host
	port := s.config.Port
	if port == "" {
		port = "587"
	}
	address := net.JoinHostPort(host, port)

	dialer := &net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	if s.config.UseTLS {
		conn, err = tls.DialWithDialer(dialer, "tcp", address, &tls.Config{
			ServerName: host,
			MinVersion: tls.VersionTLS12,
		})
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", address)
	}
	if err != nil {
		return fmt.Errorf("failed to connect to SMTP server: %w", err)
	}
	defer conn.Close()

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("failed to create SMTP client: %w", err)
	}
	defer client.Close()

	if !s.config.UseTLS {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
				return fmt.Errorf("failed to start SMTP TLS: %w", err)
			}
		}
	}

	if strings.TrimSpace(s.config.Username) != "" {
		auth := smtp.PlainAuth("", s.config.Username, s.config.Password, host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("failed to authenticate to SMTP server: %w", err)
		}
	}

	if err := client.Mail(fromAddress.Address); err != nil {
		return fmt.Errorf("failed to set SMTP sender: %w", err)
	}
	if err := client.Rcpt(toAddress.Address); err != nil {
		return fmt.Errorf("failed to set SMTP recipient: %w", err)
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("failed to start SMTP message: %w", err)
	}

	fromName := strings.TrimSpace(s.config.FromName)
	if fromName == "" {
		fromName = fromAddress.Name
	}
	message := buildEmailMessage(fromName, fromAddress.Address, toAddress.Address, subject, htmlBody)
	if _, err := writer.Write(message); err != nil {
		_ = writer.Close()
		return fmt.Errorf("failed to write SMTP message: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("failed to finish SMTP message: %w", err)
	}

	return client.Quit()
}

func buildEmailMessage(fromName, fromAddress, toAddress, subject, htmlBody string) []byte {
	fromHeader := fromAddress
	if strings.TrimSpace(fromName) != "" {
		fromHeader = fmt.Sprintf("%s <%s>", mime.QEncoding.Encode("UTF-8", fromName), fromAddress)
	}
	subjectHeader := mime.QEncoding.Encode("UTF-8", subject)

	var builder strings.Builder
	builder.WriteString("From: " + fromHeader + "\r\n")
	builder.WriteString("To: " + toAddress + "\r\n")
	builder.WriteString("Subject: " + subjectHeader + "\r\n")
	builder.WriteString("MIME-Version: 1.0\r\n")
	builder.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	builder.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	builder.WriteString("\r\n")
	builder.WriteString(htmlBody)
	return []byte(builder.String())
}

type emailJob struct {
	order domain.Order
	event domain.OrderEmailEvent
}

// AsyncOrderNotifier mengirim email lewat antrean agar request HTTP tidak
// tertahan oleh koneksi SMTP.
type AsyncOrderNotifier struct {
	sender    EmailSender
	jobs      chan emailJob
	done      chan struct{}
	closeOnce sync.Once
	waitGroup sync.WaitGroup
}

func NewAsyncOrderNotifier(sender EmailSender) *AsyncOrderNotifier {
	notifier := &AsyncOrderNotifier{
		sender: sender,
		jobs:   make(chan emailJob, 100),
		done:   make(chan struct{}),
	}
	notifier.waitGroup.Add(1)
	go notifier.worker()
	return notifier
}

// NewOrderNotifierFromEnv membuat notifier dari konfigurasi SMTP. Jika SMTP
// belum dikonfigurasi, email dinonaktifkan tanpa menggagalkan API.
func NewOrderNotifierFromEnv() *AsyncOrderNotifier {
	config := smtpConfigFromEnv()
	if strings.TrimSpace(config.Host) == "" || strings.TrimSpace(config.From) == "" {
		log.Println("[EMAIL] SMTP is not configured; order status emails are disabled")
		return NewAsyncOrderNotifier(noopEmailSender{})
	}
	log.Printf("[EMAIL] SMTP configured for %s:%s", config.Host, config.Port)
	return NewAsyncOrderNotifier(newSMTPEmailSender(config))
}

func (n *AsyncOrderNotifier) NotifyOrderStatus(_ context.Context, order *domain.Order, event domain.OrderEmailEvent) {
	if order == nil || strings.TrimSpace(order.CustomerEmail) == "" {
		return
	}

	job := emailJob{order: cloneOrderSnapshot(*order), event: event}
	select {
	case n.jobs <- job:
	default:
		log.Printf("[EMAIL] queue is full; dropped %s notification for order %s", event, order.ID)
	}
}

func (n *AsyncOrderNotifier) Close() {
	n.closeOnce.Do(func() {
		close(n.done)
	})
	n.waitGroup.Wait()
}

func (n *AsyncOrderNotifier) worker() {
	defer n.waitGroup.Done()
	for {
		select {
		case <-n.done:
			return
		case job := <-n.jobs:
			n.process(job)
		}
	}
}

func (n *AsyncOrderNotifier) process(job emailJob) {
	subject, body, err := buildOrderEmail(job.order, job.event)
	if err != nil {
		log.Printf("[EMAIL] failed to build %s email for order %s: %v", job.event, job.order.ID, err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := n.sender.Send(ctx, job.order.CustomerEmail, subject, body); err != nil {
		log.Printf("[EMAIL] failed to send %s email for order %s: %v", job.event, job.order.ID, err)
		return
	}
	log.Printf("[EMAIL] sent %s email for order %s", job.event, job.order.ID)
}

type noopEmailSender struct{}

func (noopEmailSender) Send(context.Context, string, string, string) error { return nil }

func cloneOrderSnapshot(order domain.Order) domain.Order {
	cloned := order
	cloned.ExternalID = cloneStringPointer(order.ExternalID)
	cloned.ShippingAddress = cloneStringPointer(order.ShippingAddress)
	cloned.ShippingCourier = cloneStringPointer(order.ShippingCourier)
	cloned.TrackingNumber = cloneStringPointer(order.TrackingNumber)
	if order.Items != nil {
		cloned.Items = append([]domain.OrderItem(nil), order.Items...)
	}
	return cloned
}

func cloneStringPointer(value *string) *string {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

type orderEmailData struct {
	Title           string
	Headline        string
	Message         string
	OrderNumber     string
	Status          string
	CustomerName    string
	TotalAmount     string
	TrackingNumber  string
	ShippingCourier string
	ShippingAddress string
	OrderURL        string
}

const orderEmailTemplate = `<!DOCTYPE html>
<html lang="id">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>{{.Title}}</title>
</head>
<body style="margin:0;padding:0;background:#f4f5f7;font-family:Arial,Helvetica,sans-serif;color:#1f2937;">
  <table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="background:#f4f5f7;padding:24px 12px;">
    <tr>
      <td align="center">
        <table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="max-width:600px;background:#ffffff;border-radius:12px;overflow:hidden;">
          <tr>
            <td style="background:#111827;color:#ffffff;padding:24px 28px;">
              <div style="font-size:20px;font-weight:700;">Ecommerce Catalog</div>
              <div style="font-size:14px;color:#d1d5db;margin-top:4px;">{{.Headline}}</div>
            </td>
          </tr>
          <tr>
            <td style="padding:28px;">
              <p style="margin:0 0 16px;font-size:16px;">Halo {{.CustomerName}},</p>
              <p style="margin:0 0 20px;font-size:15px;line-height:1.6;color:#374151;">{{.Message}}</p>
              <table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="background:#f9fafb;border-radius:8px;padding:16px;">
                <tr><td style="padding:6px 0;color:#6b7280;font-size:13px;">Nomor pesanan</td><td align="right" style="padding:6px 0;font-weight:700;font-size:13px;">{{.OrderNumber}}</td></tr>
                <tr><td style="padding:6px 0;color:#6b7280;font-size:13px;">Status</td><td align="right" style="padding:6px 0;font-weight:700;font-size:13px;">{{.Status}}</td></tr>
                <tr><td style="padding:6px 0;color:#6b7280;font-size:13px;">Total</td><td align="right" style="padding:6px 0;font-weight:700;font-size:13px;">{{.TotalAmount}}</td></tr>
                {{if .ShippingCourier}}<tr><td style="padding:6px 0;color:#6b7280;font-size:13px;">Kurir</td><td align="right" style="padding:6px 0;font-weight:700;font-size:13px;">{{.ShippingCourier}}</td></tr>{{end}}
                {{if .TrackingNumber}}<tr><td style="padding:6px 0;color:#6b7280;font-size:13px;">Nomor resi</td><td align="right" style="padding:6px 0;font-weight:700;font-size:13px;">{{.TrackingNumber}}</td></tr>{{end}}
                {{if .ShippingAddress}}<tr><td style="padding:6px 0;color:#6b7280;font-size:13px;vertical-align:top;">Alamat</td><td align="right" style="padding:6px 0;font-size:13px;">{{.ShippingAddress}}</td></tr>{{end}}
              </table>
              {{if .OrderURL}}<p style="margin:24px 0 0;"><a href="{{.OrderURL}}" style="display:inline-block;background:#111827;color:#ffffff;text-decoration:none;padding:12px 20px;border-radius:8px;font-size:14px;">Lihat Pesanan</a></p>{{end}}
              <p style="margin:24px 0 0;font-size:12px;color:#9ca3af;">Email ini dikirim otomatis oleh sistem Ecommerce Catalog.</p>
            </td>
          </tr>
        </table>
      </td>
    </tr>
  </table>
</body>
</html>`

var orderEmailTemplateParsed = template.Must(template.New("order-email").Parse(orderEmailTemplate))

func buildOrderEmail(order domain.Order, event domain.OrderEmailEvent) (string, string, error) {
	orderNumber := order.ID.String()
	if order.ExternalID != nil && strings.TrimSpace(*order.ExternalID) != "" {
		orderNumber = *order.ExternalID
	}

	data := orderEmailData{
		OrderNumber:     orderNumber,
		CustomerName:    order.CustomerName,
		TotalAmount:     formatRupiah(order.TotalAmount),
		TrackingNumber:  pointerValue(order.TrackingNumber),
		ShippingCourier: pointerValue(order.ShippingCourier),
		ShippingAddress: pointerValue(order.ShippingAddress),
		OrderURL:        orderURL(order.ID.String()),
	}

	var subject string
	switch event {
	case domain.OrderEmailPaymentSettled:
		subject = fmt.Sprintf("Pembayaran pesanan %s berhasil", orderNumber)
		data.Title = subject
		data.Headline = "Pembayaran berhasil"
		data.Status = "Pembayaran diterima"
		data.Message = "Terima kasih, pembayaran pesanan Anda telah kami terima. Pesanan akan segera kami proses."
	case domain.OrderEmailShipped:
		subject = fmt.Sprintf("Pesanan %s telah dikirim", orderNumber)
		data.Title = subject
		data.Headline = "Pesanan dikirim"
		data.Status = "Dalam pengiriman"
		data.Message = "Pesanan Anda sudah diserahkan ke kurir. Silakan gunakan nomor resi di bawah untuk melacak pengiriman."
	case domain.OrderEmailDelivered:
		subject = fmt.Sprintf("Pesanan %s telah selesai", orderNumber)
		data.Title = subject
		data.Headline = "Pesanan selesai"
		data.Status = "Terkirim"
		data.Message = "Pesanan Anda telah diterima. Terima kasih telah berbelanja bersama kami."
	case domain.OrderEmailPickedUp:
		subject = fmt.Sprintf("Pesanan %s telah diambil", orderNumber)
		data.Title = subject
		data.Headline = "Pesanan selesai"
		data.Status = "Sudah diambil"
		data.Message = "Pesanan Anda telah diambil di toko. Terima kasih telah berbelanja bersama kami."
	default:
		return "", "", fmt.Errorf("unsupported order email event %q", event)
	}

	var body bytes.Buffer
	if err := orderEmailTemplateParsed.Execute(&body, data); err != nil {
		return "", "", err
	}
	return subject, body.String(), nil
}

func orderURL(orderID string) string {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("APP_BASE_URL")), "/")
	if base == "" {
		return ""
	}
	return base + "/orders/" + orderID
}

func pointerValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func formatRupiah(amount int) string {
	if amount < 0 {
		return "-" + formatRupiah(-amount)
	}
	digits := strconv.Itoa(amount)
	var builder strings.Builder
	builder.WriteString("Rp ")
	for index, digit := range digits {
		remaining := len(digits) - index
		builder.WriteRune(digit)
		if remaining > 1 && remaining%3 == 1 {
			builder.WriteRune('.')
		}
	}
	return builder.String()
}
