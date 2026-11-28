package requests

import (
	"math"

	"libreria/models"
)

type BudgetItemRequest struct {
	ProductName string  `json:"product_name" binding:"required"`
	Quantity    int     `json:"quantity" binding:"required,gt=0"`
	UnitPrice   float64 `json:"unit_price" binding:"required,gte=0"`
}

type BudgetRequest struct {
	ClientName  string              `json:"client_name" binding:"required"`
	Description string              `json:"description"`
	Items       []BudgetItemRequest `json:"items" binding:"required,min=1,dive"`
}

func (r BudgetRequest) ToModel() (models.Budget, error) {
	var items []models.BudgetItem
	var total float64

	for _, item := range r.Items {
		subtotal := math.Round(float64(item.Quantity)*item.UnitPrice*100) / 100
		total += subtotal
		items = append(items, models.BudgetItem{
			ProductName: item.ProductName,
			Quantity:    item.Quantity,
			UnitPrice:   item.UnitPrice,
			Subtotal:    subtotal,
		})
	}

	total = math.Round(total*100) / 100

	budget := models.Budget{
		ClientName:  r.ClientName,
		Description: r.Description,
		Total:       total,
		Items:       items,
	}

	return budget, nil
}

func (r BudgetRequest) UpdateModel(existing models.Budget) (models.Budget, error) {
	updated, err := r.ToModel()
	if err != nil {
		return existing, err
	}
	existing.ClientName = updated.ClientName
	existing.Description = updated.Description
	existing.Total = updated.Total
	existing.Items = updated.Items
	return existing, nil
}
