package handler

import (
	"strings"
	"testing"

	"ecommerce-catalog-api/domain"
)

func TestRenderShippingLabel(t *testing.T) {
	label := &domain.ShippingLabelResponse{
		OrderNumber:     "INV-20261118-001",
		CustomerName:    "Muhamad Nur Indra",
		CustomerPhone:   "081234567890",
		ShippingAddress: "Jl. Cibabat No. 123, Cimahi",
		ShippingCourier: "JNE",
		TrackingNumber:  "JX1234567890",
		TotalAmount:     200000,
		Items: []domain.ShippingLabelItem{{
			Name:     "Kaos Polos",
			Size:     "M",
			Color:    "Hitam",
			Quantity: 2,
			Price:    100000,
		}},
	}

	html, err := renderShippingLabel(label)
	if err != nil {
		t.Fatalf("renderShippingLabel() error = %v", err)
	}
	content := string(html)
	for _, expected := range []string{"INV-20261118-001", "Muhamad Nur Indra", "JX1234567890", "JNE", "Kaos Polos", "Cetak Label"} {
		if !strings.Contains(content, expected) {
			t.Fatalf("shipping label is missing %q", expected)
		}
	}
}
