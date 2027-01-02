package controllers

import (
	"bytes"
	"context"
	"io"
	"libreria/requests"
	"libreria/services"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

type mockAIImportService struct {
	parseErr  error
	commitErr error
}

func (m *mockAIImportService) Parse(_ context.Context, _ string, _ []byte, _ services.AIParseOptions) (services.AIParseResponse, error) {
	if m.parseErr != nil {
		return services.AIParseResponse{}, m.parseErr
	}
	return services.AIParseResponse{SourceType: "csv", Mode: services.AIImportModeFull, Items: []services.AIParseItem{}}, nil
}

func (m *mockAIImportService) Commit(request requests.AICommitRequest) (services.AICommitResult, error) {
	if m.commitErr != nil {
		return services.AICommitResult{}, m.commitErr
	}
	return services.AICommitResult{CreatedProducts: len(request.Items)}, nil
}

func aiImportMultipartRequest(t *testing.T, filename string, data []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(part, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/products/ai-parse", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request
}

func TestAIImportControllerParseSuccessAndUnsupportedFormat(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/products/ai-parse", NewAIImportController(&mockAIImportService{}).Parse)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, aiImportMultipartRequest(t, "items.csv", []byte("name\nCuaderno\n")))
	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	router.ServeHTTP(response, aiImportMultipartRequest(t, "items.docx", []byte("content")))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unsupported format, got %d", response.Code)
	}
}

func TestAIImportControllerParseRejectsOversizedFile(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/products/ai-parse", NewAIImportController(&mockAIImportService{}).Parse)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, aiImportMultipartRequest(t, "large.csv", bytes.Repeat([]byte("x"), (8<<20)+1)))
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized file, got %d: %s", response.Code, response.Body.String())
	}
}

func TestAIImportControllerParseReturnsServiceUnavailableWhenAIIsUnconfigured(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &mockAIImportService{parseErr: &services.AIClientError{
		StatusCode: http.StatusServiceUnavailable,
		Message:    "El asistente IA no está configurado",
	}}
	router := gin.New()
	router.POST("/products/ai-parse", NewAIImportController(service).Parse)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, aiImportMultipartRequest(t, "items.csv", []byte("name\nCuaderno\n")))
	if response.Code != http.StatusServiceUnavailable || !bytes.Contains(response.Body.Bytes(), []byte(`"error":"El asistente IA no está configurado"`)) {
		t.Fatalf("expected 503 configuration error, got %d: %s", response.Code, response.Body.String())
	}
}

func TestAIImportControllerCommitValidatesItems(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/products/ai-commit", NewAIImportController(&mockAIImportService{}).Commit)

	valid := httptest.NewRecorder()
	validRequest := httptest.NewRequest(http.MethodPost, "/products/ai-commit", bytes.NewBufferString(
		`{"items":[{"name":"Cuaderno","cost":0,"profit_margin":0,"sale_price":0,"action":"create"}]}`,
	))
	validRequest.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(valid, validRequest)
	if valid.Code != http.StatusOK {
		t.Fatalf("expected valid commit 200, got %d: %s", valid.Code, valid.Body.String())
	}

	invalid := httptest.NewRecorder()
	invalidRequest := httptest.NewRequest(http.MethodPost, "/products/ai-commit", bytes.NewBufferString(`{"items":[]}`))
	invalidRequest.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(invalid, invalidRequest)
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("expected invalid commit 400, got %d", invalid.Code)
	}
}
