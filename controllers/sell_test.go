package controllers

import (
	"libreria/models"
	"libreria/requests"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type mockSellService struct {
	lastCreate requests.SellRequest
	deletedID  uint64
}

func (m *mockSellService) CreateSell(req requests.SellRequest) (models.Sell, error) {
	m.lastCreate = req
	s, _ := req.ToModel()
	s.ID = 20
	return s, nil
}

func (m *mockSellService) DeleteSell(id uint64) error {
	m.deletedID = id
	return nil
}

func TestSellController_CreateAcceptsOptionalPriceOverride(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockSellService{}
	r := gin.New()
	r.POST("/sells", NewSellController(svc).CreateSell())

	body := `{"payment_method":"mercadopago","items":[{"product_id":3,"quantity":2,"price":14.5}]}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/sells", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	if svc.lastCreate.CustomerID != nil {
		t.Fatalf("expected nil customer_id for walk-in customer, got %v", svc.lastCreate.CustomerID)
	}
	if svc.lastCreate.Items[0].Price == nil || *svc.lastCreate.Items[0].Price != 14.5 {
		t.Fatalf("expected override price 14.5, got %v", svc.lastCreate.Items[0].Price)
	}
}

func TestSellController_DeleteRejectsNonNumericID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockSellService{}
	r := gin.New()
	r.DELETE("/sells/:id", NewSellController(svc).DeleteSell())

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/sells/invalid", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-numeric sell ID, got %d", w.Code)
	}
}
