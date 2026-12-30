package requests

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin/binding"
)

func TestRestockListRequestAllowsEmptyItems(t *testing.T) {
	for _, request := range []RestockListRequest{
		{},
		{Items: []RestockItemRequest{}},
	} {
		if err := binding.Validator.ValidateStruct(&request); err != nil {
			t.Fatalf("expected empty item list to pass request validation, got %v", err)
		}
		if err := request.Validate(nil); err != nil {
			t.Fatalf("expected empty item list to pass business validation, got %v", err)
		}
		if model := request.ToModel(); len(model.Items) != 0 {
			t.Fatalf("expected no model items, got %d", len(model.Items))
		}
	}
}

func TestRestockListRequestValidateRequiresProductOrCustomName(t *testing.T) {
	request := RestockListRequest{
		Items: []RestockItemRequest{{Quantity: 1}},
	}
	err := request.Validate(nil)
	if err == nil || !strings.Contains(err.Error(), "producto o un nombre personalizado") {
		t.Fatalf("expected item validation error, got %v", err)
	}
}

func TestRestockListRequestValidateAcceptsTrimmedCustomNameWithoutDatabase(t *testing.T) {
	request := RestockListRequest{
		Items: []RestockItemRequest{{CustomName: "  Caja de lápices  ", Quantity: 1}},
	}
	if err := request.Validate(nil); err != nil {
		t.Fatalf("expected custom item to validate, got %v", err)
	}
	list := request.ToModel()
	if list.Items[0].CustomName != "Caja de lápices" {
		t.Fatalf("expected trimmed custom name, got %q", list.Items[0].CustomName)
	}
	if list.Title != "Lista de reposición" {
		t.Fatalf("expected default title, got %q", list.Title)
	}
}
