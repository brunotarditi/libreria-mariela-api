package controllers

import (
	"libreria/models"
	"libreria/requests"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type mockPriceListService struct {
	current map[uint]models.PriceList
}

func (m *mockPriceListService) SetPrice(req requests.PriceListRequest) (models.PriceList, error) {
	p, _ := req.ToModel()
	p.ID = 1
	if m.current == nil {
		m.current = make(map[uint]models.PriceList)
	}
	m.current[req.ProductID] = p
	return p, nil
}

func (m *mockPriceListService) GetCurrentByProductID(productID uint) (models.PriceList, error) {
	p, ok := m.current[productID]
	if !ok {
		return models.PriceList{}, gorm.ErrRecordNotFound
	}
	return p, nil
}

func (m *mockPriceListService) GetAllCurrent() ([]models.PriceList, error) {
	out := make([]models.PriceList, 0, len(m.current))
	for _, p := range m.current {
		out = append(out, p)
	}
	return out, nil
}

func TestPriceListController_Endpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &mockPriceListService{}
	ctrl := NewPriceListController(svc)

	r := gin.New()
	r.POST("/prices", ctrl.SetPrice())
	r.GET("/prices/current", ctrl.GetAllCurrent())
	r.GET("/prices/product/:product_id", ctrl.GetCurrentByProductID())

	// 1. Not found before setting price
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/prices/product/5", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when no price exists, got %d", w.Code)
	}

	// 2. Set manual price with cost
	body := `{"product_id":5,"cost":10,"price":15}`
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/prices", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 on SetPrice, got %d: %s", w.Code, w.Body.String())
	}

	// 3. Get current by product ID
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/prices/product/5", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on GetCurrentByProductID, got %d", w.Code)
	}

	// 4. Invalid product ID returns 400
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/prices/product/xyz", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid product_id, got %d", w.Code)
	}

	// 5. Get all current prices
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/prices/current", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 on GetAllCurrent, got %d", w.Code)
	}
}
