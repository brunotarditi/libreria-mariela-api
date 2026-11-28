package responses

import (
	"libreria/models"
	"time"
)

type BudgetSummaryResponse struct {
	ID          uint                `json:"id"`
	ClientName  string              `json:"client_name"`
	Description string              `json:"description"`
	Total       float64             `json:"total"`
	CreatedAt   time.Time           `json:"created_at"`
	ItemsCount  int                 `json:"items_count"`
	Items       []models.BudgetItem `json:"items"`
}

type BudgetDetailResponse struct {
	ID          uint                `json:"id"`
	ClientName  string              `json:"client_name"`
	Description string              `json:"description"`
	Total       float64             `json:"total"`
	CreatedAt   time.Time           `json:"created_at"`
	UpdatedAt   time.Time           `json:"updated_at"`
	Items       []models.BudgetItem `json:"items"`
}
