package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"ecommerce-catalog-api/domain"

	"github.com/gofiber/fiber/v2"
)

type trackingOrderServiceStub struct {
	domain.OrderService
	result *domain.OrderTrackingResponse
	err    error
}

func (s *trackingOrderServiceStub) TrackOrder(context.Context, string, string) (*domain.OrderTrackingResponse, error) {
	return s.result, s.err
}

func TestTrackOrderHandler(t *testing.T) {
	tests := []struct {
		name       string
		stub       *trackingOrderServiceStub
		wantStatus int
	}{
		{
			name: "success",
			stub: &trackingOrderServiceStub{result: &domain.OrderTrackingResponse{
				ExternalID:  "INV-1",
				StatusLabel: "Pesanan sedang diproses",
			}},
			wantStatus: fiber.StatusOK,
		},
		{
			name:       "missing credentials",
			stub:       &trackingOrderServiceStub{err: domain.ErrTrackingCredentialsRequired},
			wantStatus: fiber.StatusBadRequest,
		},
		{
			name:       "wrong credentials",
			stub:       &trackingOrderServiceStub{err: domain.ErrOrderNotFound},
			wantStatus: fiber.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := fiber.New()
			app.Get("/api/v1/orders/track", NewOrderHandler(tt.stub).TrackOrder)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/orders/track?externalId=INV-1&email=buyer%40example.com", nil)
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("app.Test() error = %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d; want %d", resp.StatusCode, tt.wantStatus)
			}
		})
	}
}
