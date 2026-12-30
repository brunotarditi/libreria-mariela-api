package requests

import "testing"

func intPointer(value int) *int           { return &value }
func floatPointer(value float64) *float64 { return &value }

func TestStoreSettingsRequestValidate(t *testing.T) {
	tests := []struct {
		name    string
		request StoreSettingsRequest
		wantErr bool
	}{
		{
			name: "valid values including zero threshold",
			request: StoreSettingsRequest{
				StoreName:           " Librería Central ",
				BudgetValidityDays:  intPointer(15),
				LowStockThreshold:   intPointer(0),
				DefaultProfitMargin: floatPointer(30),
			},
		},
		{
			name: "omitted store name keeps default",
			request: StoreSettingsRequest{
				BudgetValidityDays:  intPointer(15),
				LowStockThreshold:   intPointer(5),
				DefaultProfitMargin: floatPointer(30),
			},
			wantErr: false,
		},
		{
			name: "invalid budget validity",
			request: StoreSettingsRequest{
				StoreName:           "Local",
				BudgetValidityDays:  intPointer(0),
				LowStockThreshold:   intPointer(5),
				DefaultProfitMargin: floatPointer(30),
			},
			wantErr: true,
		},
		{
			name: "negative stock threshold",
			request: StoreSettingsRequest{
				StoreName:           "Local",
				BudgetValidityDays:  intPointer(15),
				LowStockThreshold:   intPointer(-1),
				DefaultProfitMargin: floatPointer(30),
			},
			wantErr: true,
		},
		{
			name: "profit margin above maximum",
			request: StoreSettingsRequest{
				StoreName:           "Local",
				BudgetValidityDays:  intPointer(15),
				LowStockThreshold:   intPointer(5),
				DefaultProfitMargin: floatPointer(100.01),
			},
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.request.Validate()
			if (err != nil) != test.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}
