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

func (r *orderRepositoryStub) ProcessPaymentNotification(_ context.Context, externalID string, amount int, status domain.PaymentStatus, paymentMethod string) (*domain.PaymentNotificationResult, error) {
	r.paymentNotificationCalls++
	if r.order.ExternalID == nil || *r.order.ExternalID != externalID || r.order.TotalAmount != amount {
		return nil, fmt.Errorf("payment notification does not match order")
	}
	settledTransition := status == domain.PaymentStatusSettled && !r.order.StockReduced
	r.order.PaymentStatus = status
	if paymentMethod != "" {
		r.order.PaymentMethod = &paymentMethod
	}
	if status == domain.PaymentStatusSettled {
		r.order.StockReduced = true
		if r.order.FulfillmentStatus == "" || r.order.FulfillmentStatus == domain.FulfillmentStatusNotApplicable {
			if r.order.ShippingMethod == domain.ShippingMethodPickupStore {
				r.order.FulfillmentStatus = domain.FulfillmentStatusReadyToPickup
			} else {
				r.order.FulfillmentStatus = domain.FulfillmentStatusProcessing
			}
		}
	}
	return &domain.PaymentNotificationResult{Order: r.order, SettledTransition: settledTransition}, nil
}

func (r *orderRepositoryStub) FindByID(_ context.Context, id uuid.UUID) (*domain.Order, error) {
	if r.order == nil || r.order.ID != id {
		return nil, domain.ErrOrderNotFound
	}
	return r.order, nil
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

func (r *orderRepositoryStub) FindByExternalIDAndEmail(_ context.Context, externalID, email string) (*domain.Order, error) {
	if r.order == nil || r.order.ExternalID == nil ||
		*r.order.ExternalID != externalID || !strings.EqualFold(r.order.CustomerEmail, email) {
		return nil, domain.ErrOrderNotFound
	}
	return r.order, nil
}

func (r *orderRepositoryStub) Update(_ context.Context, order *domain.Order) error {
	r.order = order
	return nil
}

func (r *orderRepositoryStub) UpdateShipment(_ context.Context, id uuid.UUID, target domain.FulfillmentStatus, trackingNumber string) (*domain.ShipmentUpdateResult, error) {
	if r.order == nil || r.order.ID != id {
		return nil, domain.ErrOrderNotFound
	}
	trackingSet, completed, err := domain.ValidateFulfillmentTransition(*r.order, target, trackingNumber)
	if err != nil {
		return nil, err
	}
	if trackingSet {
		trimmed := strings.TrimSpace(trackingNumber)
		r.order.TrackingNumber = &trimmed
	}
	r.order.FulfillmentStatus = target
	return &domain.ShipmentUpdateResult{
		Order:             r.order,
		TrackingNumberSet: trackingSet,
		Completed:         completed,
		NewStatus:         target,
	}, nil
}

type orderNotifierStub struct {
	events []domain.OrderEmailEvent
}

func (n *orderNotifierStub) NotifyOrderStatus(_ context.Context, _ *domain.Order, event domain.OrderEmailEvent) {
	n.events = append(n.events, event)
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

type failingRoundTripper func(*http.Request) (*http.Response, error)

func (f failingRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestProcessPaymentWebhookRejectsInvalidSignature(t *testing.T) {
	repo := &orderRepositoryStub{
		order: &domain.Order{
			ExternalID:  stringPointer("INV/20261117/0001"),
			TotalAmount: 350000,
		},
	}
	service := NewOrderService(repo).(*orderService)
	service.midtrans = &midtransClient{
		serverKey: "key-test",
		httpClient: &http.Client{Transport: failingRoundTripper(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("status API unavailable in tests")
		})},
	}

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
			PaymentStatus:     domain.PaymentStatusSettled,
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
			ID:                orderID,
			ShippingMethod:    domain.ShippingMethodShipping,
			PaymentStatus:     domain.PaymentStatusSettled,
			FulfillmentStatus: domain.FulfillmentStatusShipped,
			TrackingNumber:    &existing,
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
			PaymentStatus:  domain.PaymentStatusSettled,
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

func TestProcessPaymentWebhookSendsPaidEmailOnce(t *testing.T) {
	repo := &orderRepositoryStub{
		order: &domain.Order{
			ID:                uuid.New(),
			ExternalID:        stringPointer("INV/20261117/0001"),
			TotalAmount:       350000,
			PaymentStatus:     domain.PaymentStatusPending,
			ShippingMethod:    domain.ShippingMethodShipping,
			FulfillmentStatus: domain.FulfillmentStatusNotApplicable,
			CustomerEmail:     "buyer@example.com",
		},
	}
	notifier := &orderNotifierStub{}
	service := NewOrderService(repo, notifier).(*orderService)
	service.midtrans = &midtransClient{serverKey: "key-test"}

	payload := validMidtransNotification("key-test", "INV/20261117/0001", "350000.00", "settlement")
	if err := service.ProcessPaymentWebhook(context.Background(), payload); err != nil {
		t.Fatalf("ProcessPaymentWebhook() error = %v", err)
	}
	if len(notifier.events) != 1 || notifier.events[0] != domain.OrderEmailPaymentSettled {
		t.Fatalf("notifier events = %v; want one PAYMENT_SETTLED", notifier.events)
	}

	if err := service.ProcessPaymentWebhook(context.Background(), payload); err != nil {
		t.Fatalf("ProcessPaymentWebhook(repeat) error = %v", err)
	}
	if len(notifier.events) != 1 {
		t.Fatalf("notifier events after repeated settlement = %v; want exactly one email", notifier.events)
	}
}

func TestUpdateTrackingNumberSendsShippedEmail(t *testing.T) {
	orderID := uuid.New()
	repo := &orderRepositoryStub{
		order: &domain.Order{
			ID:                orderID,
			ShippingMethod:    domain.ShippingMethodShipping,
			PaymentStatus:     domain.PaymentStatusSettled,
			FulfillmentStatus: domain.FulfillmentStatusProcessing,
			CustomerEmail:     "buyer@example.com",
		},
	}
	notifier := &orderNotifierStub{}
	service := NewOrderService(repo, notifier).(*orderService)

	if _, err := service.UpdateTrackingNumber(context.Background(), orderID.String(), domain.OrderTrackingNumberRequest{TrackingNumber: "JX123"}); err != nil {
		t.Fatalf("UpdateTrackingNumber() error = %v", err)
	}
	if len(notifier.events) != 1 || notifier.events[0] != domain.OrderEmailShipped {
		t.Fatalf("notifier events = %v; want one SHIPPED email", notifier.events)
	}
}

func TestUpdateShipmentSendsShippedAndDeliveredEmails(t *testing.T) {
	orderID := uuid.New()
	repo := &orderRepositoryStub{
		order: &domain.Order{
			ID:                orderID,
			ShippingMethod:    domain.ShippingMethodShipping,
			PaymentStatus:     domain.PaymentStatusSettled,
			FulfillmentStatus: domain.FulfillmentStatusProcessing,
			CustomerEmail:     "buyer@example.com",
		},
	}
	notifier := &orderNotifierStub{}
	service := NewOrderService(repo, notifier).(*orderService)

	shipped, err := service.UpdateShipment(context.Background(), orderID.String(), domain.OrderShipmentRequest{
		Status:         "shipped",
		TrackingNumber: "  JX1234567890  ",
	})
	if err != nil {
		t.Fatalf("UpdateShipment(SHIPPED) error = %v", err)
	}
	if shipped.TrackingNumber == nil || *shipped.TrackingNumber != "JX1234567890" {
		t.Fatalf("tracking number = %v; want trimmed JX1234567890", shipped.TrackingNumber)
	}
	if shipped.FulfillmentStatus != string(domain.FulfillmentStatusShipped) {
		t.Fatalf("fulfillment status = %q; want SHIPPED", shipped.FulfillmentStatus)
	}

	delivered, err := service.UpdateShipment(context.Background(), orderID.String(), domain.OrderShipmentRequest{Status: "DELIVERED"})
	if err != nil {
		t.Fatalf("UpdateShipment(DELIVERED) error = %v", err)
	}
	if delivered.FulfillmentStatus != string(domain.FulfillmentStatusDelivered) {
		t.Fatalf("fulfillment status = %q; want DELIVERED", delivered.FulfillmentStatus)
	}
	wantEvents := []domain.OrderEmailEvent{domain.OrderEmailShipped, domain.OrderEmailDelivered}
	if len(notifier.events) != len(wantEvents) {
		t.Fatalf("notifier events = %v; want %v", notifier.events, wantEvents)
	}
	for index := range wantEvents {
		if notifier.events[index] != wantEvents[index] {
			t.Fatalf("notifier events = %v; want %v", notifier.events, wantEvents)
		}
	}
}

func TestUpdateShipmentPickupFlow(t *testing.T) {
	orderID := uuid.New()
	repo := &orderRepositoryStub{
		order: &domain.Order{
			ID:                orderID,
			ShippingMethod:    domain.ShippingMethodPickupStore,
			PaymentStatus:     domain.PaymentStatusSettled,
			FulfillmentStatus: domain.FulfillmentStatusReadyToPickup,
			CustomerEmail:     "buyer@example.com",
		},
	}
	notifier := &orderNotifierStub{}
	service := NewOrderService(repo, notifier).(*orderService)

	response, err := service.UpdateShipment(context.Background(), orderID.String(), domain.OrderShipmentRequest{Status: "PICKED_UP"})
	if err != nil {
		t.Fatalf("UpdateShipment(PICKED_UP) error = %v", err)
	}
	if response.FulfillmentStatus != string(domain.FulfillmentStatusPickedUp) {
		t.Fatalf("fulfillment status = %q; want PICKED_UP", response.FulfillmentStatus)
	}
	if len(notifier.events) != 1 || notifier.events[0] != domain.OrderEmailPickedUp {
		t.Fatalf("notifier events = %v; want one PICKED_UP email", notifier.events)
	}
}

func TestUpdateShipmentRejectsInvalidTransitions(t *testing.T) {
	orderID := uuid.New()
	repo := &orderRepositoryStub{
		order: &domain.Order{
			ID:                orderID,
			ShippingMethod:    domain.ShippingMethodShipping,
			PaymentStatus:     domain.PaymentStatusSettled,
			FulfillmentStatus: domain.FulfillmentStatusProcessing,
		},
	}
	service := NewOrderService(repo).(*orderService)

	if _, err := service.UpdateShipment(context.Background(), orderID.String(), domain.OrderShipmentRequest{Status: "DELIVERED"}); !errors.Is(err, domain.ErrInvalidFulfillmentTransition) {
		t.Fatalf("UpdateShipment(PROCESSING -> DELIVERED) error = %v; want ErrInvalidFulfillmentTransition", err)
	}
	if _, err := service.UpdateShipment(context.Background(), orderID.String(), domain.OrderShipmentRequest{Status: "SHIPPED"}); !errors.Is(err, domain.ErrTrackingNumberRequired) {
		t.Fatalf("UpdateShipment(SHIPPED without tracking) error = %v; want ErrTrackingNumberRequired", err)
	}
}

func TestUpdateShipmentRequiresSettledPayment(t *testing.T) {
	orderID := uuid.New()
	repo := &orderRepositoryStub{
		order: &domain.Order{
			ID:                orderID,
			ShippingMethod:    domain.ShippingMethodShipping,
			PaymentStatus:     domain.PaymentStatusPending,
			FulfillmentStatus: domain.FulfillmentStatusProcessing,
		},
	}
	service := NewOrderService(repo).(*orderService)

	if _, err := service.UpdateShipment(context.Background(), orderID.String(), domain.OrderShipmentRequest{Status: "SHIPPED", TrackingNumber: "JX1"}); !errors.Is(err, domain.ErrFulfillmentNotPaid) {
		t.Fatalf("UpdateShipment(unpaid) error = %v; want ErrFulfillmentNotPaid", err)
	}
}

func TestTrackOrderReturnsSafeTrackingResponse(t *testing.T) {
	orderID := uuid.New()
	variantID := uuid.New()
	externalID := "INV-20261205-TRACK001"
	email := "tryjust212@gmail.com"
	address := "Jl. Cibabat No. 123, Cimahi"
	courier := "JNE"
	tracking := "JX123456789ID"
	order := &domain.Order{
		ID:                orderID,
		ExternalID:        &externalID,
		CustomerEmail:     email,
		CustomerName:      "Try Just",
		ShippingMethod:    domain.ShippingMethodShipping,
		ShippingAddress:   &address,
		ShippingCourier:   &courier,
		TrackingNumber:    &tracking,
		TotalAmount:       350000,
		PaymentStatus:     domain.PaymentStatusSettled,
		FulfillmentStatus: domain.FulfillmentStatusShipped,
		CreatedAt:         time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC),
		UpdatedAt:         time.Date(2026, 12, 5, 11, 0, 0, 0, time.UTC),
		Items: []domain.OrderItem{{
			ProductVariantID: variantID,
			Quantity:         1,
			PriceAtPurchase:  350000,
			ProductVariant: &domain.ProductVariant{
				Size:  "L",
				Color: stringPointer("Black"),
				Product: &domain.Product{
					Title: "Jaket Outdoor Waterproof",
				},
			},
		}},
	}
	service := NewOrderService(&orderRepositoryStub{order: order}).(*orderService)

	res, err := service.TrackOrder(context.Background(), "  "+externalID+"  ", "  TRYJUST212@GMAIL.COM  ")
	if err != nil {
		t.Fatalf("TrackOrder() error = %v", err)
	}
	if res.ExternalID != externalID || res.CustomerName != "Try Just" {
		t.Fatalf("unexpected tracking identity: %+v", res)
	}
	if res.StatusLabel != "Pesanan dalam pengiriman" || res.TrackingNumber != tracking || res.ShippingCourier != courier {
		t.Fatalf("unexpected tracking status: %+v", res)
	}
	if res.ShippingAddress != address || res.TotalAmount != 350000 {
		t.Fatalf("unexpected tracking details: %+v", res)
	}
	if len(res.Items) != 1 || res.Items[0].Name != "Jaket Outdoor Waterproof" ||
		res.Items[0].Size != "L" || res.Items[0].Color != "Black" ||
		res.Items[0].Quantity != 1 || res.Items[0].Price != 350000 {
		t.Fatalf("unexpected tracking items: %+v", res.Items)
	}
}

func TestTrackOrderRejectsMissingOrMismatchedCredentials(t *testing.T) {
	externalID := "INV-20261205-TRACK001"
	order := &domain.Order{ExternalID: &externalID, CustomerEmail: "tryjust212@gmail.com"}
	service := NewOrderService(&orderRepositoryStub{order: order}).(*orderService)

	if _, err := service.TrackOrder(context.Background(), "", "tryjust212@gmail.com"); !errors.Is(err, domain.ErrTrackingCredentialsRequired) {
		t.Fatalf("TrackOrder(no externalId) error = %v; want ErrTrackingCredentialsRequired", err)
	}
	if _, err := service.TrackOrder(context.Background(), externalID, ""); !errors.Is(err, domain.ErrTrackingCredentialsRequired) {
		t.Fatalf("TrackOrder(no email) error = %v; want ErrTrackingCredentialsRequired", err)
	}
	if _, err := service.TrackOrder(context.Background(), externalID, "other@example.com"); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Fatalf("TrackOrder(wrong email) error = %v; want ErrOrderNotFound", err)
	}
}

func TestTrackingStatusLabel(t *testing.T) {
	tests := []struct {
		name              string
		paymentStatus     domain.PaymentStatus
		fulfillmentStatus domain.FulfillmentStatus
		want              string
	}{
		{"pending", domain.PaymentStatusPending, domain.FulfillmentStatusNotApplicable, "Menunggu pembayaran"},
		{"settled", domain.PaymentStatusSettled, domain.FulfillmentStatusNotApplicable, "Pembayaran diterima"},
		{"processing", domain.PaymentStatusSettled, domain.FulfillmentStatusProcessing, "Pesanan sedang diproses"},
		{"ready pickup", domain.PaymentStatusSettled, domain.FulfillmentStatusReadyToPickup, "Pesanan siap diambil di toko"},
		{"shipped", domain.PaymentStatusSettled, domain.FulfillmentStatusShipped, "Pesanan dalam pengiriman"},
		{"delivered", domain.PaymentStatusSettled, domain.FulfillmentStatusDelivered, "Pesanan telah diterima"},
		{"picked up", domain.PaymentStatusSettled, domain.FulfillmentStatusPickedUp, "Pesanan telah diambil di toko"},
		{"expired", domain.PaymentStatusExpired, domain.FulfillmentStatusNotApplicable, "Pembayaran kadaluarsa"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := trackingStatusLabel(&domain.Order{
				PaymentStatus:     tt.paymentStatus,
				FulfillmentStatus: tt.fulfillmentStatus,
			})
			if got != tt.want {
				t.Fatalf("trackingStatusLabel() = %q; want %q", got, tt.want)
			}
		})
	}
}

func TestGetShippingLabel(t *testing.T) {
	orderID := uuid.New()
	variantID := uuid.New()
	address := "Jl. Cibabat No. 123, Cimahi"
	courier := "JNE"
	tracking := "JX1234567890"
	order := &domain.Order{
		ID:              orderID,
		ExternalID:      stringPointer("INV-20261118-001"),
		CustomerName:    "Muhamad Nur Indra",
		CustomerPhone:   "081234567890",
		ShippingAddress: &address,
		ShippingMethod:  domain.ShippingMethodShipping,
		ShippingCourier: &courier,
		TrackingNumber:  &tracking,
		TotalAmount:     200000,
		PaymentStatus:   domain.PaymentStatusSettled,
		Items: []domain.OrderItem{{
			ProductVariantID: variantID,
			Quantity:         2,
			PriceAtPurchase:  100000,
			ProductVariant: &domain.ProductVariant{
				Size:  "M",
				Color: stringPointer("Hitam"),
				Product: &domain.Product{
					Title: "Kaos Polos",
				},
			},
		}},
	}
	repo := &orderRepositoryStub{order: order}
	service := NewOrderService(repo).(*orderService)

	label, err := service.GetShippingLabel(context.Background(), orderID.String())
	if err != nil {
		t.Fatalf("GetShippingLabel() error = %v", err)
	}
	if label.OrderNumber != "INV-20261118-001" || label.TrackingNumber != tracking || label.ShippingCourier != courier {
		t.Fatalf("unexpected label data: %+v", label)
	}
	if len(label.Items) != 1 || label.Items[0].Name != "Kaos Polos" || label.Items[0].Quantity != 2 {
		t.Fatalf("unexpected label items: %+v", label.Items)
	}
}

func TestGetShippingLabelRejectsPickupAndMissingTracking(t *testing.T) {
	orderID := uuid.New()
	repo := &orderRepositoryStub{
		order: &domain.Order{
			ID:             orderID,
			ShippingMethod: domain.ShippingMethodPickupStore,
		},
	}
	service := NewOrderService(repo).(*orderService)

	if _, err := service.GetShippingLabel(context.Background(), orderID.String()); !errors.Is(err, domain.ErrShippingLabelOnlyForShipping) {
		t.Fatalf("GetShippingLabel(pickup) error = %v; want ErrShippingLabelOnlyForShipping", err)
	}

	repo.order.ShippingMethod = domain.ShippingMethodShipping
	if _, err := service.GetShippingLabel(context.Background(), orderID.String()); !errors.Is(err, domain.ErrShippingLabelTrackingRequired) {
		t.Fatalf("GetShippingLabel(no tracking) error = %v; want ErrShippingLabelTrackingRequired", err)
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
