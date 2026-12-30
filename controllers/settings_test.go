package controllers

import (
	"encoding/json"
	"libreria/models"
	"libreria/requests"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type mockSettingsService struct {
	settings models.StoreSettings
	updated  requests.StoreSettingsRequest
}

func (m *mockSettingsService) GetSettings() (models.StoreSettings, error) {
	return m.settings, nil
}

func (m *mockSettingsService) UpdateSettings(request requests.StoreSettingsRequest) (models.StoreSettings, error) {
	m.updated = request
	m.settings = request.ToModel()
	return m.settings, nil
}

func TestSettingsControllerGet(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &mockSettingsService{settings: models.DefaultStoreSettings()}
	router := gin.New()
	router.GET("/settings", NewSettingsController(service).Get)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/settings", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("expected GET status 200, got %d: %s", response.Code, response.Body.String())
	}
	var settings models.StoreSettings
	if err := json.Unmarshal(response.Body.Bytes(), &settings); err != nil {
		t.Fatalf("failed to decode settings response: %v", err)
	}
	if settings.ID != 1 || settings.LowStockThreshold != 5 {
		t.Fatalf("unexpected default settings: %+v", settings)
	}
}

func TestSettingsControllerPutValidAndInvalid(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &mockSettingsService{settings: models.DefaultStoreSettings()}
	router := gin.New()
	router.PUT("/settings", NewSettingsController(service).Update)

	validBody := `{"store_name":"Librería Norte","phone":"261-123","address":"Calle 1","footer_note":"Gracias","budget_validity_days":30,"low_stock_threshold":0,"default_profit_margin":25}`
	validResponse := httptest.NewRecorder()
	validRequest := httptest.NewRequest(http.MethodPut, "/settings", strings.NewReader(validBody))
	validRequest.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(validResponse, validRequest)
	if validResponse.Code != http.StatusOK {
		t.Fatalf("expected valid PUT status 200, got %d: %s", validResponse.Code, validResponse.Body.String())
	}
	if service.updated.StoreName != "Librería Norte" || service.updated.LowStockThreshold == nil || *service.updated.LowStockThreshold != 0 {
		t.Fatalf("expected valid settings to reach service, got %+v", service.updated)
	}

	invalidBody := `{"store_name":" ","budget_validity_days":0,"low_stock_threshold":-1,"default_profit_margin":101}`
	invalidResponse := httptest.NewRecorder()
	invalidRequest := httptest.NewRequest(http.MethodPut, "/settings", strings.NewReader(invalidBody))
	invalidRequest.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(invalidResponse, invalidRequest)
	if invalidResponse.Code != http.StatusBadRequest {
		t.Fatalf("expected invalid PUT status 400, got %d: %s", invalidResponse.Code, invalidResponse.Body.String())
	}
}
