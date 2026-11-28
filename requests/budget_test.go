package requests

import (
	"testing"
)

func TestBudgetRequest_ToModel(t *testing.T) {
	req := BudgetRequest{
		ClientName:  "Juan Pérez",
		Description: "Lista de útiles escolares 1er grado",
		Items: []BudgetItemRequest{
			{ProductName: "Lapicera Bic", Quantity: 2, UnitPrice: 800.0},
			{ProductName: "Cuaderno Gloria", Quantity: 3, UnitPrice: 4500.0},
		},
	}

	model, err := req.ToModel()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if model.ClientName != "Juan Pérez" {
		t.Errorf("expected client_name Juan Pérez, got %s", model.ClientName)
	}
	if model.Description != "Lista de útiles escolares 1er grado" {
		t.Errorf("expected description Lista de útiles escolares 1er grado, got %s", model.Description)
	}
	if len(model.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(model.Items))
	}

	// Lapicera Bic: 2 * 800 = 1600
	if model.Items[0].Subtotal != 1600.0 {
		t.Errorf("expected item 0 subtotal 1600.0, got %f", model.Items[0].Subtotal)
	}
	// Cuaderno Gloria: 3 * 4500 = 13500
	if model.Items[1].Subtotal != 13500.0 {
		t.Errorf("expected item 1 subtotal 13500.0, got %f", model.Items[1].Subtotal)
	}

	// Total = 1600 + 13500 = 15100
	expectedTotal := 15100.0
	if model.Total != expectedTotal {
		t.Errorf("expected total %f, got %f", expectedTotal, model.Total)
	}
}
