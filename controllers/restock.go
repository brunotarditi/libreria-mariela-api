package controllers

import (
	"errors"
	"libreria/requests"
	"libreria/services"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type RestockController struct {
	service services.RestockService
}

func NewRestockController(service services.RestockService) *RestockController {
	return &RestockController{service: service}
}

func (c *RestockController) GetAll(ctx *gin.Context) {
	lists, err := c.service.FindAll(ctx.Query("status"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, lists)
}

func (c *RestockController) GetLowStock(ctx *gin.Context) {
	products, err := c.service.FindLowStock()
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, products)
}

func (c *RestockController) GetByID(ctx *gin.Context) {
	id, ok := parseRestockID(ctx, "id")
	if !ok {
		return
	}
	list, err := c.service.FindByID(id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		ctx.JSON(http.StatusNotFound, gin.H{"error": "Lista de reposición no encontrada"})
		return
	}
	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, list)
}

func (c *RestockController) Create(ctx *gin.Context) {
	var request requests.RestockListRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	list, err := c.service.Create(request)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusCreated, list)
}

func (c *RestockController) Update(ctx *gin.Context) {
	id, ok := parseRestockID(ctx, "id")
	if !ok {
		return
	}
	var request requests.RestockListRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	list, err := c.service.Update(id, request)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		ctx.JSON(http.StatusNotFound, gin.H{"error": "Lista de reposición no encontrada"})
		return
	}
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, list)
}

func (c *RestockController) ToggleItem(ctx *gin.Context) {
	id, ok := parseRestockID(ctx, "id")
	if !ok {
		return
	}
	itemID, ok := parseRestockID(ctx, "item_id")
	if !ok {
		return
	}
	var request requests.ToggleRestockItemRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	list, err := c.service.ToggleItem(id, itemID, request)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		ctx.JSON(http.StatusNotFound, gin.H{"error": "Lista o ítem de reposición no encontrado"})
		return
	}
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusOK, list)
}

func (c *RestockController) ConvertToPurchase(ctx *gin.Context) {
	id, ok := parseRestockID(ctx, "id")
	if !ok {
		return
	}
	var request requests.ConvertRestockToPurchaseRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	purchase, list, skipped, err := c.service.ConvertToPurchase(id, request)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		ctx.JSON(http.StatusNotFound, gin.H{"error": "Lista de reposición no encontrada"})
		return
	}
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx.JSON(http.StatusCreated, gin.H{
		"purchase":                   purchase,
		"restock_list":               list,
		"skipped_custom_items_count": skipped,
	})
}

func (c *RestockController) Delete(ctx *gin.Context) {
	id, ok := parseRestockID(ctx, "id")
	if !ok {
		return
	}
	if err := c.service.Delete(id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "Lista de reposición no encontrada"})
			return
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	ctx.Status(http.StatusNoContent)
}

func parseRestockID(ctx *gin.Context, parameter string) (uint64, bool) {
	id, err := strconv.ParseUint(ctx.Param(parameter), 10, 64)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido: debe ser numérico"})
		return 0, false
	}
	return id, true
}
