package controllers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestImportFromExcelRejectsOversizedRequestBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/products/import", NewProductController(nil).ImportFromExcel())

	body := "--upload\r\n" +
		"Content-Disposition: form-data; name=\"file\"; filename=\"products.xlsx\"\r\n" +
		"Content-Type: application/octet-stream\r\n\r\n" +
		strings.Repeat("x", (8<<20)+(64<<10)+1) +
		"\r\n--upload--\r\n"
	req := httptest.NewRequest(http.MethodPost, "/products/import", strings.NewReader(body))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=upload")
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized body, got %d", recorder.Code)
	}
}
