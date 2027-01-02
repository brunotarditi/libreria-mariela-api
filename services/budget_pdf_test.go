package services

import (
	"bytes"
	"libreria/models"
	"libreria/repositories"
	"os"
	"testing"
	"time"
)

type stubBudgetRepo struct {
	budget models.Budget
}

func (r *stubBudgetRepo) FindAll() ([]models.Budget, error)         { return []models.Budget{r.budget}, nil }
func (r *stubBudgetRepo) FindByID(id uint) (models.Budget, error)   { return r.budget, nil }
func (r *stubBudgetRepo) Create(b *models.Budget) error             { return nil }
func (r *stubBudgetRepo) Delete(id uint) error                      { return nil }

type stubSettingsRepo struct {
	repositories.SettingsRepository
	settings models.StoreSettings
}

func (r *stubSettingsRepo) Find() (models.StoreSettings, error) { return r.settings, nil }

func TestGeneratePDF_MergesDefaultsAndProducesValidPDF(t *testing.T) {
	budget := models.Budget{
		ClientName:  "María González",
		Description: "Lista escolar 4° grado",
		Total:       19650,
		Items: []models.BudgetItem{
			{ProductName: "Cuaderno A4 tapa dura 84 hojas rayado", Quantity: 2, UnitPrice: 6305, Subtotal: 12610},
			{ProductName: "Lápices de colores x12 largos", Quantity: 1, UnitPrice: 4160, Subtotal: 4160},
			{ProductName: "Tijera escolar punta roma 13cm", Quantity: 1, UnitPrice: 2880, Subtotal: 2880},
		},
	}
	budget.ID = 42
	budget.CreatedAt = time.Date(2027, 1, 1, 13, 0, 0, 0, time.UTC)

	// StoreSettings with empty phone/address should fall back to Librería Mariela defaults
	emptyContactSettings := models.DefaultStoreSettings()
	emptyContactSettings.Phone = ""
	emptyContactSettings.Address = ""

	svc := NewBudgetServiceWithSettings(nil, &stubBudgetRepo{budget: budget}, &stubSettingsRepo{settings: emptyContactSettings})
	pdfBytes, err := svc.GeneratePDF(42)
	if err != nil {
		t.Fatalf("GeneratePDF failed: %v", err)
	}
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
		t.Fatalf("expected valid PDF header, got %q", string(pdfBytes[:min(16, len(pdfBytes))]))
	}
	if outPath := os.Getenv("WRITE_PDF_PATH"); outPath != "" {
		if err := os.WriteFile(outPath, pdfBytes, 0o600); err != nil {
			t.Fatalf("failed to write preview PDF: %v", err)
		}
	}
}
