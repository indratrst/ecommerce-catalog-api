package handler

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ecommerce-catalog-api/pkg/response"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

const maxImageSize = 5 << 20

type ImageUploadHandler struct {
	uploadDir string
}

func NewImageUploadHandler(uploadDir string) *ImageUploadHandler {
	return &ImageUploadHandler{uploadDir: uploadDir}
}

func (h *ImageUploadHandler) Upload(c *fiber.Ctx) error {
	fileHeader, err := c.FormFile("file")
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Image file is required", err.Error())
	}
	if fileHeader.Size <= 0 || fileHeader.Size > maxImageSize {
		return response.Error(c, fiber.StatusBadRequest, "Image must be between 1 byte and 5 MB", nil)
	}

	file, err := fileHeader.Open()
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Unable to read uploaded image", err.Error())
	}
	defer file.Close()

	content, err := io.ReadAll(io.LimitReader(file, maxImageSize+1))
	if err != nil {
		return response.Error(c, fiber.StatusBadRequest, "Unable to read uploaded image", err.Error())
	}
	if len(content) == 0 || len(content) > maxImageSize {
		return response.Error(c, fiber.StatusBadRequest, "Image must be between 1 byte and 5 MB", nil)
	}
	contentType := detectImageContentType(content)
	extension, ok := map[string]string{
		"image/jpeg": ".jpg",
		"image/png":  ".png",
		"image/gif":  ".gif",
		"image/webp": ".webp",
	}[contentType]
	if !ok {
		return response.Error(c, fiber.StatusBadRequest, "Supported image formats are JPEG, PNG, GIF, and WEBP", nil)
	}

	filename := uuid.NewString() + extension

	supabaseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("SUPABASE_URL")), "/")
	if supabaseURL != "" {
		bucket := strings.TrimSpace(os.Getenv("SUPABASE_BUCKET"))
		if bucket == "" {
			bucket = "product-images"
		}
		apiKey := strings.TrimSpace(os.Getenv("SUPABASE_SERVICE_ROLE_KEY"))
		if apiKey == "" {
			apiKey = strings.TrimSpace(os.Getenv("SUPABASE_ANON_KEY"))
		}
		if apiKey == "" {
			return response.Error(c, fiber.StatusInternalServerError, "Supabase storage is not configured", nil)
		}

		publicURL, err := uploadToSupabase(c.UserContext(), supabaseURL, apiKey, bucket, filename, contentType, content)
		if err != nil {
			return response.Error(c, fiber.StatusBadGateway, "Unable to upload image to Supabase", err.Error())
		}
		return response.Success(c, fiber.StatusCreated, "Image uploaded successfully", fiber.Map{
			"publicUrl": publicURL,
		})
	}

	if err := os.MkdirAll(h.uploadDir, 0o755); err != nil {
		return response.Error(c, fiber.StatusInternalServerError, "Unable to prepare image storage", err.Error())
	}
	destination := filepath.Join(h.uploadDir, filename)
	if err := os.WriteFile(destination, content, 0o644); err != nil {
		return response.Error(c, fiber.StatusInternalServerError, "Unable to save image", err.Error())
	}

	publicBaseURL := strings.TrimRight(os.Getenv("PUBLIC_API_URL"), "/")
	if publicBaseURL == "" {
		publicBaseURL = strings.TrimRight(c.BaseURL(), "/")
	}
	publicURL := fmt.Sprintf("%s/uploads/%s", publicBaseURL, filename)
	return response.Success(c, fiber.StatusCreated, "Image uploaded successfully", fiber.Map{
		"publicUrl": publicURL,
	})
}

func uploadToSupabase(ctx context.Context, baseURL, apiKey, bucket, filename, contentType string, content []byte) (string, error) {
	endpoint := fmt.Sprintf("%s/storage/v1/object/%s/%s", baseURL, url.PathEscape(bucket), url.PathEscape(filename))
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(content))
	if err != nil {
		return "", err
	}
	request.Header.Set("Authorization", "Bearer "+apiKey)
	request.Header.Set("apikey", apiKey)
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("x-upsert", "false")

	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return "", fmt.Errorf("supabase storage returned %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}

	return fmt.Sprintf("%s/storage/v1/object/public/%s/%s", baseURL, url.PathEscape(bucket), url.PathEscape(filename)), nil
}

func detectImageContentType(content []byte) string {
	if len(content) >= 12 &&
		string(content[:4]) == "RIFF" &&
		string(content[8:12]) == "WEBP" {
		return "image/webp"
	}
	return strings.ToLower(strings.Split(http.DetectContentType(content), ";")[0])
}
