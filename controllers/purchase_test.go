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

type mockPurchaseService struct {
	lastCreate requests.PurchaseRequest
	deletedID  uint64
}

func (m *mockPurchaseService) CreatePurchase(req requests.PurchaseRequest) (models.Purchase, error) {
	m.lastCreate = req
	p, _ := req.ToModel()
	p.ID = 10
	return p, nil
}

func (m *mockPurchaseService) DeletePurchase(id uint64) error {
	m.deletedID = id
	return nil
}

func TestPurchaseController_DeleteRejectsNonNumericID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockPurchaseService{}
	r := gin.New()
	r.DELETE("/purchases/:id", NewPurchaseController(svc).DeletePurchase())

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/purchases/abc", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-numeric purchase ID, got %d", w.Code)
	}
}

func TestPurchaseController_CreateAcceptsPaymentMethodAndSalePrice(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockPurchaseService{}
	r := gin.New()
	r.POST("/purchases", NewPurchaseController(svc).CreatePurchase())

	body := `{"supplier_id":1,"payment_method":"transfer","items":[{"product_id":2,"cost":10,"quantity":5,"sale_price":15}]}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/purchases", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	if svc.lastCreate.PaymentMethod != "transfer" {
		t.Fatalf("expected payment_method transfer, got %q", svc.lastCreate.PaymentMethod)
	}
	if svc.lastCreate.Items[0].SalePrice == nil || *svc.lastCreate.Items[0].SalePrice != 15 {
		t.Fatalf("expected sale_price 15, got %v", svc.lastCreate.Items[0].SalePrice)
	}
}
