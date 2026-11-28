package controllers

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"libreria/requests"
	"libreria/services"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type BudgetController struct {
	service services.BudgetService
}

func NewBudgetController(service services.BudgetService) *BudgetController {
	return &BudgetController{service: service}
}

// GetAll handles GET /api/v1/budgets
func (c *BudgetController) GetAll(ctx *gin.Context) {
	budgets, err := c.service.GetAllBudgets()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, budgets)
}

// GetByID handles GET /api/v1/budgets/:id
func (c *BudgetController) GetByID(ctx *gin.Context) {
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
		return
	}

	budget, err := c.service.GetBudgetByID(uint(id))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "Presupuesto no encontrado"})
			return
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, budget)
}

// Create handles POST /api/v1/budgets
func (c *BudgetController) Create(ctx *gin.Context) {
	var req requests.BudgetRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	created, err := c.service.CreateBudget(req)
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusCreated, created)
}

// Delete handles DELETE /api/v1/budgets/:id
func (c *BudgetController) Delete(ctx *gin.Context) {
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
		return
	}

	if err := c.service.DeleteBudget(uint(id)); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "Presupuesto no encontrado"})
			return
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "Presupuesto eliminado con éxito",
	})
}

// GetBudgetPDF handles GET /api/v1/budgets/:id/pdf and GET /api/v1/budgets/:id/export
func (c *BudgetController) GetBudgetPDF(ctx *gin.Context) {
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 64)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
		return
	}

	pdfBytes, err := c.service.GeneratePDF(uint(id))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "Presupuesto no encontrado"})
			return
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error generando PDF: %v", err)})
		return
	}

	filename := fmt.Sprintf("presupuesto_%d.pdf", id)
	ctx.Header("Content-Type", "application/pdf")
	ctx.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))
	ctx.Data(http.StatusOK, "application/pdf", pdfBytes)
}

// GetBudget provides backwards compatibility for legacy GET /api/v1/budget
func (c *BudgetController) GetBudget() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		budgets, err := c.service.GetAllBudgets()
		if err != nil || len(budgets) == 0 {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "No hay presupuestos disponibles para generar PDF"})
			return
		}

		pdfBytes, err := c.service.GeneratePDF(budgets[0].ID)
		if err != nil {
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error generando PDF: %v", err)})
			return
		}

		ctx.Header("Content-Type", "application/pdf")
		ctx.Header("Content-Disposition", "attachment; filename=presupuesto.pdf")
		ctx.Data(http.StatusOK, "application/pdf", pdfBytes)
	}
}
