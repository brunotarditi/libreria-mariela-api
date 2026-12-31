package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultAzureDeployment = "gpt-4.1-mini"
	defaultAzureAPIVersion = "2025-01-01-preview"
	defaultAIDailyLimit    = 30
)

type AIContent struct {
	Text     string
	ImageURL string
}

type AIProvider interface {
	Analyze(ctx context.Context, prompt string, content AIContent) ([]byte, error)
}

type AIClientError struct {
	StatusCode int
	Message    string
}

func (e *AIClientError) Error() string { return e.Message }

type AzureOpenAIConfig struct {
	Endpoint   string
	APIKey     string
	Deployment string
	APIVersion string
	DailyLimit int
	HTTPClient *http.Client
	Now        func() time.Time
}

type azureOpenAIClient struct {
	endpoint  string
	apiKey    string
	client    *http.Client
	limiter   *dailyAILimiter
	configErr error
}

type dailyAILimiter struct {
	mu       sync.Mutex
	day      string
	count    int
	maxCount int
	now      func() time.Time
}

func NewAzureOpenAIClientFromEnv() AIProvider {
	dailyLimit := defaultAIDailyLimit
	if raw := strings.TrimSpace(os.Getenv("AI_DAILY_LIMIT")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			dailyLimit = parsed
		}
	}
	return NewAzureOpenAIClient(AzureOpenAIConfig{
		Endpoint:   os.Getenv("AZURE_OPENAI_ENDPOINT"),
		APIKey:     os.Getenv("AZURE_OPENAI_API_KEY"),
		Deployment: os.Getenv("AZURE_OPENAI_DEPLOYMENT"),
		APIVersion: os.Getenv("AZURE_OPENAI_API_VERSION"),
		DailyLimit: dailyLimit,
	})
}

func NewAzureOpenAIClient(config AzureOpenAIConfig) *azureOpenAIClient {
	deployment := strings.TrimSpace(config.Deployment)
	if deployment == "" {
		deployment = defaultAzureDeployment
	}
	apiVersion := strings.TrimSpace(config.APIVersion)
	if apiVersion == "" {
		apiVersion = defaultAzureAPIVersion
	}
	endpoint, err := NormalizeAzureOpenAIEndpoint(config.Endpoint, deployment, apiVersion)
	if err != nil {
		return &azureOpenAIClient{
			endpoint:  endpoint,
			apiKey:    strings.TrimSpace(config.APIKey),
			client:    configuredHTTPClient(config.HTTPClient),
			limiter:   newDailyAILimiter(config.DailyLimit, config.Now),
			configErr: err,
		}
	}
	return &azureOpenAIClient{
		endpoint: endpoint,
		apiKey:   strings.TrimSpace(config.APIKey),
		client:   configuredHTTPClient(config.HTTPClient),
		limiter:  newDailyAILimiter(config.DailyLimit, config.Now),
	}
}

func configuredHTTPClient(client *http.Client) *http.Client {
	if client != nil {
		return client
	}
	return &http.Client{Timeout: 60 * time.Second}
}

func newDailyAILimiter(maxCount int, now func() time.Time) *dailyAILimiter {
	if maxCount <= 0 {
		maxCount = defaultAIDailyLimit
	}
	if now == nil {
		now = time.Now
	}
	return &dailyAILimiter{maxCount: maxCount, now: now}
}

func (l *dailyAILimiter) Allow() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	day := l.now().UTC().Format("2006-01-02")
	if day != l.day {
		l.day = day
		l.count = 0
	}
	if l.count >= l.maxCount {
		return false
	}
	l.count++
	return true
}

func NormalizeAzureOpenAIEndpoint(endpoint, deployment, apiVersion string) (string, error) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return "", errors.New("AZURE_OPENAI_ENDPOINT vacío")
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("AZURE_OPENAI_ENDPOINT inválido")
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return "", fmt.Errorf("AZURE_OPENAI_ENDPOINT debe usar HTTP o HTTPS")
	}

	deployment = strings.TrimSpace(deployment)
	if deployment == "" {
		deployment = defaultAzureDeployment
	}
	apiVersion = strings.TrimSpace(apiVersion)
	if apiVersion == "" {
		apiVersion = parsed.Query().Get("api-version")
	}
	if apiVersion == "" {
		apiVersion = defaultAzureAPIVersion
	}

	path := strings.TrimRight(parsed.Path, "/")
	if !strings.Contains(path, "/openai/deployments/") {
		path = path + "/openai/deployments/" + url.PathEscape(deployment) + "/chat/completions"
	} else if !strings.HasSuffix(path, "/chat/completions") {
		path = strings.TrimRight(path, "/") + "/chat/completions"
	}
	parsed.Path = path
	parsed.RawPath = ""
	query := parsed.Query()
	query.Set("api-version", apiVersion)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func (c *azureOpenAIClient) Analyze(ctx context.Context, prompt string, content AIContent) ([]byte, error) {
	if c.configErr != nil || c.endpoint == "" || c.apiKey == "" {
		return nil, &AIClientError{StatusCode: http.StatusServiceUnavailable, Message: "El asistente IA no está configurado"}
	}

	if !c.limiter.Allow() {
		return nil, &AIClientError{StatusCode: http.StatusTooManyRequests, Message: "Se alcanzó el límite diario de análisis IA"}
	}

	type imageURL struct {
		URL string `json:"url"`
	}
	type contentPart struct {
		Type     string    `json:"type"`
		Text     string    `json:"text,omitempty"`
		ImageURL *imageURL `json:"image_url,omitempty"`
	}
	type chatMessage struct {
		Role    string      `json:"role"`
		Content interface{} `json:"content"`
	}

	userContent := content.Text
	var messageContent interface{} = userContent
	if content.ImageURL != "" {
		messageContent = []contentPart{
			{Type: "text", Text: userContent},
			{Type: "image_url", ImageURL: &imageURL{URL: content.ImageURL}},
		}
	}
	payload := struct {
		Messages       []chatMessage `json:"messages"`
		MaxTokens      int           `json:"max_tokens"`
		ResponseFormat struct {
			Type string `json:"type"`
		} `json:"response_format"`
	}{
		Messages:  []chatMessage{{Role: "system", Content: prompt}, {Role: "user", Content: messageContent}},
		MaxTokens: 8192,
	}
	payload.ResponseFormat.Type = "json_object"

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("api-key", c.apiKey)

	response, err := c.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("error comunicándose con Azure OpenAI: %w", err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("error leyendo respuesta de Azure OpenAI: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("Azure OpenAI respondió %d: %s", response.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(responseBody, &result); err != nil {
		return nil, fmt.Errorf("respuesta inválida de Azure OpenAI: %w", err)
	}
	if len(result.Choices) == 0 || strings.TrimSpace(result.Choices[0].Message.Content) == "" {
		return nil, errors.New("Azure OpenAI no devolvió contenido")
	}
	return []byte(result.Choices[0].Message.Content), nil
}

func (c *azureOpenAIClient) Configured() bool {
	return c.configErr == nil && c.endpoint != "" && c.apiKey != ""
}
