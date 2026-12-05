package handler

import (
	"bytes"
	"ecommerce-catalog-api/domain"
	"ecommerce-catalog-api/pkg/response"
	"errors"
	"html/template"

	"github.com/gofiber/fiber/v2"
)

var shippingLabelTemplate = template.Must(template.New("shipping-label").Parse(`<!DOCTYPE html>
<html lang="id">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Label Pengiriman {{.OrderNumber}}</title>
  <style>
    * { box-sizing: border-box; }
    body { font-family: Arial, Helvetica, sans-serif; color: #111827; margin: 0; padding: 24px; background: #f3f4f6; }
    .label { width: 100mm; min-height: 150mm; margin: 0 auto; background: #ffffff; border: 2px solid #111827; padding: 12mm; }
    .header { display: flex; justify-content: space-between; align-items: flex-start; border-bottom: 2px solid #111827; padding-bottom: 8px; margin-bottom: 12px; }
    .brand { font-size: 18px; font-weight: 800; letter-spacing: 1px; }
    .order-number { font-size: 12px; text-align: right; }
    .section { margin-bottom: 12px; }
    .section-title { font-size: 10px; text-transform: uppercase; letter-spacing: 1px; color: #6b7280; margin-bottom: 4px; }
    .name { font-size: 16px; font-weight: 700; }
    .address { font-size: 13px; line-height: 1.5; white-space: pre-line; }
    .courier { display: flex; justify-content: space-between; border-top: 1px solid #d1d5db; border-bottom: 1px solid #d1d5db; padding: 8px 0; margin: 12px 0; }
    .tracking-number { font-family: "Courier New", monospace; font-size: 20px; font-weight: 700; letter-spacing: 2px; }
    table { width: 100%; border-collapse: collapse; font-size: 11px; }
    th, td { text-align: left; padding: 4px 0; border-bottom: 1px solid #e5e7eb; }
    td:last-child, th:last-child { text-align: right; }
    .total { display: flex; justify-content: space-between; font-weight: 700; font-size: 13px; margin-top: 8px; }
    .footer { margin-top: 16px; font-size: 9px; color: #6b7280; text-align: center; }
    @media print {
      body { background: #ffffff; padding: 0; }
      .label { margin: 0; border: 2px solid #111827; }
      .no-print { display: none; }
    }
  </style>
</head>
<body>
  <div class="no-print" style="max-width:100mm;margin:0 auto 12px;text-align:right;">
    <button onclick="window.print()" style="padding:8px 16px;cursor:pointer;">Cetak Label</button>
  </div>
  <div class="label">
    <div class="header">
      <div class="brand">ECOMMERCE CATALOG</div>
      <div class="order-number">
        <div>{{.OrderNumber}}</div>
        <div>{{.CreatedAt}}</div>
      </div>
    </div>

    <div class="section">
      <div class="section-title">Penerima</div>
      <div class="name">{{.CustomerName}}</div>
      <div class="address">{{.CustomerPhone}}</div>
      <div class="address">{{.ShippingAddress}}</div>
    </div>

    <div class="courier">
      <span>{{.ShippingCourier}}</span>
      <span>{{len .Items}} item</span>
    </div>

    <div class="section">
      <div class="section-title">Nomor Resi</div>
      <div class="tracking-number">{{.TrackingNumber}}</div>
    </div>

    <div class="section">
      <div class="section-title">Isi Paket</div>
      <table>
        <thead>
          <tr><th>Produk</th><th>Qty</th><th>Harga</th></tr>
        </thead>
        <tbody>
          {{range .Items}}
          <tr>
            <td>{{.Name}}{{if .Size}} - {{.Size}}{{end}}{{if .Color}} / {{.Color}}{{end}}</td>
            <td>{{.Quantity}}</td>
            <td>Rp {{.Price}}</td>
          </tr>
          {{end}}
        </tbody>
      </table>
      <div class="total"><span>Total</span><span>Rp {{.TotalAmount}}</span></div>
    </div>

    <div class="footer">Label pengiriman dibuat otomatis oleh sistem.</div>
  </div>
</body>
</html>`))

func renderShippingLabel(label *domain.ShippingLabelResponse) ([]byte, error) {
	var buffer bytes.Buffer
	if err := shippingLabelTemplate.Execute(&buffer, label); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// GetShippingLabel menghasilkan halaman HTML label pengiriman yang siap dicetak.
func (h *OrderHandler) GetShippingLabel(c *fiber.Ctx) error {
	label, err := h.service.GetShippingLabel(c.UserContext(), c.Params("id"))
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrOrderNotFound):
			return response.Error(c, fiber.StatusNotFound, "Order not found", nil)
		case errors.Is(err, domain.ErrShippingLabelOnlyForShipping):
			return response.Error(c, fiber.StatusBadRequest, err.Error(), nil)
		case errors.Is(err, domain.ErrShippingLabelTrackingRequired):
			return response.Error(c, fiber.StatusConflict, err.Error(), nil)
		default:
			return response.Error(c, fiber.StatusBadRequest, err.Error(), nil)
		}
	}

	html, err := renderShippingLabel(label)
	if err != nil {
		return response.Error(c, fiber.StatusInternalServerError, "Failed to render shipping label", err.Error())
	}

	c.Set("Content-Type", "text/html; charset=utf-8")
	c.Set("Content-Disposition", "inline; filename=\"shipping-label.html\"")
	return c.Status(fiber.StatusOK).Send(html)
}
