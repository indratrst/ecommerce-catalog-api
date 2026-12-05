package handler

import (
	"bytes"
	"ecommerce-catalog-api/domain"
	"ecommerce-catalog-api/pkg/response"
	"encoding/json"
	"errors"
	"fmt"
	"log"

	"github.com/gofiber/fiber/v2"
)

type OrderHandler struct {
	service domain.OrderService
}

func NewOrderHandler(service domain.OrderService) *OrderHandler {
	return &OrderHandler{service: service}
}

func (h *OrderHandler) CreateOrder(c *fiber.Ctx) error {
	var req domain.OrderRequest
	log.Println("===> 1. Hit Endpoint Checkout Order")
	if err := c.BodyParser(&req); err != nil {
		log.Printf("[ERROR] Body Parser: %v", err)
		return response.Error(c, fiber.StatusBadRequest, "Invalid request body", err.Error())
	}
	req.UserID = ""
	if userID, ok := c.Locals("user_id").(string); ok && userID != "" {
		req.UserID = userID
	}
	res, err := h.service.CreateOrder(c.UserContext(), req)
	if err != nil {
		log.Printf("[ERROR] Service CreateOrder: %v", err)
		return response.Error(c, fiber.StatusBadRequest, err.Error(), nil)
	}
	log.Println("===> 4. Berhasil Simpan ke Database!")
	return response.Success(c, fiber.StatusCreated, "Order created successfully", res)
}

func (h *OrderHandler) GetOrders(c *fiber.Ctx) error {
	userID, ok := c.Locals("user_id").(string)
	if !ok || userID == "" {
		return response.Error(c, fiber.StatusUnauthorized, "User not authenticated", nil)
	}

	role, _ := c.Locals("role").(string)
	var res []domain.OrderResponse
	var err error
	if role == string(domain.RoleAdmin) || role == string(domain.RoleSuperuser) {
		res, err = h.service.GetAllOrders(c.UserContext())
	} else {
		res, err = h.service.GetOrders(c.UserContext(), userID)
	}
	if err != nil {
		return response.Error(c, fiber.StatusInternalServerError, err.Error(), nil)
	}

	return response.Success(c, fiber.StatusOK, "Orders retrieved successfully", res)
}

// TrackOrder memungkinkan pembeli tamu melacak order dengan externalId dan
// email tanpa JWT. Semua ketidakcocokan data menghasilkan respons 404 generik.
func (h *OrderHandler) TrackOrder(c *fiber.Ctx) error {
	res, err := h.service.TrackOrder(c.UserContext(), c.Query("externalId"), c.Query("email"))
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrTrackingCredentialsRequired):
			return response.Error(c, fiber.StatusBadRequest, err.Error(), nil)
		case errors.Is(err, domain.ErrOrderNotFound):
			return response.Error(c, fiber.StatusNotFound, "Pesanan tidak ditemukan", nil)
		default:
			log.Printf("[ERROR] TrackOrder: %v", err)
			return response.Error(c, fiber.StatusInternalServerError, "Gagal melacak pesanan", nil)
		}
	}
	return response.Success(c, fiber.StatusOK, "Order tracked successfully", res)
}

func (h *OrderHandler) GetOrderByID(c *fiber.Ctx) error {
	orderID := c.Params("id")
	res, err := h.service.GetOrderByID(c.UserContext(), orderID)
	if err != nil {
		return response.Error(c, fiber.StatusNotFound, "Order not found", err.Error())
	}
	role, _ := c.Locals("role").(string)
	userID, _ := c.Locals("user_id").(string)
	if role != string(domain.RoleAdmin) && role != string(domain.RoleSuperuser) &&
		(res.UserID == nil || res.UserID.String() != userID) {
		return response.Error(c, fiber.StatusForbidden, "Akses ditolak", nil)
	}

	return response.Success(c, fiber.StatusOK, "Order retrieved successfully", res)
}

func (h *OrderHandler) UpdateShipment(c *fiber.Ctx) error {
	orderID := c.Params("id")
	var req domain.OrderShipmentRequest
	if err := c.BodyParser(&req); err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid request body", err.Error())
	}

	res, err := h.service.UpdateShipment(c.UserContext(), orderID, req)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrOrderNotFound):
			return response.Error(c, fiber.StatusNotFound, err.Error(), nil)
		case errors.Is(err, domain.ErrTrackingNumberAlreadySet),
			errors.Is(err, domain.ErrInvalidFulfillmentTransition):
			return response.Error(c, fiber.StatusConflict, err.Error(), nil)
		default:
			return response.Error(c, fiber.StatusBadRequest, err.Error(), nil)
		}
	}

	return response.Success(c, fiber.StatusOK, "Shipment updated successfully", res)
}

func (h *OrderHandler) UpdateTrackingNumber(c *fiber.Ctx) error {
	orderID := c.Params("id")
	var req domain.OrderTrackingNumberRequest
	if err := c.BodyParser(&req); err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid request body", err.Error())
	}

	res, err := h.service.UpdateTrackingNumber(c.UserContext(), orderID, req)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrOrderNotFound):
			return response.Error(c, fiber.StatusNotFound, err.Error(), nil)
		case errors.Is(err, domain.ErrTrackingNumberAlreadySet):
			return response.Error(c, fiber.StatusConflict, err.Error(), nil)
		case errors.Is(err, domain.ErrTrackingNumberRequired), errors.Is(err, domain.ErrTrackingNotAllowed):
			return response.Error(c, fiber.StatusBadRequest, err.Error(), nil)
		default:
			return response.Error(c, fiber.StatusBadRequest, err.Error(), nil)
		}
	}

	return response.Success(c, fiber.StatusOK, "Tracking number updated successfully", res)
}

func (h *OrderHandler) ProcessPaymentWebhook(c *fiber.Ctx) error {
	payload, err := parsePaymentWebhookPayload(c.Body())
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Invalid webhook payload", err.Error())
	}

	if err := h.service.ProcessPaymentWebhook(c.UserContext(), payload); err != nil {
		log.Printf("[ERROR] Midtrans payment notification rejected: %v", err)
		return response.Error(c, fiber.StatusBadRequest, err.Error(), nil)
	}

	return response.Success(c, fiber.StatusOK, "Webhook processed successfully", nil)
}

func parsePaymentWebhookPayload(body []byte) (map[string]interface{}, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, fmt.Errorf("request body is empty; expected a Midtrans JSON notification")
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	if payload == nil {
		return nil, fiber.ErrBadRequest
	}
	return payload, nil
}
