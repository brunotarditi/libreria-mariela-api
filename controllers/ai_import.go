package controllers

import (
	"context"
	"errors"
	"io"
	"libreria/requests"
	"libreria/services"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

type AIImportController struct {
	service services.AIImportService
}

func NewAIImportController(service services.AIImportService) *AIImportController {
	return &AIImportController{service: service}
}

func (c *AIImportController) Parse(ctx *gin.Context) {
	const maxRequestSize = int64(8<<20) + (64 << 10)
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxRequestSize)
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
	if fileHeader.Size > 8<<20 {
		ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "El archivo excede el tamaño máximo permitido (8 MB)"})
		return
	}
	switch strings.ToLower(filepath.Ext(fileHeader.Filename)) {
	case ".xlsx", ".csv", ".jpg", ".jpeg", ".png", ".webp", ".pdf":
	default:
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "Formato no soportado: use .xlsx, .csv, .jpg, .jpeg, .png, .webp o .pdf"})
		return
	}

	defaultMargin := (*float64)(nil)
	if rawMargin := ctx.PostForm("default_margin"); rawMargin != "" {
		parsed, err := strconv.ParseFloat(rawMargin, 64)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "default_margin debe ser numérico"})
			return
		}
		defaultMargin = &parsed
	}

	options := services.AIParseOptions{
		DefaultMargin: defaultMargin,
		Mode:          ctx.PostForm("mode"),
		Keywords:      ctx.PostForm("keywords"),
		PageRange:     ctx.PostForm("page_range"),
		UserHint:      ctx.PostForm("user_hint"),
	}

	file, err := fileHeader.Open()
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "No se pudo abrir el archivo"})
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, (8<<20)+1))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "No se pudo leer el archivo"})
		return
	}
	if len(data) > 8<<20 {
		ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "El archivo excede el tamaño máximo permitido (8 MB)"})
		return
	}

	response, err := c.service.Parse(ctx.Request.Context(), fileHeader.Filename, data, options)
	if err != nil {
		writeAIImportError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, response)
}

func (c *AIImportController) Commit(ctx *gin.Context) {
	var request requests.AICommitRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := request.Validate(); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	result, err := c.service.Commit(request)
	if err != nil {
		writeAIImportError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, result)
}

func writeAIImportError(ctx *gin.Context, err error) {
	var clientError *services.AIClientError
	if errors.As(err, &clientError) {
		ctx.JSON(clientError.StatusCode, gin.H{"error": clientError.Message})
		return
	}
	var statusError interface{ HTTPStatusCode() int }
	if errors.As(err, &statusError) {
		ctx.JSON(statusError.HTTPStatusCode(), gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, context.DeadlineExceeded) {
		ctx.JSON(http.StatusGatewayTimeout, gin.H{"error": "Se agotó el tiempo de espera del análisis IA"})
		return
	}
	ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
}
