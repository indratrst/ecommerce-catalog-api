package handler

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestUploadImageSavesSupportedFileAndReturnsPublicURL(t *testing.T) {
	t.Setenv("SUPABASE_URL", "")
	uploadDir := t.TempDir()
	app := fiber.New()
	app.Post("/api/v1/uploads", NewImageUploadHandler(uploadDir).Upload)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "product.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 16))); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest("POST", "/api/v1/uploads", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response, err := app.Test(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != fiber.StatusCreated {
		t.Fatalf("status = %d, want %d", response.StatusCode, fiber.StatusCreated)
	}

	files, err := os.ReadDir(uploadDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || filepath.Ext(files[0].Name()) != ".png" {
		t.Fatalf("uploaded files = %v, want one PNG file", files)
	}

	var responseBody bytes.Buffer
	if _, err := responseBody.ReadFrom(response.Body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(responseBody.String(), "/uploads/"+files[0].Name()) {
		t.Fatalf("response does not contain public upload URL: %s", responseBody.String())
	}
}

func TestUploadImageUsesSupabaseStorageWhenConfigured(t *testing.T) {
	var gotPath, gotAuthorization, gotAPIKey, gotContentType, gotUpsert string
	var gotBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuthorization = r.Header.Get("Authorization")
		gotAPIKey = r.Header.Get("apikey")
		gotContentType = r.Header.Get("Content-Type")
		gotUpsert = r.Header.Get("x-upsert")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	t.Setenv("SUPABASE_URL", server.URL)
	t.Setenv("SUPABASE_BUCKET", "product-images")
	t.Setenv("SUPABASE_ANON_KEY", "anon-key")
	t.Setenv("SUPABASE_SERVICE_ROLE_KEY", "")

	app := fiber.New()
	app.Post("/api/v1/uploads", NewImageUploadHandler(t.TempDir()).Upload)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "product.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 16))); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest("POST", "/api/v1/uploads", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response, err := app.Test(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != fiber.StatusCreated {
		t.Fatalf("status = %d, want %d", response.StatusCode, fiber.StatusCreated)
	}

	if !strings.HasPrefix(gotPath, "/storage/v1/object/product-images/") {
		t.Fatalf("supabase path = %q, want product-images object path", gotPath)
	}
	if gotAuthorization != "Bearer anon-key" {
		t.Fatalf("authorization = %q, want bearer anon key", gotAuthorization)
	}
	if gotAPIKey != "anon-key" {
		t.Fatalf("apikey = %q, want anon-key", gotAPIKey)
	}
	if gotContentType != "image/png" {
		t.Fatalf("content type = %q, want image/png", gotContentType)
	}
	if gotUpsert != "false" {
		t.Fatalf("x-upsert = %q, want false", gotUpsert)
	}
	if len(gotBody) == 0 {
		t.Fatal("supabase upload body is empty")
	}

	var responseBody bytes.Buffer
	if _, err := responseBody.ReadFrom(response.Body); err != nil {
		t.Fatal(err)
	}
	publicPrefix := server.URL + "/storage/v1/object/public/product-images/"
	if !strings.Contains(responseBody.String(), publicPrefix) {
		t.Fatalf("response does not contain Supabase public URL: %s", responseBody.String())
	}
}

func TestUploadImageRejectsNonImage(t *testing.T) {
	t.Setenv("SUPABASE_URL", "")
	app := fiber.New()
	app.Post("/api/v1/uploads", NewImageUploadHandler(t.TempDir()).Upload)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "not-image.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("not an image")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest("POST", "/api/v1/uploads", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response, err := app.Test(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != fiber.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.StatusCode, fiber.StatusBadRequest)
	}
}
