package services

import (
	"libreria/models"
	"libreria/requests"
	"testing"
	"time"

	"gorm.io/gorm"
)

type mockBudgetRepo struct {
	budgets []models.Budget
}

func (m *mockBudgetRepo) FindAll() ([]models.Budget, error) {
	return m.budgets, nil
}

func (m *mockBudgetRepo) FindByID(id uint) (models.Budget, error) {
	for _, b := range m.budgets {
		if b.ID == id {
			return b, nil
		}
	}
	return models.Budget{}, gorm.ErrRecordNotFound
}

func (m *mockBudgetRepo) Create(budget *models.Budget) error {
	budget.ID = uint(len(m.budgets) + 1)
	budget.CreatedAt = time.Now()
	m.budgets = append(m.budgets, *budget)
	return nil
}

func (m *mockBudgetRepo) Delete(id uint) error {
	for i, b := range m.budgets {
		if b.ID == id {
			m.budgets = append(m.budgets[:i], m.budgets[i+1:]...)
			return nil
		}
	}
	return gorm.ErrRecordNotFound
}

func TestBudgetService_CRUD_And_PDF(t *testing.T) {
	repo := &mockBudgetRepo{}
	service := NewBudgetService(nil, repo)

	// 1. CreateBudget
	createReq := requests.BudgetRequest{
		ClientName:  "Juan Pérez",
		Description: "Lista de útiles escolares 1er grado",
		Items: []requests.BudgetItemRequest{
			{ProductName: "Lapicera Bic", Quantity: 2, UnitPrice: 800.0},
			{ProductName: "Cuaderno Gloria", Quantity: 3, UnitPrice: 4500.0},
		},
	}

	created, err := service.CreateBudget(createReq)
	if err != nil {
		t.Fatalf("unexpected error creating budget: %v", err)
	}

	if created.ID != 1 {
		t.Errorf("expected ID 1, got %d", created.ID)
	}
	if created.ClientName != "Juan Pérez" {
		t.Errorf("expected client_name Juan Pérez, got %s", created.ClientName)
	}
	if created.Total != 15100.0 {
		t.Errorf("expected total 15100.0, got %f", created.Total)
	}
	if len(created.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(created.Items))
	}

	// 2. GetAllBudgets
	all, err := service.GetAllBudgets()
	if err != nil {
		t.Fatalf("unexpected error listing budgets: %v", err)
	}
	if len(all) != 1 {
		t.Fatalf("expected 1 budget in list, got %d", len(all))
	}
	if all[0].ClientName != "Juan Pérez" || all[0].Total != 15100.0 {
		t.Errorf("unexpected summary in list: %+v", all[0])
	}

	// 3. GetBudgetByID
	detail, err := service.GetBudgetByID(created.ID)
	if err != nil {
		t.Fatalf("unexpected error getting budget by ID: %v", err)
	}
	if detail.ClientName != "Juan Pérez" || len(detail.Items) != 2 {
		t.Errorf("unexpected detail: %+v", detail)
	}

	// 4. GeneratePDF
	pdfBytes, err := service.GeneratePDF(created.ID)
	if err != nil {
		t.Fatalf("unexpected error generating PDF: %v", err)
	}
	if len(pdfBytes) == 0 {
		t.Fatal("expected non-empty PDF bytes")
	}
	// Verify PDF magic header "%PDF-"
	if string(pdfBytes[:5]) != "%PDF-" {
		t.Errorf("expected PDF header '%%PDF-', got %s", string(pdfBytes[:5]))
	}

	// 5. DeleteBudget
	err = service.DeleteBudget(created.ID)
	if err != nil {
		t.Fatalf("unexpected error deleting budget: %v", err)
	}

	// Verify not found after delete
	_, err = service.GetBudgetByID(created.ID)
	if err == nil {
		t.Fatal("expected error after delete, got nil")
	}
}
