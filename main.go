package main

import (
	"log"
	"os"
	"strings"

	"ecommerce-catalog-api/config"
	"ecommerce-catalog-api/handler"
	"ecommerce-catalog-api/middleware"
	"ecommerce-catalog-api/repository"
	"ecommerce-catalog-api/service"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
)

func main() {
	// 1. Database Connection
	db := config.ConnectDB()

	// 2. Dependency Injection
	// --- Auth ---
	userRepo := repository.NewUserRepository(db)
	authServ := service.NewAuthService(userRepo)
	authHand := handler.NewAuthHandler(authServ)
	adminUserServ := service.NewAdminUserService(userRepo)
	adminUserHand := handler.NewAdminUserHandler(adminUserServ)

	// --- Product ---
	productRepo := repository.NewProductRepository(db)
	productServ := service.NewProductService(productRepo)
	productHand := handler.NewProductHandler(productServ)

	// --- Product Variant ---
	productVariantRepo := repository.NewProductVariantRepository(db)
	productVariantServ := service.NewProductVariantService(productVariantRepo)
	productVariantHand := handler.NewProductVariantHandler(productVariantServ)

	// --- Category ---
	categoryRepo := repository.NewCategoryRepository(db)
	categoryServ := service.NewCategoryService(categoryRepo)
	categoryHand := handler.NewCategoryHandler(categoryServ)

	// --- Order ---
	orderRepo := repository.NewOrderRepository(db)
	orderNotifier := service.NewOrderNotifierFromEnv()
	defer orderNotifier.Close()
	orderServ := service.NewOrderService(orderRepo, orderNotifier)
	orderHand := handler.NewOrderHandler(orderServ)
	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = "uploads"
	}
	imageUploadHand := handler.NewImageUploadHandler(uploadDir)

	// 3. Initialize Fiber App
	app := fiber.New()

	// 4. Global Middlewares (WAJIB DITARUH SEBELUM ROUTE)
	app.Use(logger.New()) // Tambahan: Log HTTP Request ke terminal
	allowedOrigins := os.Getenv("CORS_ALLOWED_ORIGINS")
	if allowedOrigins == "" {
		allowedOrigins = "http://localhost:3000,http://127.0.0.1:3000"
	}
	app.Use(cors.New(cors.Config{
		AllowOrigins:     strings.TrimSpace(allowedOrigins),
		AllowHeaders:     "Origin, Content-Type, Accept, Authorization",
		AllowMethods:     "GET, POST, PUT, PATCH, DELETE, OPTIONS",
		AllowCredentials: true,
	}))
	app.Static("/uploads", uploadDir)

	// 5. Routes Setup
	api := app.Group("/api/v1")

	// --- Public Routes ---
	// Auth
	api.Post("/auth/register", authHand.Register)
	api.Post("/auth/login", authHand.Login)

	// Products
	api.Get("/products", productHand.GetProducts)
	api.Get("/products/:id", productHand.GetProductByID)
	api.Get("/products/:productId/variants", productVariantHand.GetProductVariantsByProductID)
	api.Get("/product-variants/:id", productVariantHand.GetProductVariantByID)

	// Categories (Get Categories biasanya public agar bisa dibaca di katalog)
	api.Get("/categories", categoryHand.GetCategories)
	api.Get("/categories/:id", categoryHand.GetCategoryByID)

	// Checkout dapat dilakukan sebagai tamu atau dengan akun yang terautentikasi.
	api.Post("/orders/checkout", middleware.OptionalProtected(), orderHand.CreateOrder)

	// Pelacakan publik untuk pembeli tamu. Harus didaftarkan sebelum route
	// protected /orders/:id agar tidak tertangkap middleware JWT.
	api.Get("/orders/track", orderHand.TrackOrder)

	// Public Webhook
	api.Post("/webhooks/payment", orderHand.ProcessPaymentWebhook)
	api.Post("/payment/midtrans/notification", orderHand.ProcessPaymentWebhook)

	// --- Protected Routes (Perlu Token JWT) ---
	protected := api.Group("/", middleware.Protected())

	// Protected Products
	protected.Post("/products", productHand.CreateProduct)
	protected.Put("/products/:id", productHand.UpdateProduct)
	protected.Delete("/products/:id", productHand.DeleteProduct)
	protected.Post("/products/:productId/variants", productVariantHand.CreateProductVariant)
	protected.Put("/product-variants/:id", productVariantHand.UpdateProductVariant)
	protected.Delete("/product-variants/:id", productVariantHand.DeleteProductVariant)
	protected.Put("/categories/:id", categoryHand.UpdateCategory)
	protected.Delete("/categories/:id", categoryHand.DeleteCategory)
	protected.Get("/users", middleware.RequireRole("SUPERUSER"), adminUserHand.GetUsers)
	protected.Post("/users", middleware.RequireRole("SUPERUSER"), adminUserHand.CreateUser)
	protected.Put("/users/:id", middleware.RequireRole("SUPERUSER"), adminUserHand.UpdateUser)
	protected.Delete("/users/:id", middleware.RequireRole("SUPERUSER"), adminUserHand.DeleteUser)

	// Protected Categories
	protected.Post("/categories", categoryHand.CreateCategory)
	protected.Post("/uploads", middleware.RequireAnyRole("ADMIN", "SUPERUSER"), imageUploadHand.Upload)

	// Protected Orders
	protected.Get("/orders", orderHand.GetOrders)
	protected.Get("/orders/:id", orderHand.GetOrderByID)
	protected.Patch("/orders/:id/shipment", middleware.RequireAnyRole("ADMIN", "SUPERUSER"), orderHand.UpdateShipment)
	protected.Patch("/orders/:id/tracking-number", middleware.RequireAnyRole("ADMIN", "SUPERUSER"), orderHand.UpdateTrackingNumber)
	protected.Get("/orders/:id/shipping-label", middleware.RequireAnyRole("ADMIN", "SUPERUSER"), orderHand.GetShippingLabel)

	// 6. Start Server
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Println("Server running on port :" + port)
	log.Fatal(app.Listen(":" + port))
}
