package services

import (
	"fmt"
	"math"
	"os"
	"strings"

	"libreria/models"
	"libreria/repositories"
	"libreria/requests"
	"libreria/responses"

	"github.com/johnfercher/maroto/v2"
	"github.com/johnfercher/maroto/v2/pkg/components/col"
	"github.com/johnfercher/maroto/v2/pkg/components/image"
	"github.com/johnfercher/maroto/v2/pkg/components/row"
	"github.com/johnfercher/maroto/v2/pkg/components/text"
	"github.com/johnfercher/maroto/v2/pkg/config"
	"github.com/johnfercher/maroto/v2/pkg/consts/align"
	"github.com/johnfercher/maroto/v2/pkg/consts/fontstyle"
	"github.com/johnfercher/maroto/v2/pkg/core"
	"github.com/johnfercher/maroto/v2/pkg/props"
	"gorm.io/gorm"
)

type BudgetService interface {
	GetAllBudgets() ([]responses.BudgetSummaryResponse, error)
	GetBudgetByID(id uint) (responses.BudgetDetailResponse, error)
	CreateBudget(req requests.BudgetRequest) (responses.BudgetDetailResponse, error)
	DeleteBudget(id uint) error
	GeneratePDF(id uint) ([]byte, error)
}

type budgetService struct {
	db         *gorm.DB
	budgetRepo repositories.BudgetRepository
}

func NewBudgetService(db *gorm.DB, budgetRepo repositories.BudgetRepository) BudgetService {
	return &budgetService{
		db:         db,
		budgetRepo: budgetRepo,
	}
}

func (s *budgetService) GetAllBudgets() ([]responses.BudgetSummaryResponse, error) {
	budgets, err := s.budgetRepo.FindAll()
	if err != nil {
		return nil, err
	}

	res := make([]responses.BudgetSummaryResponse, 0, len(budgets))
	for _, b := range budgets {
		res = append(res, responses.BudgetSummaryResponse{
			ID:          b.ID,
			ClientName:  b.ClientName,
			Description: b.Description,
			Total:       b.Total,
			CreatedAt:   b.CreatedAt,
			ItemsCount:  len(b.Items),
			Items:       b.Items,
		})
	}
	return res, nil
}

func (s *budgetService) GetBudgetByID(id uint) (responses.BudgetDetailResponse, error) {
	b, err := s.budgetRepo.FindByID(id)
	if err != nil {
		return responses.BudgetDetailResponse{}, err
	}

	return responses.BudgetDetailResponse{
		ID:          b.ID,
		ClientName:  b.ClientName,
		Description: b.Description,
		Total:       b.Total,
		CreatedAt:   b.CreatedAt,
		UpdatedAt:   b.UpdatedAt,
		Items:       b.Items,
	}, nil
}

func (s *budgetService) CreateBudget(req requests.BudgetRequest) (responses.BudgetDetailResponse, error) {
	model, err := req.ToModel()
	if err != nil {
		return responses.BudgetDetailResponse{}, err
	}

	if err := s.budgetRepo.Create(&model); err != nil {
		return responses.BudgetDetailResponse{}, err
	}

	return responses.BudgetDetailResponse{
		ID:          model.ID,
		ClientName:  model.ClientName,
		Description: model.Description,
		Total:       model.Total,
		CreatedAt:   model.CreatedAt,
		UpdatedAt:   model.UpdatedAt,
		Items:       model.Items,
	}, nil
}

func (s *budgetService) DeleteBudget(id uint) error {
	return s.budgetRepo.Delete(id)
}

func (s *budgetService) GeneratePDF(id uint) ([]byte, error) {
	budget, err := s.budgetRepo.FindByID(id)
	if err != nil {
		return nil, err
	}

	cfg := config.NewBuilder().
		WithPageNumber().
		WithLeftMargin(10).
		WithTopMargin(15).
		WithRightMargin(10).
		Build()

	darkGrayColor := getDarkGrayColor()

	mrt := maroto.New(cfg)
	m := maroto.NewMetricsDecorator(mrt)

	err = m.RegisterHeader(getPageHeader())
	if err != nil {
		return nil, fmt.Errorf("error al registrar encabezado del PDF: %w", err)
	}

	err = m.RegisterFooter(getPageFooter())
	if err != nil {
		return nil, fmt.Errorf("error al registrar pie de página del PDF: %w", err)
	}

	description := budget.Description
	if strings.TrimSpace(description) == "" {
		description = "Sin descripción"
	}

	createdDate := budget.CreatedAt.Format("02/01/2006")
	validUntil := budget.CreatedAt.AddDate(0, 0, 15).Format("02/01/2006")

	m.AddRows(
		text.NewRow(10, fmt.Sprintf("Presupuesto #%d", budget.ID), props.Text{
			Top:   3,
			Style: fontstyle.Bold,
			Align: align.Center,
			Size:  14,
		}),
		text.NewRow(10, fmt.Sprintf("Cliente: %s", budget.ClientName), props.Text{Align: align.Left}),
		text.NewRow(10, fmt.Sprintf("Descripción: %s", description), props.Text{Align: align.Left}),
		text.NewRow(10, fmt.Sprintf("Fecha: %s", createdDate), props.Text{Align: align.Left}),
		text.NewRow(10, fmt.Sprintf("Válido hasta: %s", validUntil), props.Text{Align: align.Left}),
	)

	m.AddRow(7,
		text.NewCol(3, "Lista de productos", props.Text{
			Top:   1.5,
			Size:  9,
			Style: fontstyle.Bold,
			Align: align.Center,
			Color: &props.WhiteColor,
		}),
	).WithStyle(&props.Cell{BackgroundColor: darkGrayColor})

	m.AddRows(renderBudgetItems(budget.Items, budget.Total)...)

	document, err := m.Generate()
	if err != nil {
		return nil, fmt.Errorf("error al generar documento PDF: %w", err)
	}
	return document.GetBytes(), nil
}

func renderBudgetItems(items []models.BudgetItem, total float64) []core.Row {
	rows := []core.Row{
		row.New(4).Add(
			text.NewCol(5, "Producto", props.Text{Size: 9, Align: align.Center, Style: fontstyle.Bold}),
			text.NewCol(2, "Cantidad", props.Text{Size: 9, Align: align.Center, Style: fontstyle.Bold}),
			text.NewCol(3, "Precio unitario", props.Text{Size: 9, Align: align.Center, Style: fontstyle.Bold}),
			text.NewCol(2, "Subtotal", props.Text{Size: 9, Align: align.Center, Style: fontstyle.Bold}),
		),
	}

	var contentsRow []core.Row
	var calculatedTotal float64

	for i, item := range items {
		subtotal := item.Subtotal
		if subtotal == 0 && item.Quantity > 0 && item.UnitPrice > 0 {
			subtotal = math.Round(float64(item.Quantity)*item.UnitPrice*100) / 100
		}
		calculatedTotal += subtotal

		r := row.New(4).Add(
			text.NewCol(5, item.ProductName, props.Text{Size: 8, Align: align.Center}),
			text.NewCol(2, fmt.Sprintf("%d", item.Quantity), props.Text{Size: 8, Align: align.Center}),
			text.NewCol(3, formatCurrency(item.UnitPrice), props.Text{Size: 8, Align: align.Center}),
			text.NewCol(2, formatCurrency(subtotal), props.Text{Size: 8, Align: align.Center}),
		)
		if i%2 == 0 {
			gray := getGrayColor()
			r.WithStyle(&props.Cell{BackgroundColor: gray})
		}

		contentsRow = append(contentsRow, r)
	}

	rows = append(rows, contentsRow...)

	finalTotal := total
	if finalTotal == 0 {
		finalTotal = calculatedTotal
	}

	rows = append(rows, row.New(20).Add(
		col.New(6),
		text.NewCol(2, "Total:", props.Text{
			Top:   5,
			Style: fontstyle.Bold,
			Size:  8,
			Align: align.Right,
		}),
		text.NewCol(4, formatCurrency(finalTotal), props.Text{
			Top:   5,
			Style: fontstyle.Bold,
			Size:  8,
			Align: align.Center,
		}),
	))

	return rows
}

func getPageHeader() core.Row {
	var imageCol core.Col
	if _, err := os.Stat("assets/public/logo.png"); err == nil {
		imageCol = image.NewFromFileCol(3, "assets/public/logo.png", props.Rect{
			Center:  true,
			Percent: 80,
		})
	} else {
		imageCol = text.NewCol(3, "Librería Mariela", props.Text{
			Size:  12,
			Style: fontstyle.Bold,
			Color: getPrimaryColor(),
		})
	}

	return row.New(20).Add(
		imageCol,
		col.New(6),
		col.New(3).Add(
			text.New("Paso de los Andes 902, M5501 Godoy Cruz, Mendoza, Argentina.", props.Text{
				Size:  8,
				Align: align.Right,
				Color: getPrimaryColor(),
			}),
			text.New("Tel: +54 9 2613 37-8438", props.Text{
				Top:   12,
				Style: fontstyle.BoldItalic,
				Size:  8,
				Align: align.Right,
				Color: getBlueColor(),
			}),
		),
	)
}

func getPageFooter() core.Row {
	return row.New(20).Add(
		col.New(12).Add(
			text.New("Tel: +54 9 2613 37-8438", props.Text{
				Top:   14,
				Style: fontstyle.BoldItalic,
				Size:  8,
				Align: align.Left,
				Color: getBlueColor(),
			}),
		),
	)
}

func getDarkGrayColor() *props.Color {
	return &props.Color{
		Red:   55,
		Green: 55,
		Blue:  55,
	}
}

func getGrayColor() *props.Color {
	return &props.Color{
		Red:   200,
		Green: 200,
		Blue:  200,
	}
}

func getBlueColor() *props.Color {
	return &props.Color{
		Red:   6,
		Green: 6,
		Blue:  173,
	}
}

func getPrimaryColor() *props.Color {
	return &props.Color{
		Red:   35,
		Green: 155,
		Blue:  167,
	}
}

func formatCurrency(val float64) string {
	rounded := math.Round(val*100) / 100
	parts := strings.Split(fmt.Sprintf("%.2f", rounded), ".")
	intPart := parts[0]
	decPart := parts[1]

	var result []string
	for len(intPart) > 3 {
		result = append([]string{intPart[len(intPart)-3:]}, result...)
		intPart = intPart[:len(intPart)-3]
	}
	result = append([]string{intPart}, result...)
	return fmt.Sprintf("$ %s,%s", strings.Join(result, "."), decPart)
}
