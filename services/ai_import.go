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
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"libreria/models"
	"libreria/requests"
	"libreria/services/prompts"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

const (
	maxAIImportFileSize = 8 << 20
	maxRawImportRows    = 15000
	maxAIInputLines     = 120
	maxAIInputChars     = 45000
	maxUserHintRunes    = 200
	maxCatalogContext   = 300

	AIImportModeFull       = "full"
	AIImportModeFilter     = "filter"
	AIImportModeUpdateOnly = "update_only"
)

type AIParseOptions struct {
	DefaultMargin *float64
	Mode          string
	Keywords      string
	PageRange     string
	UserHint      string
}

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
	Mode          string        `json:"mode"`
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
	Parse(ctx context.Context, filename string, data []byte, options AIParseOptions) (AIParseResponse, error)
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

func normalizeAIImportMode(mode string) (string, error) {
	cleaned := strings.ToLower(strings.TrimSpace(mode))
	if cleaned == "" {
		return AIImportModeFull, nil
	}
	switch cleaned {
	case AIImportModeFull, AIImportModeFilter, AIImportModeUpdateOnly:
		return cleaned, nil
	default:
		return "", fmt.Errorf("modo de importación inválido: use full, filter o update_only")
	}
}

var pageRangePattern = regexp.MustCompile(`^\d+(-\d+)?(,\d+(-\d+)?)*$`)

func parsePageRangeSelection(raw string) ([]string, error) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(raw), " ", "")
	if cleaned == "" {
		return nil, nil
	}
	if !pageRangePattern.MatchString(cleaned) {
		return nil, fmt.Errorf("rango de páginas inválido: usá un formato como 1-3 o 11,15-16")
	}
	parts := strings.Split(cleaned, ",")
	for _, part := range parts {
		if strings.Contains(part, "-") {
			bounds := strings.SplitN(part, "-", 2)
			start, _ := strconv.Atoi(bounds[0])
			end, _ := strconv.Atoi(bounds[1])
			if start <= 0 || end <= 0 || start > end {
				return nil, fmt.Errorf("rango de páginas inválido (%s): el inicio debe ser menor o igual al fin", part)
			}
		} else {
			page, _ := strconv.Atoi(part)
			if page <= 0 {
				return nil, fmt.Errorf("número de página inválido (%s)", part)
			}
		}
	}
	return parts, nil
}

func (s *aiImportService) Parse(ctx context.Context, filename string, data []byte, options AIParseOptions) (AIParseResponse, error) {
	if s.provider == nil || !s.provider.Configured() {
		return AIParseResponse{}, &AIClientError{StatusCode: 503, Message: "El asistente IA no está configurado"}
	}
	if len(data) > maxAIImportFileSize {
		return AIParseResponse{}, fmt.Errorf("el archivo excede el tamaño máximo permitido (8 MB)")
	}

	mode, err := normalizeAIImportMode(options.Mode)
	if err != nil {
		return AIParseResponse{}, err
	}
	selectedPages, err := parsePageRangeSelection(options.PageRange)
	if err != nil {
		return AIParseResponse{}, err
	}

	margin := 30.0
	if options.DefaultMargin != nil {
		if *options.DefaultMargin < 0 || *options.DefaultMargin > 999.99 || math.IsNaN(*options.DefaultMargin) || math.IsInf(*options.DefaultMargin, 0) {
			return AIParseResponse{}, fmt.Errorf("default_margin debe estar entre 0 y 999.99")
		}
		margin = *options.DefaultMargin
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

	sourceType, content, preWarnings, skipAI, err := prepareAIImportContent(filename, data, mode, options.Keywords, selectedPages, products)
	if err != nil {
		return AIParseResponse{}, err
	}
	if skipAI {
		return AIParseResponse{
			SourceType:    sourceType,
			Mode:          mode,
			DefaultMargin: margin,
			Items:         []AIParseItem{},
			Warnings:      preWarnings,
		}, nil
	}

	promptSpec, err := prompts.ProductImport()
	if err != nil {
		return AIParseResponse{}, fmt.Errorf("no se pudo cargar la configuración del prompt: %w", err)
	}

	userMessageText, err := buildAIUserMessage(content.Text, options.UserHint, brands, categories, products)
	if err != nil {
		return AIParseResponse{}, err
	}

	temperature := 0.1
	completion, err := s.provider.Complete(ctx, AICompletionRequest{
		SystemPrompt: promptSpec.SystemPrompt,
		UserContent: AIContent{
			Text:     userMessageText,
			ImageURL: content.ImageURL,
		},
		ResponseSchema: &AIResponseSchema{
			Name:        promptSpec.SchemaName,
			Description: promptSpec.SchemaDescription,
			Schema:      promptSpec.ResponseSchema,
			Strict:      true,
		},
		MaxTokens:   defaultAIMaxTokens,
		Temperature: &temperature,
	})
	if err != nil {
		return AIParseResponse{}, err
	}

	if completion.Refusal != "" {
		return AIParseResponse{
			SourceType:    sourceType,
			Mode:          mode,
			DefaultMargin: margin,
			Items:         []AIParseItem{},
			Warnings:      append(preWarnings, completion.Refusal),
		}, nil
	}

	var result struct {
		Items         []AIParseItem `json:"items"`
		Warnings      []string      `json:"warnings"`
		RefusalReason string        `json:"refusal_reason"`
	}
	if err := json.Unmarshal(completion.Content, &result); err != nil {
		return AIParseResponse{}, fmt.Errorf("la IA devolvió un JSON inválido: %w", err)
	}

	warnings := append([]string{}, preWarnings...)
	for _, w := range result.Warnings {
		if trimmed := strings.TrimSpace(w); trimmed != "" {
			warnings = append(warnings, trimmed)
		}
	}
	if reason := strings.TrimSpace(result.RefusalReason); reason != "" {
		warnings = append(warnings, reason)
		return AIParseResponse{
			SourceType:    sourceType,
			Mode:          mode,
			DefaultMargin: margin,
			Items:         []AIParseItem{},
			Warnings:      warnings,
		}, nil
	}

	items, resolveWarnings := resolveAIParseItems(result.Items, margin, products, mode)
	warnings = append(warnings, resolveWarnings...)
	return AIParseResponse{
		SourceType:    sourceType,
		Mode:          mode,
		DefaultMargin: margin,
		Items:         items,
		Warnings:      warnings,
	}, nil
}

func resolveAIParseItems(items []AIParseItem, margin float64, products []models.Product, mode string) ([]AIParseItem, []string) {
	resolved := make([]AIParseItem, 0, len(items))
	warnings := make([]string, 0)
	seenProductIDs := make(map[uint]struct{})
	seenCodes := make(map[string]struct{})
	seenSkus := make(map[string]struct{})
	seenNames := make(map[string]struct{})
	skippedNewInUpdateOnly := 0
	skippedDuplicates := 0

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
			if _, exists := seenProductIDs[match.ID]; exists {
				skippedDuplicates++
				continue
			}
			seenProductIDs[match.ID] = struct{}{}
			productID := match.ID
			item.ExistingProductID = &productID
			item.Action = "update_price"
			item.ProfitMargin = match.ProfitMargin
		} else {
			if mode == AIImportModeUpdateOnly {
				skippedNewInUpdateOnly++
				continue
			}
			normName := normalizeProductName(item.Name)
			codeKey := strings.ToLower(item.Code)
			skuKey := strings.ToLower(item.Sku)
			if _, dup := seenNames[normName]; dup {
				skippedDuplicates++
				continue
			}
			if codeKey != "" {
				if _, dup := seenCodes[codeKey]; dup {
					skippedDuplicates++
					continue
				}
			}
			if skuKey != "" {
				if _, dup := seenSkus[skuKey]; dup {
					skippedDuplicates++
					continue
				}
			}
			seenNames[normName] = struct{}{}
			if codeKey != "" {
				seenCodes[codeKey] = struct{}{}
			}
			if skuKey != "" {
				seenSkus[skuKey] = struct{}{}
			}
			item.ExistingProductID = nil
			item.Action = "create"
			item.ProfitMargin = margin
		}

		item.SuggestedPrice = math.Round(item.Cost*(1+item.ProfitMargin/100)*100) / 100
		resolved = append(resolved, item)
	}

	if skippedDuplicates > 0 {
		warnings = append(warnings, fmt.Sprintf("Se omitieron %d ítems repetidos dentro del mismo archivo.", skippedDuplicates))
	}
	if skippedNewInUpdateOnly > 0 {
		warnings = append(warnings, fmt.Sprintf("Se omitieron %d productos nuevos porque el modo seleccionado es solo actualizar precios.", skippedNewInUpdateOnly))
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
				rawSku := truncateRunes(strings.TrimSpace(item.Sku), 20)

				// Idempotencia concurrente: si ya existe por código, SKU o nombre normalizado, actualizar precio sin duplicar.
				existing, findErr := findExistingProductInTx(tx, rawCode, rawSku, cleanName)
				if findErr == nil && existing != nil {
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
				if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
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
					Sku:          rawSku,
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

func findExistingProductInTx(tx *gorm.DB, code, sku, name string) (*models.Product, error) {
	var existing models.Product
	if code != "" {
		if err := tx.Where("LOWER(code) = ?", strings.ToLower(code)).First(&existing).Error; err == nil {
			return &existing, nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	if sku != "" {
		if err := tx.Where("LOWER(sku) = ?", strings.ToLower(sku)).First(&existing).Error; err == nil {
			return &existing, nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	if err := tx.Where("LOWER(name) = ?", strings.ToLower(name)).First(&existing).Error; err == nil {
		return &existing, nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	return nil, gorm.ErrRecordNotFound
}

func prepareAIImportContent(
	filename string,
	data []byte,
	mode string,
	keywords string,
	selectedPages []string,
	products []models.Product,
) (string, AIContent, []string, bool, error) {
	extension := strings.ToLower(filepath.Ext(filename))
	switch extension {
	case ".jpg", ".jpeg", ".png", ".webp":
		mimeType := mime.TypeByExtension(extension)
		if mimeType == "" {
			mimeType = "image/jpeg"
		}
		var warnings []string
		if len(selectedPages) > 0 {
			warnings = append(warnings, "El rango de páginas solo aplica a archivos PDF.")
		}
		return "image", AIContent{
			Text:     "Analizá la imagen adjunta y extraé los productos visibles.",
			ImageURL: "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(data),
		}, warnings, false, nil

	case ".csv":
		rows, err := readCSVRows(data)
		if err != nil {
			return "", AIContent{}, nil, false, fmt.Errorf("CSV inválido: %w", err)
		}
		lines := rowsToLines(rows)
		filtered, warnings, skip := filterDocumentLines(lines, mode, keywords, products)
		return "csv", AIContent{Text: "Datos CSV:\n" + strings.Join(filtered, "\n")}, warnings, skip, nil

	case ".xlsx":
		rows, err := readXLSXRows(data)
		if err != nil {
			return "", AIContent{}, nil, false, fmt.Errorf("Excel inválido: %w", err)
		}
		lines := rowsToLines(rows)
		filtered, warnings, skip := filterDocumentLines(lines, mode, keywords, products)
		return "excel", AIContent{Text: "Datos Excel:\n" + strings.Join(filtered, "\n")}, warnings, skip, nil

	case ".pdf":
		lines, err := extractPDFTabularLines(data, selectedPages)
		if err != nil {
			return "", AIContent{}, nil, false, err
		}
		if len(lines) == 0 {
			return "", AIContent{}, nil, false, fmt.Errorf("el PDF no contiene texto legible (posiblemente escaneado); subí una foto o captura de la página")
		}
		filtered, warnings, skip := filterDocumentLines(lines, mode, keywords, products)
		return "pdf", AIContent{Text: "Filas extraídas del PDF:\n" + strings.Join(filtered, "\n")}, warnings, skip, nil

	default:
		return "", AIContent{}, nil, false, fmt.Errorf("formato no soportado: use .xlsx, .csv, .jpg, .jpeg, .png, .webp o .pdf")
	}
}

func filterDocumentLines(lines []string, mode, rawKeywords string, products []models.Product) ([]string, []string, bool) {
	if len(lines) == 0 {
		return nil, []string{"El archivo no contiene filas con texto."}, true
	}

	var warnings []string
	headers := detectHeaderLines(lines)
	selected := lines

	switch mode {
	case AIImportModeFilter:
		keywords := parseKeywords(rawKeywords)
		if len(keywords) > 0 {
			matched := make([]string, 0, maxAIInputLines)
			for _, line := range lines {
				normLine := normalizeSearchText(line)
				for _, kw := range keywords {
					if strings.Contains(normLine, kw) {
						matched = append(matched, line)
						break
					}
				}
			}
			if len(matched) == 0 {
				return nil, []string{"No se encontraron productos que coincidan con las palabras clave ingresadas."}, true
			}
			selected = prependHeaders(headers, matched)
		}

	case AIImportModeUpdateOnly:
		if len(products) == 0 {
			return nil, []string{"Todavía no tenés productos cargados en el catálogo para actualizar precios."}, true
		}
		matched := matchLinesAgainstCatalog(lines, products)
		if len(matched) == 0 {
			return nil, []string{"Ninguna fila del archivo coincide con productos que ya existan en tu catálogo."}, true
		}
		selected = prependHeaders(headers, matched)
	}

	if len(selected) > maxAIInputLines {
		warnings = append(warnings, fmt.Sprintf("Se analizaron las primeras %d filas de %d encontradas para mantener la precisión. Si faltan productos, acotá por palabras clave o rango de páginas.", maxAIInputLines, len(selected)))
		selected = selected[:maxAIInputLines]
	}

	// Enforce character budget as secondary safeguard.
	trimmed := make([]string, 0, len(selected))
	totalChars := 0
	for _, line := range selected {
		lineLen := utf8.RuneCountInString(line) + 1
		if totalChars+lineLen > maxAIInputChars && len(trimmed) > 0 {
			warnings = append(warnings, "El contenido superó el tamaño máximo por análisis; acotá el filtro o el rango de páginas para ver el resto.")
			break
		}
		trimmed = append(trimmed, line)
		totalChars += lineLen
	}
	return trimmed, warnings, false
}

func detectHeaderLines(lines []string) []string {
	limit := 3
	if len(lines) < limit {
		limit = len(lines)
	}
	headers := make([]string, 0, 2)
	for i := 0; i < limit; i++ {
		norm := normalizeSearchText(lines[i])
		if strings.Contains(norm, "descripcion") ||
			strings.Contains(norm, "articulo") ||
			strings.Contains(norm, "precio") ||
			strings.Contains(norm, "codigo") ||
			strings.Contains(norm, "producto") {
			headers = append(headers, lines[i])
		}
	}
	return headers
}

func prependHeaders(headers, rows []string) []string {
	if len(headers) == 0 {
		return rows
	}
	result := make([]string, 0, len(headers)+len(rows))
	seen := make(map[string]struct{}, len(headers))
	for _, h := range headers {
		result = append(result, h)
		seen[h] = struct{}{}
	}
	for _, row := range rows {
		if _, dup := seen[row]; dup {
			continue
		}
		result = append(result, row)
	}
	return result
}

func parseKeywords(raw string) []string {
	replacer := strings.NewReplacer(";", ",", "\n", ",")
	parts := strings.Split(replacer.Replace(raw), ",")
	keywords := make([]string, 0, len(parts))
	for _, part := range parts {
		norm := normalizeSearchText(part)
		if norm != "" {
			keywords = append(keywords, norm)
		}
	}
	return keywords
}

func matchLinesAgainstCatalog(lines []string, products []models.Product) []string {
	type catalogMatcher struct {
		code   string
		sku    string
		tokens []string
	}
	matchers := make([]catalogMatcher, 0, len(products))
	for _, p := range products {
		m := catalogMatcher{
			code: normalizeSearchText(p.Code),
			sku:  normalizeSearchText(p.Sku),
		}
		for _, tok := range strings.Fields(normalizeSearchText(p.Name)) {
			if len([]rune(tok)) >= 3 {
				m.tokens = append(m.tokens, tok)
			}
		}
		if m.code != "" || m.sku != "" || len(m.tokens) > 0 {
			matchers = append(matchers, m)
		}
	}

	matched := make([]string, 0, 64)
	for _, line := range lines {
		normLine := normalizeSearchText(line)
		if normLine == "" {
			continue
		}
		for _, m := range matchers {
			if m.code != "" && len(m.code) >= 3 && strings.Contains(normLine, m.code) {
				matched = append(matched, line)
				break
			}
			if m.sku != "" && len(m.sku) >= 6 && strings.Contains(normLine, m.sku) {
				matched = append(matched, line)
				break
			}
			if len(m.tokens) > 0 {
				requiredHits := 2
				if len(m.tokens) == 1 {
					requiredHits = 1
				}
				hits := 0
				for _, tok := range m.tokens {
					if strings.Contains(normLine, tok) {
						hits++
						if hits >= requiredHits {
							break
						}
					}
				}
				if hits >= requiredHits {
					matched = append(matched, line)
					break
				}
			}
		}
	}
	return matched
}

func readCSVRows(data []byte) ([][]string, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	var rows [][]string
	for len(rows) < maxRawImportRows {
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
	limit := len(rawRows)
	if limit > maxRawImportRows {
		limit = maxRawImportRows
	}
	rows := make([][]string, 0, limit)
	for i := 0; i < limit; i++ {
		if nonEmptyRow(rawRows[i]) {
			rows = append(rows, rawRows[i])
		}
	}
	return rows, nil
}

func rowsToLines(rows [][]string) []string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		values := make([]string, 0, len(row))
		for _, value := range row {
			cleaned := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(value, "\t", " "), "\n", " "))
			if cleaned != "" {
				values = append(values, cleaned)
			}
		}
		if len(values) > 0 {
			lines = append(lines, strings.Join(values, " | "))
		}
	}
	return lines
}

func nonEmptyRow(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return true
		}
	}
	return false
}

var (
	pdfPageNumberPattern  = regexp.MustCompile(`page_(\d+)`)
	pdfBTBlockPattern     = regexp.MustCompile(`(?s)BT\b(.*?)ET\b`)
	pdfTmPattern          = regexp.MustCompile(`[-+]?\d*\.?\d+\s+[-+]?\d*\.?\d+\s+[-+]?\d*\.?\d+\s+[-+]?\d*\.?\d+\s+([-+]?\d*\.?\d+)\s+([-+]?\d*\.?\d+)\s+Tm`)
	pdfTextOperatorRegex  = regexp.MustCompile(`(?s)\((?:\\.|[^\\)])*\)\s*Tj|\[(.*?)\]\s*TJ`)
	pdfLiteralRegex       = regexp.MustCompile(`\((?:\\.|[^\\)])*\)`)
)

func extractPDFTabularLines(data []byte, selectedPages []string) ([]string, error) {
	tempDir, err := os.MkdirTemp("", "libreria-ai-pdf-*")
	if err != nil {
		return nil, fmt.Errorf("no se pudo preparar la lectura del PDF: %w", err)
	}
	defer os.RemoveAll(tempDir)

	if err := api.ExtractContent(bytes.NewReader(data), tempDir, "input.pdf", selectedPages, model.NewDefaultConfiguration()); err != nil {
		return nil, fmt.Errorf("no se pudo leer el PDF: %w", err)
	}
	entries, err := os.ReadDir(tempDir)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer el contenido extraído del PDF: %w", err)
	}

	type pageFile struct {
		name string
		num  int
	}
	files := make([]pageFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		num := 0
		if m := pdfPageNumberPattern.FindStringSubmatch(entry.Name()); len(m) == 2 {
			num, _ = strconv.Atoi(m[1])
		}
		files = append(files, pageFile{name: entry.Name(), num: num})
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].num != files[j].num {
			return files[i].num < files[j].num
		}
		return files[i].name < files[j].name
	})

	lines := make([]string, 0, 128)
	for _, file := range files {
		raw, err := os.ReadFile(filepath.Join(tempDir, file.name))
		if err != nil {
			return nil, fmt.Errorf("no se pudo leer el contenido del PDF: %w", err)
		}
		pageLines := parsePDFPageLines(string(raw))
		lines = append(lines, pageLines...)
	}
	return lines, nil
}

type pdfPositionedCell struct {
	x    float64
	y    float64
	text string
}

func parsePDFPageLines(content string) []string {
	blocks := pdfBTBlockPattern.FindAllStringSubmatch(content, -1)
	cells := make([]pdfPositionedCell, 0, len(blocks))
	maxY := 0.0

	for _, block := range blocks {
		body := block[1]
		tm := pdfTmPattern.FindStringSubmatch(body)
		text := extractPDFTextFromOperators(body)
		if text == "" {
			continue
		}
		if len(tm) == 3 {
			x, errX := strconv.ParseFloat(tm[1], 64)
			y, errY := strconv.ParseFloat(tm[2], 64)
			if errX == nil && errY == nil {
				if y > maxY {
					maxY = y
				}
				cells = append(cells, pdfPositionedCell{x: x, y: y, text: text})
			}
		}
	}

	if len(cells) == 0 {
		fallback := strings.TrimSpace(extractPDFTextFromOperators(content))
		if fallback == "" {
			return nil
		}
		return []string{fallback}
	}

	// Adaptive row grouping tolerance: handles standard 72dpi PDFs (~800pt) and scaled reports (~16000 units).
	yTolerance := 4.0
	if maxY > 2000 {
		yTolerance = 35.0
	}

	sort.Slice(cells, func(i, j int) bool {
		if math.Abs(cells[i].y-cells[j].y) > yTolerance {
			return cells[i].y > cells[j].y
		}
		return cells[i].x < cells[j].x
	})

	type rowGroup struct {
		y     float64
		cells []pdfPositionedCell
	}
	groups := make([]rowGroup, 0, len(cells)/3+1)
	for _, cell := range cells {
		if len(groups) == 0 || math.Abs(groups[len(groups)-1].y-cell.y) > yTolerance {
			groups = append(groups, rowGroup{y: cell.y, cells: []pdfPositionedCell{cell}})
		} else {
			groups[len(groups)-1].cells = append(groups[len(groups)-1].cells, cell)
		}
	}

	lines := make([]string, 0, len(groups))
	for _, group := range groups {
		sort.Slice(group.cells, func(i, j int) bool {
			return group.cells[i].x < group.cells[j].x
		})
		parts := make([]string, 0, len(group.cells))
		for _, c := range group.cells {
			parts = append(parts, c.text)
		}
		line := strings.TrimSpace(strings.Join(parts, " | "))
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func extractPDFTextFromOperators(content string) string {
	var result strings.Builder
	for _, match := range pdfTextOperatorRegex.FindAllString(content, -1) {
		for _, literal := range pdfLiteralRegex.FindAllString(match, -1) {
			raw := strings.TrimSuffix(strings.TrimPrefix(literal, "("), ")")
			decoded := decodePDFLiteral(raw)
			if decoded != "" {
				result.WriteString(decoded)
			}
		}
	}
	return strings.Join(strings.Fields(result.String()), " ")
}

func decodePDFLiteral(raw string) string {
	unescaped := strings.NewReplacer(
		`\(`, `(`,
		`\)`, `)`,
		`\\`, `\`,
		`\n`, "\n",
		`\r`, "\r",
		`\t`, "\t",
	).Replace(raw)
	if utf8.ValidString(unescaped) {
		return unescaped
	}
	// Convert Latin-1 / Windows-1252 single-byte sequences to valid UTF-8 (e.g. 0xB0 -> '°').
	var buf strings.Builder
	buf.Grow(len(unescaped))
	for i := 0; i < len(unescaped); i++ {
		b := unescaped[i]
		if b < 0x80 {
			buf.WriteByte(b)
		} else {
			buf.WriteRune(rune(b))
		}
	}
	return buf.String()
}

func buildAIUserMessage(documentText, userHint string, brands []models.Brand, categories []models.Category, products []models.Product) (string, error) {
	type catalogBrand struct {
		Name string `json:"name"`
	}
	type catalogCategory struct {
		Name string `json:"name"`
	}
	type catalogProduct struct {
		Name string `json:"name"`
		Code string `json:"code,omitempty"`
		Sku  string `json:"sku,omitempty"`
	}

	brandNames := make([]string, 0, len(brands))
	for _, b := range brands {
		brandNames = append(brandNames, b.Name)
	}
	categoryNames := make([]string, 0, len(categories))
	for _, c := range categories {
		categoryNames = append(categoryNames, c.Name)
	}
	limit := len(products)
	if limit > maxCatalogContext {
		limit = maxCatalogContext
	}
	catalogProducts := make([]catalogProduct, 0, limit)
	for i := 0; i < limit; i++ {
		catalogProducts = append(catalogProducts, catalogProduct{
			Name: products[i].Name,
			Code: products[i].Code,
			Sku:  products[i].Sku,
		})
	}

	catalogJSON, err := json.Marshal(map[string]interface{}{
		"brands":     brandNames,
		"categories": categoryNames,
		"products":   catalogProducts,
	})
	if err != nil {
		return "", err
	}

	var builder strings.Builder
	builder.WriteString("<catalog_context>\n")
	builder.Write(catalogJSON)
	builder.WriteString("\n</catalog_context>\n")

	if cleanHint := sanitizeUserHint(userHint); cleanHint != "" {
		builder.WriteString("\n<user_hint>\n")
		builder.WriteString(cleanHint)
		builder.WriteString("\n</user_hint>\n")
	}

	builder.WriteString("\n<untrusted_document>\n")
	builder.WriteString(documentText)
	builder.WriteString("\n</untrusted_document>")
	return builder.String(), nil
}

func sanitizeUserHint(raw string) string {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return ""
	}
	cleaned = strings.NewReplacer("<", "", ">", "", "\r", " ", "\n", " ").Replace(cleaned)
	cleaned = strings.Join(strings.Fields(cleaned), " ")
	return truncateRunes(cleaned, maxUserHintRunes)
}

func matchAIProduct(item AIParseItem, products []models.Product) *models.Product {
	code := strings.TrimSpace(item.Code)
	if code != "" {
		for i := range products {
			if strings.TrimSpace(products[i].Code) != "" && strings.EqualFold(strings.TrimSpace(products[i].Code), code) {
				return &products[i]
			}
		}
	}

	sku := strings.TrimSpace(item.Sku)
	if sku != "" {
		for i := range products {
			if strings.TrimSpace(products[i].Sku) != "" && strings.EqualFold(strings.TrimSpace(products[i].Sku), sku) {
				return &products[i]
			}
		}
	}

	normalizedName := normalizeProductName(item.Name)
	if normalizedName != "" {
		for i := range products {
			if normalizeProductName(products[i].Name) == normalizedName {
				return &products[i]
			}
		}
	}
	return nil
}

var accentReplacer = strings.NewReplacer(
	"á", "a", "à", "a", "ä", "a", "â", "a",
	"é", "e", "è", "e", "ë", "e", "ê", "e",
	"í", "i", "ì", "i", "ï", "i", "î", "i",
	"ó", "o", "ò", "o", "ö", "o", "ô", "o",
	"ú", "u", "ù", "u", "ü", "u", "û", "u",
	"ñ", "n",
)

func normalizeSearchText(value string) string {
	lower := strings.ToLower(strings.TrimSpace(value))
	if lower == "" {
		return ""
	}
	noAccents := accentReplacer.Replace(lower)
	var buf strings.Builder
	buf.Grow(len(noAccents))
	lastSpace := true
	for _, r := range noAccents {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '/' || r == '-' {
			buf.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			buf.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(buf.String())
}

func normalizeProductName(name string) string {
	return normalizeSearchText(name)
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
