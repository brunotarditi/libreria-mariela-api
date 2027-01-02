package prompts

import (
	_ "embed"
	"encoding/json"
	"sync"
)

//go:embed product_import.json
var productImportRaw []byte

type PromptSpec struct {
	Version           string          `json:"version"`
	SchemaName        string          `json:"schema_name"`
	SchemaDescription string          `json:"schema_description"`
	SystemPrompt      string          `json:"system_prompt"`
	ResponseSchema    json.RawMessage `json:"response_schema"`
}

var (
	productImportOnce sync.Once
	productImportSpec PromptSpec
	productImportErr  error
)

func ProductImport() (PromptSpec, error) {
	productImportOnce.Do(func() {
		productImportErr = json.Unmarshal(productImportRaw, &productImportSpec)
	})
	return productImportSpec, productImportErr
}
