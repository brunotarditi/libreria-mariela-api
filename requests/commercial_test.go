package requests

import "testing"

func TestPurchaseRequest_ToModelDefaultsAndTotal(t *testing.T) {
	req := PurchaseRequest{
		SupplierID: 1,
		Items: []PurchaseItemRequest{
			{ProductID: 1, Cost: 10, Quantity: 3},
			{ProductID: 2, Cost: 11.5, Quantity: 2},
		},
	}

	model, err := req.ToModel()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if model.PaymentMethod != "cash" {
		t.Fatalf("expected default payment_method 'cash', got %q", model.PaymentMethod)
	}
	if model.Total != 53 {
		t.Fatalf("expected total 53, got %v", model.Total)
	}
}

func TestSellRequest_ToModelDefaults(t *testing.T) {
	req := SellRequest{
		Items: []SellItemRequest{
			{ProductID: 1, Quantity: 2},
		},
	}

	model, err := req.ToModel()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if model.PaymentMethod != "cash" {
		t.Fatalf("expected default payment_method 'cash', got %q", model.PaymentMethod)
	}
	if model.CustomerID != nil {
		t.Fatalf("expected nil CustomerID, got %v", model.CustomerID)
	}
}

func TestPriceListRequest_ValidateRequiresPriceOrPositiveCost(t *testing.T) {
	req := PriceListRequest{ProductID: 1}
	if err := req.Validate(nil); err == nil {
		t.Fatal("expected error when both price and cost are omitted")
	}

	zero := 0.0
	reqZero := PriceListRequest{ProductID: 1, Cost: &zero}
	if err := reqZero.Validate(nil); err == nil {
		t.Fatal("expected error when price is omitted and cost is 0")
	}
}
