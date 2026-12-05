package domain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

type ShippingMethod string

const (
	ShippingMethodPickupStore ShippingMethod = "PICKUP_STORE"
	ShippingMethodShipping    ShippingMethod = "SHIPPING"
)

type PaymentStatus string

const (
	PaymentStatusPending PaymentStatus = "PENDING"
	PaymentStatusSettled PaymentStatus = "SETTLEMENT"
	PaymentStatusExpired PaymentStatus = "EXPIRED"
	PaymentStatusCancel  PaymentStatus = "CANCEL"
	PaymentStatusFailed  PaymentStatus = "FAILED"
)

type FulfillmentStatus string

const (
	FulfillmentStatusNotApplicable FulfillmentStatus = "NOT_APPLICABLE"
	FulfillmentStatusProcessing    FulfillmentStatus = "PROCESSING"
	FulfillmentStatusReadyToPickup FulfillmentStatus = "READY_TO_PICKUP"
	FulfillmentStatusPickedUp      FulfillmentStatus = "PICKED_UP"
	FulfillmentStatusShipped       FulfillmentStatus = "SHIPPED"
	FulfillmentStatusDelivered     FulfillmentStatus = "DELIVERED"
)

type Order struct {
	ID                uuid.UUID         `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	UserID            *uuid.UUID        `json:"userId,omitempty" gorm:"type:uuid;default:null"`
	User              *User             `json:"user,omitempty" gorm:"foreignKey:UserID;references:ID"`
	CustomerName      string            `json:"customerName" gorm:"type:varchar(255);not null"`
	CustomerEmail     string            `json:"customerEmail" gorm:"type:varchar(255);not null"`
	CustomerPhone     string            `json:"customerPhone" gorm:"type:varchar(50);not null"`
	ShippingAddress   *string           `json:"shippingAddress,omitempty" gorm:"type:text"`
	ShippingMethod    ShippingMethod    `json:"shippingMethod" gorm:"type:shipping_method_enum;not null"`
	ShippingCourier   *string           `json:"shippingCourier,omitempty" gorm:"type:varchar(100)"`
	TrackingNumber    *string           `json:"trackingNumber,omitempty" gorm:"type:varchar(100)"`
	TotalAmount       int               `json:"totalAmount" gorm:"not null"`
	PaymentStatus     PaymentStatus     `json:"paymentStatus" gorm:"type:payment_status_enum;not null;default:'PENDING'"`
	PaymentMethod     *string           `json:"paymentMethod,omitempty" gorm:"type:varchar(100)"`
	SnapToken         *string           `json:"snapToken,omitempty" gorm:"type:varchar(255)"`
	SnapRedirectUrl   *string           `json:"snapRedirectUrl,omitempty" gorm:"type:text"`
	ExternalID        *string           `json:"externalId,omitempty" gorm:"type:varchar(255);unique"`
	StockReduced      bool              `json:"stockReduced" gorm:"default:false"`
	FulfillmentStatus FulfillmentStatus `json:"fulfillmentStatus" gorm:"type:fulfillment_status_enum;not null;default:'NOT_APPLICABLE'"`
	CreatedAt         time.Time         `json:"createdAt" gorm:"autoCreateTime"`
	UpdatedAt         time.Time         `json:"updatedAt" gorm:"autoUpdateTime"`
	Items             []OrderItem       `json:"items,omitempty" gorm:"foreignKey:OrderID;references:ID;constraint:OnDelete:CASCADE"`
}

type OrderItem struct {
	ID               uuid.UUID              `json:"id" gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	OrderID          uuid.UUID              `json:"orderId" gorm:"type:uuid;not null"`
	Order            *Order                 `json:"order,omitempty" gorm:"foreignKey:OrderID;references:ID"`
	ProductVariantID uuid.UUID              `json:"productVariantId" gorm:"type:uuid;not null"`
	ProductVariant   *ProductVariant        `json:"productVariant,omitempty" gorm:"foreignKey:ProductVariantID;references:ID"`
	Quantity         int                    `json:"quantity" gorm:"not null"`
	PriceAtPurchase  int                    `json:"priceAtPurchase" gorm:"not null"`
	VariantSnapshot  map[string]interface{} `json:"variantSnapshot,omitempty" gorm:"type:jsonb;serializer:json"`
}

// Order request/response DTOs

type OrderItemRequest struct {
	ProductVariantID string `json:"productVariantId"`
	VariantID        string `json:"variantId,omitempty"` // Alias untuk kompatibilitas
	Quantity         int    `json:"quantity"`
	PriceAtPurchase  int    `json:"priceAtPurchase,omitempty"`
}

type OrderRequest struct {
	UserID          string             `json:"userId,omitempty"`
	CustomerName    string             `json:"customerName"`
	CustomerEmail   string             `json:"customerEmail"`
	CustomerPhone   string             `json:"customerPhone"`
	DeliveryType    string             `json:"deliveryType,omitempty"`
	ShippingMethod  string             `json:"shippingMethod"`
	ShippingCourier string             `json:"shippingCourier,omitempty"`
	ShippingAddress string             `json:"shippingAddress,omitempty"`
	StoreLocation   string             `json:"storeLocation,omitempty"`
	ShippingCost    int                `json:"shippingCost,omitempty"`
	TotalAmount     int                `json:"totalAmount,omitempty"`
	Items           []OrderItemRequest `json:"items"`
}

type OrderShipmentRequest struct {
	TrackingNumber string `json:"trackingNumber,omitempty"`
	Status         string `json:"status"`
}

type OrderTrackingNumberRequest struct {
	TrackingNumber string `json:"trackingNumber"`
}

var (
	ErrOrderNotFound                 = errors.New("order not found")
	ErrTrackingNumberRequired        = errors.New("tracking number is required")
	ErrTrackingNumberAlreadySet      = errors.New("order already has a tracking number")
	ErrTrackingNotAllowed            = errors.New("tracking number only applies to shipping orders")
	ErrShipmentStatusRequired        = errors.New("shipment status is required")
	ErrInvalidFulfillmentTransition  = errors.New("invalid fulfillment status transition")
	ErrFulfillmentNotPaid            = errors.New("order payment is not settled")
	ErrShippingLabelOnlyForShipping  = errors.New("shipping labels are only available for shipping orders")
	ErrShippingLabelTrackingRequired = errors.New("tracking number is required before printing a shipping label")
	ErrTrackingCredentialsRequired   = errors.New("externalId and email are required")
)

// OrderEmailEvent adalah momen status order yang memicu notifikasi email.
type OrderEmailEvent string

const (
	OrderEmailPaymentSettled OrderEmailEvent = "PAYMENT_SETTLED"
	OrderEmailShipped        OrderEmailEvent = "SHIPPED"
	OrderEmailDelivered      OrderEmailEvent = "DELIVERED"
	OrderEmailPickedUp       OrderEmailEvent = "PICKED_UP"
)

// OrderNotifier mengirim notifikasi status order secara non-blocking.
type OrderNotifier interface {
	NotifyOrderStatus(ctx context.Context, order *Order, event OrderEmailEvent)
}

// PaymentNotificationResult membawa order yang terpengaruh dan menandai apakah
// pembayaran baru saja bertransisi menjadi SETTLEMENT pada pemanggilan ini.
type PaymentNotificationResult struct {
	Order             *Order
	SettledTransition bool
}

// ShipmentUpdateResult menandai perubahan yang terjadi pada satu transisi
// fulfillment sehingga service tahu kapan harus mengirim email.
type ShipmentUpdateResult struct {
	Order             *Order
	TrackingNumberSet bool
	Completed         bool
	NewStatus         FulfillmentStatus
}

// ValidateFulfillmentTransition memvalidasi state machine fulfillment dan
// mengembalikan apakah tracking number baru diset serta apakah order selesai.
func ValidateFulfillmentTransition(order Order, target FulfillmentStatus, trackingNumber string) (bool, bool, error) {
	trackingNumber = strings.TrimSpace(trackingNumber)
	if target == "" {
		return false, false, ErrShipmentStatusRequired
	}
	if order.PaymentStatus != PaymentStatusSettled {
		return false, false, fmt.Errorf("%w: order %s is %s", ErrFulfillmentNotPaid, order.ID, order.PaymentStatus)
	}

	invalid := func() error {
		return fmt.Errorf("%w: cannot move from %q to %q", ErrInvalidFulfillmentTransition, order.FulfillmentStatus, target)
	}

	switch order.ShippingMethod {
	case ShippingMethodShipping:
		switch target {
		case FulfillmentStatusShipped:
			if trackingNumber == "" {
				return false, false, ErrTrackingNumberRequired
			}
			if utf8.RuneCountInString(trackingNumber) > 100 {
				return false, false, fmt.Errorf("tracking number must not exceed 100 characters")
			}
			if order.TrackingNumber != nil && strings.TrimSpace(*order.TrackingNumber) != "" {
				return false, false, ErrTrackingNumberAlreadySet
			}
			switch order.FulfillmentStatus {
			case "", FulfillmentStatusNotApplicable, FulfillmentStatusProcessing, FulfillmentStatusShipped:
				return true, false, nil
			default:
				return false, false, invalid()
			}
		case FulfillmentStatusDelivered:
			if order.FulfillmentStatus != FulfillmentStatusShipped {
				return false, false, invalid()
			}
			return false, true, nil
		default:
			return false, false, invalid()
		}
	case ShippingMethodPickupStore:
		switch target {
		case FulfillmentStatusShipped:
			return false, false, ErrTrackingNotAllowed
		case FulfillmentStatusReadyToPickup:
			switch order.FulfillmentStatus {
			case "", FulfillmentStatusNotApplicable, FulfillmentStatusProcessing:
				return false, false, nil
			default:
				return false, false, invalid()
			}
		case FulfillmentStatusPickedUp:
			if order.FulfillmentStatus != FulfillmentStatusReadyToPickup {
				return false, false, invalid()
			}
			return false, true, nil
		default:
			return false, false, invalid()
		}
	default:
		return false, false, invalid()
	}
}

type OrderResponse struct {
	ID                uuid.UUID   `json:"id"`
	ExternalID        *string     `json:"externalId,omitempty"`
	UserID            *uuid.UUID  `json:"userId,omitempty"`
	CustomerName      string      `json:"customerName"`
	CustomerEmail     string      `json:"customerEmail"`
	CustomerPhone     string      `json:"customerPhone"`
	ShippingAddress   *string     `json:"shippingAddress,omitempty"`
	ShippingMethod    string      `json:"shippingMethod"`
	ShippingCourier   *string     `json:"shippingCourier,omitempty"`
	TrackingNumber    *string     `json:"trackingNumber,omitempty"`
	TotalAmount       int         `json:"totalAmount"`
	PaymentStatus     string      `json:"paymentStatus"`
	PaymentMethod     *string     `json:"paymentMethod,omitempty"`
	StockReduced      bool        `json:"stockReduced"`
	FulfillmentStatus string      `json:"fulfillmentStatus"`
	SnapToken         *string     `json:"snapToken,omitempty"`
	SnapRedirectUrl   *string     `json:"snapRedirectUrl,omitempty"`
	CreatedAt         string      `json:"createdAt"`
	UpdatedAt         string      `json:"updatedAt"`
	Items             []OrderItem `json:"items,omitempty"`
}

type ShippingLabelItem struct {
	Name     string `json:"name"`
	Size     string `json:"size,omitempty"`
	Color    string `json:"color,omitempty"`
	Quantity int    `json:"quantity"`
	Price    int    `json:"price"`
}

type ShippingLabelResponse struct {
	OrderNumber     string              `json:"orderNumber"`
	CustomerName    string              `json:"customerName"`
	CustomerPhone   string              `json:"customerPhone"`
	ShippingAddress string              `json:"shippingAddress"`
	ShippingCourier string              `json:"shippingCourier"`
	TrackingNumber  string              `json:"trackingNumber"`
	TotalAmount     int                 `json:"totalAmount"`
	CreatedAt       string              `json:"createdAt"`
	Items           []ShippingLabelItem `json:"items"`
}

type OrderTrackingItem struct {
	Name     string `json:"name"`
	Size     string `json:"size,omitempty"`
	Color    string `json:"color,omitempty"`
	Quantity int    `json:"quantity"`
	Price    int    `json:"price"`
}

type OrderTrackingResponse struct {
	ExternalID        string              `json:"externalId"`
	CustomerName      string              `json:"customerName"`
	ShippingMethod    string              `json:"shippingMethod"`
	ShippingCourier   string              `json:"shippingCourier,omitempty"`
	ShippingAddress   string              `json:"shippingAddress,omitempty"`
	TrackingNumber    string              `json:"trackingNumber,omitempty"`
	TotalAmount       int                 `json:"totalAmount"`
	PaymentStatus     string              `json:"paymentStatus"`
	FulfillmentStatus string              `json:"fulfillmentStatus"`
	StatusLabel       string              `json:"statusLabel"`
	CreatedAt         string              `json:"createdAt"`
	UpdatedAt         string              `json:"updatedAt"`
	Items             []OrderTrackingItem `json:"items"`
}

type OrderRepository interface {
	CreateWithItems(ctx context.Context, order *Order, items []*OrderItem) error
	ProcessPaymentNotification(ctx context.Context, externalID string, amount int, status PaymentStatus, paymentMethod string) (*PaymentNotificationResult, error)
	FindAll(ctx context.Context) ([]Order, error)
	FindByID(ctx context.Context, id uuid.UUID) (*Order, error)
	FindByUserID(ctx context.Context, userID uuid.UUID) ([]Order, error)
	FindByExternalIDAndEmail(ctx context.Context, externalID, email string) (*Order, error)
	Update(ctx context.Context, order *Order) error
	UpdateShipment(ctx context.Context, id uuid.UUID, target FulfillmentStatus, trackingNumber string) (*ShipmentUpdateResult, error)
}

type OrderService interface {
	CreateOrder(ctx context.Context, req OrderRequest) (*OrderResponse, error)
	GetOrders(ctx context.Context, userID string) ([]OrderResponse, error)
	GetAllOrders(ctx context.Context) ([]OrderResponse, error)
	GetOrderByID(ctx context.Context, id string) (*OrderResponse, error)
	TrackOrder(ctx context.Context, externalID, email string) (*OrderTrackingResponse, error)
	UpdateShipment(ctx context.Context, orderID string, req OrderShipmentRequest) (*OrderResponse, error)
	UpdateTrackingNumber(ctx context.Context, orderID string, req OrderTrackingNumberRequest) (*OrderResponse, error)
	GetShippingLabel(ctx context.Context, orderID string) (*ShippingLabelResponse, error)
	ProcessPaymentWebhook(ctx context.Context, payload map[string]interface{}) error
}
