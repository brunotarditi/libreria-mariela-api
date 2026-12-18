package controllers

import (
	"errors"
	"libreria/services"
	"libreria/utils"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type ProductController struct {
	service services.ProductService
}

func NewProductController(service services.ProductService) *ProductController {
	return &ProductController{service: service}
}

func (c *ProductController) FindAllWithCategoriesAndBrands() gin.HandlerFunc {
	return func(ctx *gin.Context) {

		products, err := c.service.GetAllProductsWithCategoriesAndBrands()
		if err != nil {
			ctx.JSON(404, gin.H{"error": err.Error()})
			return
		}

		ctx.JSON(http.StatusOK, products)
	}
}

func (c *ProductController) GetExport() gin.HandlerFunc {
	return func(ctx *gin.Context) {

		file, err := c.service.ExportToExcel()
		if err != nil {
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		if err := utils.StreamExcel(ctx, file, "products_export.xlsx"); err != nil {
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": "error al transmitir el archivo Excel: " + err.Error()})
			return
		}
	}
}

func (c *ProductController) ImportFromExcel() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		const maxFileSize int64 = 8 << 20
		const maxMultipartOverhead int64 = 64 << 10
		ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxFileSize+maxMultipartOverhead)

		fileHeader, err := ctx.FormFile("file")
		if err != nil {
			var maxBytesError *http.MaxBytesError
			if errors.As(err, &maxBytesError) {
				ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "El archivo excede el tamaño máximo permitido (8 MB)"})
				return
			}
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "Archivo requerido"})
			return
		}

		if !strings.HasSuffix(strings.ToLower(fileHeader.Filename), ".xlsx") {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "Formato inválido: solo se permiten archivos .xlsx"})
			return
		}

		if fileHeader.Size > maxFileSize {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "El archivo excede el tamaño máximo permitido (8 MB)"})
			return
		}

		file, err := fileHeader.Open()
		if err != nil {
			ctx.JSON(500, gin.H{"error": "No se pudo abrir el archivo"})
			return
		}
		defer file.Close()

		err = c.service.ImportFromExcel(file)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		ctx.JSON(http.StatusOK, gin.H{"message": "Importación exitosa"})
	}
}
