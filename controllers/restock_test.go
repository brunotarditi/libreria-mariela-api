package controllers

import (
	"libreria/models"
	"libreria/requests"
	"libreria/services"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type mockRestockService struct {
	lists       []models.RestockList
	lowStock    []services.RestockLowStockProduct
	lastCreated requests.RestockListRequest
	findErr     error
}

func (m *mockRestockService) FindAll(string) ([]models.RestockList, error) {
	return m.lists, nil
}
func (m *mockRestockService) FindLowStock() ([]services.RestockLowStockProduct, error) {
	return m.lowStock, nil
}
func (m *mockRestockService) FindByID(id uint64) (models.RestockList, error) {
	if m.findErr != nil {
		return models.RestockList{}, m.findErr
	}
	return models.RestockList{Model: gorm.Model{ID: uint(id)}, Title: "Pedido"}, nil
}
func (m *mockRestockService) Create(request requests.RestockListRequest) (models.RestockList, error) {
	m.lastCreated = request
	return request.ToModel(), nil
}
func (m *mockRestockService) Update(id uint64, request requests.RestockListRequest) (models.RestockList, error) {
	return request.ToModel(), nil
}
func (m *mockRestockService) ToggleItem(uint64, uint64, requests.ToggleRestockItemRequest) (models.RestockList, error) {
	return models.RestockList{}, nil
}
func (m *mockRestockService) ConvertToPurchase(uint64, requests.ConvertRestockToPurchaseRequest) (models.Purchase, models.RestockList, int, error) {
	return models.Purchase{}, models.RestockList{}, 0, nil
}
func (m *mockRestockService) Delete(uint64) error { return nil }

func TestRestockControllerGetAllAndCreate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &mockRestockService{
		lists:    []models.RestockList{{Title: "Reposición"}},
		lowStock: []services.RestockLowStockProduct{{ProductID: 2, ProductName: "Cuaderno", SKU: "SKU-2", CurrentStock: 3}},
	}
	controller := NewRestockController(service)
	router := gin.New()
	router.GET("/restock-lists", controller.GetAll)
	router.GET("/restock-lists/low-stock", controller.GetLowStock)
	router.GET("/restock-lists/:id", controller.GetByID)
	router.POST("/restock-lists", controller.Create)

	getResponse := httptest.NewRecorder()
	router.ServeHTTP(getResponse, httptest.NewRequest(http.MethodGet, "/restock-lists?status=open", nil))
	if getResponse.Code != http.StatusOK {
		t.Fatalf("expected GET status 200, got %d", getResponse.Code)
	}
	lowStockResponse := httptest.NewRecorder()
	router.ServeHTTP(lowStockResponse, httptest.NewRequest(http.MethodGet, "/restock-lists/low-stock", nil))
	if lowStockResponse.Code != http.StatusOK || !strings.Contains(lowStockResponse.Body.String(), `"current_stock":3`) {
		t.Fatalf("expected low-stock response, got %d: %s", lowStockResponse.Code, lowStockResponse.Body.String())
	}
	detailResponse := httptest.NewRecorder()
	router.ServeHTTP(detailResponse, httptest.NewRequest(http.MethodGet, "/restock-lists/1", nil))
	if detailResponse.Code != http.StatusOK {
		t.Fatalf("expected detail status 200, got %d", detailResponse.Code)
	}

	body := `{"items":[{"custom_name":"Cuadernos","quantity":2,"estimated_cost":0}]}`
	createResponse := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/restock-lists", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(createResponse, request)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("expected POST status 201, got %d: %s", createResponse.Code, createResponse.Body.String())
	}
	if len(service.lastCreated.Items) != 1 || service.lastCreated.Items[0].CustomName != "Cuadernos" {
		t.Fatalf("expected create request to reach service, got %+v", service.lastCreated)
	}
}

func TestRestockControllerRejectsNonNumericIDs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	controller := NewRestockController(&mockRestockService{})
	tests := []struct {
		method  string
		path    string
		handler gin.HandlerFunc
	}{
		{http.MethodGet, "/restock-lists/:id", controller.GetByID},
		{http.MethodPut, "/restock-lists/:id", controller.Update},
		{http.MethodPatch, "/restock-lists/:id/items/:item_id/toggle", controller.ToggleItem},
		{http.MethodPost, "/restock-lists/:id/convert-to-purchase", controller.ConvertToPurchase},
		{http.MethodDelete, "/restock-lists/:id", controller.Delete},
	}
	for _, test := range tests {
		t.Run(test.path+test.method, func(t *testing.T) {
			router := gin.New()
			router.Handle(test.method, test.path, test.handler)
			path := strings.Replace(test.path, ":id", "abc", 1)
			path = strings.Replace(path, ":item_id", "not-a-number", 1)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(test.method, path, strings.NewReader(`{}`)))
			if response.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 for non-numeric path ID, got %d", response.Code)
			}
		})
	}

	router := gin.New()
	router.PATCH("/restock-lists/:id/items/:item_id/toggle", controller.ToggleItem)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPatch, "/restock-lists/1/items/nope/toggle", strings.NewReader(`{}`)))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-numeric item ID, got %d", response.Code)
	}
}

func TestRestockControllerGetByIDReturnsNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &mockRestockService{findErr: gorm.ErrRecordNotFound}
	router := gin.New()
	router.GET("/restock-lists/:id", NewRestockController(service).GetByID)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/restock-lists/1", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", response.Code)
	}
}
