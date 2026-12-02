package service

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"ecommerce-catalog-api/domain"

	"github.com/google/uuid"
)

type orderRepositoryStub struct {
	order                    *domain.Order
	items                    []*domain.OrderItem
	paymentNotificationCalls int
}

func (r *orderRepositoryStub) CreateWithItems(_ context.Context, order *domain.Order, items []*domain.OrderItem) error {
	now := time.Now()
	order.CreatedAt = now
	order.UpdatedAt = now
	order.StockReduced = false
	r.order = order
	r.items = append(r.items, items...)
	return nil
}

func (r *orderRepositoryStub) ProcessPaymentNotification(_ context.Context, externalID string, amount int, status domain.PaymentStatus, paymentMethod string) error {
	r.paymentNotificationCalls++
	if r.order.ExternalID == nil || *r.order.ExternalID != externalID || r.order.TotalAmount != amount {
		return fmt.Errorf("payment notification does not match order")
	}
	r.order.PaymentStatus = status
	if paymentMethod != "" {
		r.order.PaymentMethod = &paymentMethod
	}
	if status == domain.PaymentStatusSettled {
		r.order.StockReduced = true
	}
	return nil
}

func (r *orderRepositoryStub) FindByID(context.Context, uuid.UUID) (*domain.Order, error) {
	return nil, nil
}

func (r *orderRepositoryStub) FindAll(context.Context) ([]domain.Order, error) {
	if r.order == nil {
		return []domain.Order{}, nil
	}
	return []domain.Order{*r.order}, nil
}

func (r *orderRepositoryStub) FindByUserID(context.Context, uuid.UUID) ([]domain.Order, error) {
	return nil, nil
}

func (r *orderRepositoryStub) Update(_ context.Context, order *domain.Order) error {
	r.order = order
	return nil
}

func (r *orderRepositoryStub) UpdateTrackingNumber(_ context.Context, id uuid.UUID, trackingNumber string) (*domain.Order, error) {
	if r.order == nil || r.order.ID != id {
		return nil, domain.ErrOrderNotFound
	}
	if r.order.TrackingNumber != nil && strings.TrimSpace(*r.order.TrackingNumber) != "" {
		return nil, domain.ErrTrackingNumberAlreadySet
	}
	if r.order.ShippingMethod == domain.ShippingMethodPickupStore {
		return nil, domain.ErrTrackingNotAllowed
	}
	r.order.TrackingNumber = &trackingNumber
	r.order.FulfillmentStatus = domain.FulfillmentStatusShipped
	return r.order, nil
}

func TestCreateOrderAllowsGuestCheckout(t *testing.T) {
	repo := &orderRepositoryStub{}
	snapServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/snap/v1/transactions" {
			t.Errorf("unexpected Midtrans request: %s %s", r.Method, r.URL.Path)
		}
		var request midtransTransactionRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode Midtrans request: %v", err)
		}
		if request.TransactionDetails.GrossAmount != 365000 {
			t.Errorf("Midtrans gross amount = %d; want 365000", request.TransactionDetails.GrossAmount)
		}
		if len(request.TransactionDetails.OrderID) > 50 || strings.Contains(request.TransactionDetails.OrderID, "/") {
			t.Errorf("Midtrans order ID is invalid: %q", request.TransactionDetails.OrderID)
		}
		if len(request.ItemDetails) != 2 || len(request.ItemDetails[0].Name) > 50 ||
			request.ItemDetails[1].ID != "shipping" || request.ItemDetails[1].Price != 15000 {
			t.Errorf("Midtrans item details have an invalid name: %+v", request.ItemDetails)
		}
		if request.Callbacks == nil {
			t.Fatal("Midtrans callbacks were not configured")
		}
		finishURL, err := url.Parse(request.Callbacks.Finish)
		if err != nil || finishURL.Path != "/checkout/success" ||
			finishURL.Query().Get("orderNumber") != *repo.order.ExternalID {
			t.Errorf("Midtrans finish URL = %q; want success URL with external order ID", request.Callbacks.Finish)
		}
		if r.Header.Get("Authorization") != "Basic a2V5LXRlc3Q6" {
			t.Errorf("unexpected Midtrans authorization: %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"snap-token","redirect_url":"https://midtrans.test/snap"}`))
	}))
	defer snapServer.Close()

	service := NewOrderService(repo).(*orderService)
	service.midtrans = &midtransClient{
		serverKey:  "key-test",
		baseURL:    snapServer.URL,
		finishURL:  "http://localhost:3000/checkout/success",
		httpClient: snapServer.Client(),
	}
	req := domain.OrderRequest{
		CustomerName:    "Muhamad Nur Indra",
		CustomerEmail:   "indra@example.com",
		CustomerPhone:   "081234567890",
		ShippingAddress: "Jl. Cibabat No. 123, Cimahi",
		ShippingMethod:  "SHIPPING",
		ShippingCourier: "JNE",
		ShippingCost:    15000,
		TotalAmount:     1,
		Items: []domain.OrderItemRequest{{
			ProductVariantID: "b58a1c7d-a613-42a7-ae41-df544fac92a9",
			Quantity:         1,
			PriceAtPurchase:  350000,
		}},
	}

	response, err := service.CreateOrder(context.Background(), req)
	if err != nil {
		t.Fatalf("CreateOrder() error = %v", err)
	}
	if repo.order == nil {
		t.Fatal("CreateOrder() did not save an order")
	}
	if repo.order.UserID != nil || response.UserID != nil {
		t.Fatal("guest order should not be associated with a user")
	}
	if repo.order.StockReduced || response.StockReduced {
		t.Fatal("stock should not be reduced before successful payment")
	}
	if repo.order.TotalAmount != 365000 || response.TotalAmount != 365000 {
		t.Fatalf("order total = %d, response total = %d; want 365000", repo.order.TotalAmount, response.TotalAmount)
	}
	if len(repo.items) != 1 {
		t.Fatalf("saved order items = %d; want 1", len(repo.items))
	}
	if response.SnapToken == nil || *response.SnapToken != "snap-token" {
		t.Fatal("checkout response should include the Midtrans Snap token")
	}
	if response.SnapRedirectUrl == nil || *response.SnapRedirectUrl != "https://midtrans.test/snap" {
		t.Fatal("checkout response should include the Midtrans redirect URL")
	}
}

func TestProcessPaymentWebhookReducesStockOnlyForSettledPayment(t *testing.T) {
	repo := &orderRepositoryStub{
		order: &domain.Order{
			ExternalID:    stringPointer("INV/20261117/0001"),
			TotalAmount:   350000,
			PaymentStatus: domain.PaymentStatusPending,
		},
	}
	service := NewOrderService(repo).(*orderService)
	service.midtrans = &midtransClient{serverKey: "key-test"}

	payload := validMidtransNotification("key-test", "INV/20261117/0001", "350000.00", "settlement")
	if err := service.ProcessPaymentWebhook(context.Background(), payload); err != nil {
		t.Fatalf("ProcessPaymentWebhook() error = %v", err)
	}
	if repo.order.PaymentStatus != domain.PaymentStatusSettled || !repo.order.StockReduced {
		t.Fatal("settled payment should update status and reduce stock")
	}

	repo.order.PaymentStatus = domain.PaymentStatusPending
	repo.order.StockReduced = false
	payload = validMidtransNotification("key-test", "INV/20261117/0001", "350000.00", "pending")
	if err := service.ProcessPaymentWebhook(context.Background(), payload); err != nil {
		t.Fatalf("ProcessPaymentWebhook(pending) error = %v", err)
	}
	if repo.order.PaymentStatus != domain.PaymentStatusPending || repo.order.StockReduced {
		t.Fatal("pending payment must not reduce stock")
	}
	if repo.paymentNotificationCalls != 1 {
		t.Fatalf("repository calls after settlement and pending notifications = %d; want 1", repo.paymentNotificationCalls)
	}
}

func TestProcessPaymentWebhookRejectsInvalidSignature(t *testing.T) {
	repo := &orderRepositoryStub{
		order: &domain.Order{
			ExternalID:  stringPointer("INV/20261117/0001"),
			TotalAmount: 350000,
		},
	}
	service := NewOrderService(repo).(*orderService)
	service.midtrans = &midtransClient{serverKey: "key-test"}

	payload := validMidtransNotification("key-test", "INV/20261117/0001", "350000.00", "settlement")
	payload["signature_key"] = "invalid"
	if err := service.ProcessPaymentWebhook(context.Background(), payload); err == nil {
		t.Fatal("ProcessPaymentWebhook() should reject an invalid signature")
	}
	if repo.order.StockReduced {
		t.Fatal("invalid notification must not reduce stock")
	}
}

func TestProcessPaymentWebhookAcknowledgesMidtransTestNotification(t *testing.T) {
	repo := &orderRepositoryStub{
		order: &domain.Order{
			ExternalID:    stringPointer("INV-20261118-08858ea9-0da0-4966-842b-4b353701a844"),
			TotalAmount:   105000,
			PaymentStatus: domain.PaymentStatusPending,
		},
	}
	service := NewOrderService(repo).(*orderService)
	service.midtrans = &midtransClient{serverKey: "key-test"}

	payload := validMidtransNotification("key-test", "payment_notif_test_M285664080_test-id", "105000.00", "settlement")
	payload["signature_key"] = "dashboard-test-signature"
	if err := service.ProcessPaymentWebhook(context.Background(), payload); err != nil {
		t.Fatalf("ProcessPaymentWebhook(test notification) error = %v", err)
	}
	if repo.order.PaymentStatus != domain.PaymentStatusPending || repo.order.StockReduced {
		t.Fatal("Midtrans test notification must not change a real order")
	}
}

func TestUpdateTrackingNumberSetsShipped(t *testing.T) {
	orderID := uuid.New()
	repo := &orderRepositoryStub{
		order: &domain.Order{
			ID:                orderID,
			ShippingMethod:    domain.ShippingMethodShipping,
			FulfillmentStatus: domain.FulfillmentStatusProcessing,
		},
	}
	service := NewOrderService(repo).(*orderService)

	res, err := service.UpdateTrackingNumber(context.Background(), orderID.String(), domain.OrderTrackingNumberRequest{TrackingNumber: "  JP1234567890  "})
	if err != nil {
		t.Fatalf("UpdateTrackingNumber() error = %v", err)
	}
	if res.TrackingNumber == nil || *res.TrackingNumber != "JP1234567890" {
		t.Fatalf("TrackingNumber = %v, want JP1234567890", res.TrackingNumber)
	}
	if res.FulfillmentStatus != string(domain.FulfillmentStatusShipped) {
		t.Fatalf("FulfillmentStatus = %q, want %q", res.FulfillmentStatus, domain.FulfillmentStatusShipped)
	}
	if repo.order.FulfillmentStatus != domain.FulfillmentStatusShipped {
		t.Fatalf("persisted FulfillmentStatus = %q, want %q", repo.order.FulfillmentStatus, domain.FulfillmentStatusShipped)
	}
}

func TestUpdateTrackingNumberRejectsExisting(t *testing.T) {
	orderID := uuid.New()
	existing := "OLD-RESI"
	repo := &orderRepositoryStub{
		order: &domain.Order{
			ID:             orderID,
			ShippingMethod: domain.ShippingMethodShipping,
			TrackingNumber: &existing,
		},
	}
	service := NewOrderService(repo).(*orderService)

	if _, err := service.UpdateTrackingNumber(context.Background(), orderID.String(), domain.OrderTrackingNumberRequest{TrackingNumber: "NEW-RESI"}); !errors.Is(err, domain.ErrTrackingNumberAlreadySet) {
		t.Fatalf("UpdateTrackingNumber() error = %v, want ErrTrackingNumberAlreadySet", err)
	}
}

func TestUpdateTrackingNumberRejectsPickup(t *testing.T) {
	orderID := uuid.New()
	repo := &orderRepositoryStub{
		order: &domain.Order{
			ID:             orderID,
			ShippingMethod: domain.ShippingMethodPickupStore,
		},
	}
	service := NewOrderService(repo).(*orderService)

	if _, err := service.UpdateTrackingNumber(context.Background(), orderID.String(), domain.OrderTrackingNumberRequest{TrackingNumber: "JP123"}); !errors.Is(err, domain.ErrTrackingNotAllowed) {
		t.Fatalf("UpdateTrackingNumber() error = %v, want ErrTrackingNotAllowed", err)
	}
}

func TestUpdateTrackingNumberRejectsEmpty(t *testing.T) {
	orderID := uuid.New()
	repo := &orderRepositoryStub{
		order: &domain.Order{
			ID:             orderID,
			ShippingMethod: domain.ShippingMethodShipping,
		},
	}
	service := NewOrderService(repo).(*orderService)

	if _, err := service.UpdateTrackingNumber(context.Background(), orderID.String(), domain.OrderTrackingNumberRequest{TrackingNumber: "   "}); !errors.Is(err, domain.ErrTrackingNumberRequired) {
		t.Fatalf("UpdateTrackingNumber() error = %v, want ErrTrackingNumberRequired", err)
	}
}

func TestUpdateTrackingNumberRejectsUnknownOrder(t *testing.T) {
	orderID := uuid.New()
	repo := &orderRepositoryStub{}
	service := NewOrderService(repo).(*orderService)

	if _, err := service.UpdateTrackingNumber(context.Background(), orderID.String(), domain.OrderTrackingNumberRequest{TrackingNumber: "JP123"}); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Fatalf("UpdateTrackingNumber() error = %v, want ErrOrderNotFound", err)
	}
}

func validMidtransNotification(serverKey, orderID, grossAmount, transactionStatus string) map[string]interface{} {
	statusCode := "200"
	hash := sha512.Sum512([]byte(orderID + statusCode + grossAmount + serverKey))
	return map[string]interface{}{
		"order_id":           orderID,
		"status_code":        statusCode,
		"gross_amount":       grossAmount,
		"signature_key":      hex.EncodeToString(hash[:]),
		"transaction_status": transactionStatus,
	}
}

func stringPointer(value string) *string {
	return &value
}
