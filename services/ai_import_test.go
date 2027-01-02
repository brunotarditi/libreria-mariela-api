package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"libreria/models"

	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

func TestNormalizeAzureOpenAIEndpoint(t *testing.T) {
	tests := []struct {
		name        string
		endpoint    string
		deployment  string
		apiVersion  string
		wantPath    string
		wantVersion string
	}{
		{
			name:        "base URL",
			endpoint:    "https://sample.openai.azure.com/",
			deployment:  "products",
			apiVersion:  "2025-01-01-preview",
			wantPath:    "/openai/deployments/products/chat/completions",
			wantVersion: "2025-01-01-preview",
		},
		{
			name:        "target URI",
			endpoint:    "https://sample.openai.azure.com/openai/deployments/products/chat/completions?api-version=old",
			deployment:  "ignored",
			apiVersion:  "2025-01-01-preview",
			wantPath:    "/openai/deployments/products/chat/completions",
			wantVersion: "2025-01-01-preview",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := NormalizeAzureOpenAIEndpoint(test.endpoint, test.deployment, test.apiVersion)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasSuffix(got, test.wantPath+"?api-version="+test.wantVersion) {
				t.Fatalf("unexpected normalized endpoint: %s", got)
			}
		})
	}
}

func TestAzureOpenAIClientSendsChatCompletionAndEnforcesDailyLimit(t *testing.T) {
	var mu sync.Mutex
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requestCount++
		mu.Unlock()
		if r.URL.Path != "/openai/deployments/gpt-4.1-mini/chat/completions" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.URL.Query().Get("api-version") != defaultAzureAPIVersion {
			t.Errorf("unexpected api-version %q", r.URL.Query().Get("api-version"))
		}
		if r.Header.Get("api-key") != "test-key" {
			t.Errorf("missing api-key header")
		}
		var payload struct {
			MaxTokens      int `json:"max_tokens"`
			ResponseFormat struct {
				Type string `json:"type"`
			} `json:"response_format"`
			Messages []struct {
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("failed to decode request: %v", err)
		}
		if payload.MaxTokens != 8192 || payload.ResponseFormat.Type != "json_object" || len(payload.Messages) != 2 {
			t.Errorf("unexpected AI request payload: %+v", payload)
		}
		if len(payload.Messages) == 2 {
			var parts []struct {
				Type     string `json:"type"`
				ImageURL struct {
					URL string `json:"url"`
				} `json:"image_url"`
			}
			if err := json.Unmarshal(payload.Messages[1].Content, &parts); err != nil {
				t.Errorf("expected multimodal user content: %v", err)
			} else if len(parts) != 2 || parts[1].Type != "image_url" || parts[1].ImageURL.URL != "data:image/png;base64,YWJj" {
				t.Errorf("unexpected image content: %+v", parts)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"items\":[]}"}}]}`))
	}))
	defer server.Close()

	now := time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC)
	client := NewAzureOpenAIClient(AzureOpenAIConfig{
		Endpoint:   server.URL,
		APIKey:     "test-key",
		DailyLimit: 1,
		Now:        func() time.Time { return now },
	})
	imageContent := AIContent{Text: "tabla", ImageURL: "data:image/png;base64,YWJj"}
	if _, err := client.Analyze(context.Background(), "prompt", imageContent); err != nil {
		t.Fatalf("first request failed: %v", err)
	}
	_, err := client.Analyze(context.Background(), "prompt", imageContent)
	var clientError *AIClientError
	if !errors.As(err, &clientError) || clientError.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after daily limit, got %v", err)
	}
	now = now.Add(2 * time.Minute)
	if _, err := client.Analyze(context.Background(), "prompt", imageContent); err != nil {
		t.Fatalf("expected daily limit reset at UTC date change, got %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if requestCount != 2 {
		t.Fatalf("expected two Azure requests, got %d", requestCount)
	}
}

func TestParseAIImportCSVAndXLSX(t *testing.T) {
	csvSource, csvContent, err := parseAIImportFile("catalog.csv", []byte("name,code,cost\n\nCuaderno A4,CUA-1,2500\n"))
	if err != nil {
		t.Fatal(err)
	}
	if csvSource != "csv" || !strings.Contains(csvContent.Text, "Cuaderno A4") {
		t.Fatalf("unexpected CSV parsing result: %+v", csvContent)
	}

	file := excelize.NewFile()
	if err := file.SetCellValue("Sheet1", "A1", "name"); err != nil {
		t.Fatal(err)
	}
	if err := file.SetCellValue("Sheet1", "A2", "Lapicera azul"); err != nil {
		t.Fatal(err)
	}
	xlsxBytes, err := file.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	xlsxSource, xlsxContent, err := parseAIImportFile("catalog.xlsx", xlsxBytes.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if xlsxSource != "excel" || !strings.Contains(xlsxContent.Text, "Lapicera azul") {
		t.Fatalf("unexpected XLSX parsing result: %+v", xlsxContent)
	}
}

func TestMatchAIProductPrefersCodeAndFallsBackToNormalizedName(t *testing.T) {
	existing := []models.Product{
		{Model: gorm.Model{ID: 1}, Code: "ABC-1", Name: "Cuaderno distinto", ProfitMargin: 22},
		{Model: gorm.Model{ID: 2}, Code: "", Name: "Lapicera  Azul"},
	}
	codeMatch := matchAIProduct(AIParseItem{Code: "abc-1", Name: "Otro"}, existing)
	if codeMatch == nil || codeMatch.ID != existing[0].ID {
		t.Fatal("expected case-insensitive code match")
	}
	nameMatch := matchAIProduct(AIParseItem{Name: " lapicera azul "}, existing)
	if nameMatch == nil || nameMatch.ID != existing[1].ID {
		t.Fatal("expected whitespace/case-insensitive name match")
	}
	newProduct := matchAIProduct(AIParseItem{Code: "NEW", Name: "No existente"}, existing)
	if newProduct != nil {
		t.Fatal("expected unmatched item to be treated as new")
	}

	resolved, warnings := resolveAIParseItems([]AIParseItem{
		{Name: "Producto nuevo", Code: "NEW", Cost: 100},
		{Name: "Cuaderno distinto", Code: "ABC-1", Cost: 250},
		{Name: "Lapicera azul", Cost: 50},
	}, 30, existing)
	if len(warnings) != 0 || len(resolved) != 3 {
		t.Fatalf("unexpected resolved items/warnings: %d / %v", len(resolved), warnings)
	}
	if resolved[0].Action != "create" || resolved[0].SuggestedPrice != 130 || resolved[0].ExistingProductID != nil {
		t.Fatalf("unexpected new product match: %+v", resolved[0])
	}
	if resolved[1].Action != "update_price" || resolved[1].ProfitMargin != 22 || resolved[1].SuggestedPrice != 305 {
		t.Fatalf("unexpected code match: %+v", resolved[1])
	}
	if resolved[2].Action != "update_price" || resolved[2].ExistingProductID == nil || *resolved[2].ExistingProductID != 2 {
		t.Fatalf("unexpected name match: %+v", resolved[2])
	}
}
