package utils

import "testing"

func TestCalculateSuggestedSalePrice(t *testing.T) {
	tests := []struct {
		name         string
		unitCost     float64
		profitMargin float64
		want         float64
	}{
		{name: "applies margin to purchase cost", unitCost: 800, profitMargin: 25, want: 1000},
		{name: "rounds to currency precision", unitCost: 10.01, profitMargin: 10, want: 11.01},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CalculateSuggestedSalePrice(tt.unitCost, tt.profitMargin); got != tt.want {
				t.Fatalf("CalculateSuggestedSalePrice(%v, %v) = %v, want %v", tt.unitCost, tt.profitMargin, got, tt.want)
			}
		})
	}
}
