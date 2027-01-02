package services

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"libreria/models"
	"libreria/requests"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

const maxAIImportFileSize = 8 << 20
const maxImportRows = 300

type AIParseItem struct {
	Name              string  `json:"name"`
	Code              string  `json:"code"`
	Sku               string  `json:"sku"`
	Description       string  `json:"description"`
	BrandName         string  `json:"brand_name"`
	CategoryName      string  `json:"category_name"`
	Cost              float64 `json:"cost"`
	ProfitMargin      float64 `json:"profit_margin"`
	SuggestedPrice    float64 `json:"suggested_price"`
	ExistingProductID *uint   `json:"existing_product_id"`
	Action            string  `json:"action"`
}

type AIParseResponse struct {
	SourceType    string        `json:"source_type"`
	DefaultMargin float64       `json:"default_margin"`
	Items         []AIParseItem `json:"items"`
	Warnings      []string      `json:"warnings"`
}

type AICommitResult struct {
	CreatedProducts   int `json:"created_products"`
	UpdatedPrices     int `json:"updated_prices"`
	CreatedBrands     int `json:"created_brands"`
	CreatedCategories int `json:"created_categories"`
}

type AIImportService interface {
	Parse(ctx context.Context, filename string, data []byte, defaultMargin *float64) (AIParseResponse, error)
	Commit(request requests.AICommitRequest) (AICommitResult, error)
}

type aiImportService struct {
	db         *gorm.DB
	provider   AIProvider
	settings   SettingsService
	priceLists PriceListService
}

func NewAIImportService(db *gorm.DB, provider AIProvider, settings SettingsService, priceLists PriceListService) AIImportService {
	return &aiImportService{db: db, provider: provider, settings: settings, priceLists: priceLists}
}

func (s *aiImportService) Parse(ctx context.Context, filename string, data []byte, requestedMargin *float64) (AIParseResponse, error) {
	if s.provider == nil {
		return AIParseResponse{}, &AIClientError{StatusCode: 503, Message: "El asistente IA no está configurado"}
	}
	if availability, ok := s.provider.(interface{ Configured() bool }); ok && !availability.Configured() {
		return AIParseResponse{}, &AIClientError{StatusCode: 503, Message: "El asistente IA no está configurado"}
	}
	if len(data) > maxAIImportFileSize {
		return AIParseResponse{}, fmt.Errorf("el archivo excede el tamaño máximo permitido (8 MB)")
	}
	sourceType, content, err := parseAIImportFile(filename, data)
	if err != nil {
		return AIParseResponse{}, err
	}
	margin := 30.0
	if requestedMargin != nil {
		if *requestedMargin < 0 || *requestedMargin > 999.99 || math.IsNaN(*requestedMargin) || math.IsInf(*requestedMargin, 0) {
			return AIParseResponse{}, fmt.Errorf("default_margin debe estar entre 0 y 999.99")
		}
		margin = *requestedMargin
	} else if s.settings != nil {
		if settings, settingsErr := s.settings.GetSettings(); settingsErr == nil {
			margin = settings.DefaultProfitMargin
		}
	}

	var brands []models.Brand
	var categories []models.Category
	var products []models.Product
	if err := s.db.Select("id, name").Find(&brands).Error; err != nil {
		return AIParseResponse{}, fmt.Errorf("no se pudieron cargar las marcas: %w", err)
	}
	if err := s.db.Select("id, name").Find(&categories).Error; err != nil {
		return AIParseResponse{}, fmt.Errorf("no se pudieron cargar las categorías: %w", err)
	}
	if err := s.db.Select("id, name, code, sku, profit_margin").Find(&products).Error; err != nil {
		return AIParseResponse{}, fmt.Errorf("no se pudieron cargar los productos: %w", err)
	}

	prompt, err := buildAIImportPrompt(margin, brands, categories, products)
	if err != nil {
		return AIParseResponse{}, err
	}
	responseJSON, err := s.provider.Analyze(ctx, prompt, content)
	if err != nil {
		return AIParseResponse{}, err
	}
	var result struct {
		Items []AIParseItem `json:"items"`
	}
	if err := json.Unmarshal(responseJSON, &result); err != nil {
		return AIParseResponse{}, fmt.Errorf("la IA devolvió un JSON inválido: %w", err)
	}
	items, warnings := resolveAIParseItems(result.Items, margin, products)
	return AIParseResponse{
		SourceType:    sourceType,
		DefaultMargin: margin,
		Items:         items,
		Warnings:      warnings,
	}, nil
}

func resolveAIParseItems(items []AIParseItem, margin float64, products []models.Product) ([]AIParseItem, []string) {
	resolved := make([]AIParseItem, 0, len(items))
	warnings := make([]string, 0)
	for index, item := range items {
		item.Name = truncateRunes(strings.TrimSpace(item.Name), 65)
		item.Code = truncateRunes(strings.TrimSpace(item.Code), 20)
		item.Sku = truncateRunes(strings.TrimSpace(item.Sku), 20)
		item.Description = truncateRunes(strings.TrimSpace(item.Description), 150)
		item.BrandName = truncateRunes(strings.TrimSpace(item.BrandName), 65)
		item.CategoryName = truncateRunes(strings.TrimSpace(item.CategoryName), 65)
		if item.Name == "" {
			warnings = append(warnings, fmt.Sprintf("Se omitió el producto %d porque no tiene nombre.", index+1))
			continue
		}
		if item.Cost < 0 || math.IsNaN(item.Cost) || math.IsInf(item.Cost, 0) {
			warnings = append(warnings, fmt.Sprintf("Se omitió %q porque tiene un costo inválido.", item.Name))
			continue
		}
		match := matchAIProduct(item, products)
		if match != nil {
			productID := match.ID
			item.ExistingProductID = &productID
			item.Action = "update_price"
			item.ProfitMargin = match.ProfitMargin
		} else {
			item.ExistingProductID = nil
			item.Action = "create"
			item.ProfitMargin = margin
		}
		item.SuggestedPrice = math.Round(item.Cost*(1+item.ProfitMargin/100)*100) / 100
		resolved = append(resolved, item)
	}
	return resolved, warnings
}

func (s *aiImportService) Commit(request requests.AICommitRequest) (AICommitResult, error) {
	if err := request.Validate(); err != nil {
		return AICommitResult{}, err
	}
	result := AICommitResult{}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		priceService, canSetPrice := s.priceLists.(TransactionalPriceListService)
		for _, item := range request.Items {
			brandName := truncateRunes(strings.TrimSpace(item.BrandName), 65)
			if brandName == "" {
				brandName = "Sin marca"
			}
			brand, created, err := findOrCreateBrand(tx, brandName)
			if err != nil {
				return err
			}
			if created {
				result.CreatedBrands++
			}

			categoryName := truncateRunes(strings.TrimSpace(item.CategoryName), 65)
			if categoryName == "" {
				categoryName = "General"
			}
			category, created, err := findOrCreateCategory(tx, categoryName)
			if err != nil {
				return err
			}
			if created {
				result.CreatedCategories++
			}

			switch item.Action {
			case "update_price":
				if item.ExistingProductID == nil {
					return fmt.Errorf("existing_product_id es obligatorio para update_price")
				}
				var product models.Product
				if err := tx.First(&product, *item.ExistingProductID).Error; err != nil {
					return fmt.Errorf("producto con ID %d no encontrado", *item.ExistingProductID)
				}
				if !canSetPrice {
					return errors.New("el servicio de precios no permite actualización transaccional")
				}
				if _, err := priceService.SetPriceInTransaction(tx, product.ID, item.Cost, item.SalePrice, time.Now()); err != nil {
					return err
				}
				result.UpdatedPrices++
			case "create":
				cleanName := truncateRunes(strings.TrimSpace(item.Name), 65)
				rawCode := truncateRunes(strings.TrimSpace(item.Code), 20)

				// Idempotencia: si ya existe un producto con el mismo código o nombre (incluso duplicado dentro del mismo archivo), actualizar su precio en lugar de duplicar.
				var existing models.Product
				var findErr error
				if rawCode != "" {
					findErr = tx.Where("LOWER(code) = ? OR LOWER(name) = ?", strings.ToLower(rawCode), strings.ToLower(cleanName)).First(&existing).Error
				} else {
					findErr = tx.Where("LOWER(name) = ?", strings.ToLower(cleanName)).First(&existing).Error
				}
				if findErr == nil {
					if item.SalePrice > 0 || item.Cost > 0 {
						if !canSetPrice {
							return errors.New("el servicio de precios no permite actualización transaccional")
						}
						if _, err := priceService.SetPriceInTransaction(tx, existing.ID, item.Cost, item.SalePrice, time.Now()); err != nil {
							return err
						}
					}
					result.UpdatedPrices++
					continue
				}
				if !errors.Is(findErr, gorm.ErrRecordNotFound) {
					return findErr
				}

				code := rawCode
				if code == "" {
					var err error
					code, err = generateUniqueProductCode(tx)
					if err != nil {
						return err
					}
				}
				product := models.Product{
					Name:         cleanName,
					Code:         truncateRunes(code, 20),
					Sku:          truncateRunes(strings.TrimSpace(item.Sku), 20),
					Description:  truncateRunes(strings.TrimSpace(item.Description), 150),
					ProfitMargin: item.ProfitMargin,
					CategoryID:   category.ID,
					BrandID:      brand.ID,
				}
				if err := tx.Create(&product).Error; err != nil {
					return err
				}
				if err := tx.Create(&models.ProductStock{ProductID: product.ID, Quantity: 0}).Error; err != nil {
					return err
				}
				if item.SalePrice > 0 || item.Cost > 0 {
					if !canSetPrice {
						return errors.New("el servicio de precios no permite actualización transaccional")
					}
					if _, err := priceService.SetPriceInTransaction(tx, product.ID, item.Cost, item.SalePrice, time.Now()); err != nil {
						return err
					}
				}
				result.CreatedProducts++
			default:
				return fmt.Errorf("acción no válida: %s", item.Action)
			}
		}
		return nil
	})
	return result, err
}

func parseAIImportFile(filename string, data []byte) (string, AIContent, error) {
	extension := strings.ToLower(filepath.Ext(filename))
	switch extension {
	case ".csv":
		rows, err := readCSVRows(data)
		if err != nil {
			return "", AIContent{}, fmt.Errorf("CSV inválido: %w", err)
		}
		return "csv", AIContent{Text: "Datos CSV:\n" + compactRows(rows)}, nil
	case ".xlsx":
		rows, err := readXLSXRows(data)
		if err != nil {
			return "", AIContent{}, fmt.Errorf("Excel inválido: %w", err)
		}
		return "excel", AIContent{Text: "Datos Excel:\n" + compactRows(rows)}, nil
	case ".jpg", ".jpeg", ".png", ".webp":
		mimeType := mime.TypeByExtension(extension)
		if mimeType == "" {
			mimeType = "image/jpeg"
		}
		return "image", AIContent{
			Text:     "Analizá la imagen adjunta y extraé los productos visibles.",
			ImageURL: "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data),
		}, nil
	case ".pdf":
		text, err := extractPDFText(data)
		if err != nil {
			return "", AIContent{}, err
		}
		if strings.TrimSpace(text) == "" {
			return "", AIContent{}, fmt.Errorf("el PDF no contiene texto legible (posiblemente escaneado); subí una foto o captura de la página")
		}
		return "pdf", AIContent{Text: "Texto extraído del PDF:\n" + truncateRunes(text, 60000)}, nil
	default:
		return "", AIContent{}, fmt.Errorf("formato no soportado: use .xlsx, .csv, .jpg, .jpeg, .png, .webp o .pdf")
	}
}

func readCSVRows(data []byte) ([][]string, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	var rows [][]string
	for len(rows) < maxImportRows {
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if nonEmptyRow(row) {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func readXLSXRows(data []byte) ([][]string, error) {
	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	sheets := file.GetSheetList()
	if len(sheets) == 0 {
		return nil, errors.New("el libro no tiene hojas")
	}
	rawRows, err := file.GetRows(sheets[0])
	if err != nil {
		return nil, err
	}
	rows := make([][]string, 0, maxImportRows)
	for _, row := range rawRows {
		if nonEmptyRow(row) {
			rows = append(rows, row)
			if len(rows) == maxImportRows {
				break
			}
		}
	}
	return rows, nil
}

func compactRows(rows [][]string) string {
	var builder strings.Builder
	for _, row := range rows {
		values := make([]string, len(row))
		for i, value := range row {
			values[i] = strings.ReplaceAll(strings.ReplaceAll(value, "\t", " "), "\n", " ")
		}
		builder.WriteString(strings.Join(values, "\t"))
		builder.WriteByte('\n')
	}
	return builder.String()
}

func nonEmptyRow(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return true
		}
	}
	return false
}

func extractPDFText(data []byte) (string, error) {
	tempDir, err := os.MkdirTemp("", "libreria-ai-pdf-*")
	if err != nil {
		return "", fmt.Errorf("no se pudo preparar la lectura del PDF: %w", err)
	}
	defer os.RemoveAll(tempDir)
	if err := api.ExtractContent(bytes.NewReader(data), tempDir, "input.pdf", nil, model.NewDefaultConfiguration()); err != nil {
		return "", fmt.Errorf("no se pudo leer el PDF: %w", err)
	}
	files, err := os.ReadDir(tempDir)
	if err != nil {
		return "", fmt.Errorf("no se pudo leer el contenido extraído del PDF: %w", err)
	}
	var extracted strings.Builder
	for _, file := range files {
		if file.IsDir() {
			continue
		}
		content, err := os.ReadFile(filepath.Join(tempDir, file.Name()))
		if err != nil {
			return "", fmt.Errorf("no se pudo leer el contenido del PDF: %w", err)
		}
		extracted.WriteString(extractPDFTextOperators(string(content)))
	}
	return extracted.String(), nil
}

var pdfTextOperatorPattern = regexp.MustCompile(`(?s)\((?:\\.|[^\\)])*\)\s*Tj|\[(.*?)\]\s*TJ`)
var pdfLiteralPattern = regexp.MustCompile(`\((?:\\.|[^\\)])*\)`)

func extractPDFTextOperators(content string) string {
	var result strings.Builder
	for _, match := range pdfTextOperatorPattern.FindAllString(content, -1) {
		for _, literal := range pdfLiteralPattern.FindAllString(match, -1) {
			text := strings.TrimSuffix(strings.TrimPrefix(literal, "("), ")")
			text = strings.NewReplacer(`\(`, `(`, `\)`, `)`, `\\`, `\`, `\n`, "\n", `\r`, "\r", `\t`, "\t").Replace(text)
			result.WriteString(text)
			result.WriteByte(' ')
		}
	}
	return result.String()
}

func buildAIImportPrompt(margin float64, brands []models.Brand, categories []models.Category, products []models.Product) (string, error) {
	type catalogProduct struct {
		ID   uint   `json:"id"`
		Name string `json:"name"`
		Code string `json:"code"`
		Sku  string `json:"sku"`
	}
	catalogProducts := make([]catalogProduct, 0, len(products))
	for _, product := range products {
		catalogProducts = append(catalogProducts, catalogProduct{
			ID: product.ID, Name: product.Name, Code: product.Code, Sku: product.Sku,
		})
	}
	catalog, err := json.Marshal(map[string]interface{}{
		"brands":     brands,
		"categories": categories,
		"products":   catalogProducts,
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`Sos un asistente de importación para un comercio argentino de librería, regalería, juguetería y golosinas.
Extraé cada producto identificable del contenido. Respondé exclusivamente un objeto JSON con la forma {"items":[...]}.
Cada ítem debe tener name (máximo 65 caracteres), code (máximo 20), sku (máximo 20), description (máximo 150), brand_name, category_name y cost (número >= 0). Si un dato no figura, usá texto vacío y cost 0. No inventes productos ni costos.
Usá nombres de marca y categoría compatibles con el catálogo cuando corresponda. El margen por defecto es %.2f%%.
Catálogo actual (referencia para identificar marcas, categorías y productos existentes): %s`, margin, string(catalog)), nil
}

func matchAIProduct(item AIParseItem, products []models.Product) *models.Product {
	if strings.TrimSpace(item.Code) != "" {
		for i := range products {
			if strings.EqualFold(strings.TrimSpace(products[i].Code), strings.TrimSpace(item.Code)) {
				return &products[i]
			}
		}
		return nil
	}
	normalizedName := normalizeProductName(item.Name)
	for i := range products {
		if normalizeProductName(products[i].Name) == normalizedName {
			return &products[i]
		}
	}
	return nil
}

func normalizeProductName(name string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(name))), " ")
}

func truncateRunes(value string, limit int) string {
	if !utf8.ValidString(value) {
		value = strings.ToValidUTF8(value, "")
	}
	runes := []rune(value)
	if len(runes) > limit {
		return string(runes[:limit])
	}
	return value
}

func findOrCreateBrand(tx *gorm.DB, name string) (models.Brand, bool, error) {
	var brand models.Brand
	err := tx.Where("LOWER(name) = ?", strings.ToLower(name)).First(&brand).Error
	if err == nil {
		return brand, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return models.Brand{}, false, err
	}
	brand = models.Brand{Name: name}
	if err := tx.Create(&brand).Error; err != nil {
		return models.Brand{}, false, err
	}
	return brand, true, nil
}

func findOrCreateCategory(tx *gorm.DB, name string) (models.Category, bool, error) {
	var category models.Category
	err := tx.Where("LOWER(name) = ?", strings.ToLower(name)).First(&category).Error
	if err == nil {
		return category, false, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return models.Category{}, false, err
	}
	category = models.Category{Name: name}
	if err := tx.Create(&category).Error; err != nil {
		return models.Category{}, false, err
	}
	return category, true, nil
}

func generateUniqueProductCode(tx *gorm.DB) (string, error) {
	for attempt := 0; attempt < 10; attempt++ {
		randomBytes := make([]byte, 3)
		if _, err := rand.Read(randomBytes); err != nil {
			return "", fmt.Errorf("no se pudo generar un código de producto: %w", err)
		}
		candidate := fmt.Sprintf("AI-%X", randomBytes)
		var count int64
		if err := tx.Model(&models.Product{}).Where("LOWER(code) = ?", strings.ToLower(candidate)).Count(&count).Error; err != nil {
			return "", err
		}
		if count == 0 {
			return candidate, nil
		}
	}
	return "", errors.New("no se pudo generar un código de producto único")
}
