package utils

import "math"

// CalculateSuggestedSalePrice aplica el margen porcentual al costo unitario y redondea a 2 decimales.
func CalculateSuggestedSalePrice(unitCost, profitMargin float64) float64 {
	if unitCost <= 0 {
		return 0
	}
	return math.Round(unitCost*(1+profitMargin/100)*100) / 100
}
