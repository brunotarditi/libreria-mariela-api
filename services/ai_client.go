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
	defaultAIMaxTokens     = 8192
)

type AIContent struct {
	Text     string
	ImageURL string
}

// AIResponseSchema defines a strict JSON Schema for Structured Outputs.
type AIResponseSchema struct {
	Name        string
	Description string
	Schema      json.RawMessage
	Strict      bool
}

// AITool defines a callable tool/function declaration for future agentic flows.
type AITool struct {
	Name        string
	Description string
	Parameters  json.RawMessage
	Strict      bool
}

// AIToolCall represents a function call returned by the model.
type AIToolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type AICompletionRequest struct {
	SystemPrompt   string
	UserContent    AIContent
	ResponseSchema *AIResponseSchema
	Tools          []AITool
	MaxTokens      int
	Temperature    *float64
}

type AICompletionResponse struct {
	Content   []byte
	ToolCalls []AIToolCall
	Refusal   string
}

type AIProvider interface {
	Complete(ctx context.Context, request AICompletionRequest) (AICompletionResponse, error)
	Configured() bool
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
		path = "/openai/deployments/" + url.PathEscape(deployment) + "/chat/completions"
	} else if !strings.HasSuffix(path, "/chat/completions") {
		path = path + "/chat/completions"
	}
	parsed.Path = path
	parsed.RawPath = ""
	query := parsed.Query()
	query.Set("api-version", apiVersion)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func (c *azureOpenAIClient) Complete(ctx context.Context, req AICompletionRequest) (AICompletionResponse, error) {
	if !c.Configured() {
		return AICompletionResponse{}, &AIClientError{StatusCode: http.StatusServiceUnavailable, Message: "El asistente IA no está configurado"}
	}

	if !c.limiter.Allow() {
		return AICompletionResponse{}, &AIClientError{StatusCode: http.StatusTooManyRequests, Message: "Se alcanzó el límite diario de análisis IA"}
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
	type jsonSchemaFormat struct {
		Name        string          `json:"name"`
		Description string          `json:"description,omitempty"`
		Schema      json.RawMessage `json:"schema"`
		Strict      bool            `json:"strict"`
	}
	type responseFormat struct {
		Type       string            `json:"type"`
		JSONSchema *jsonSchemaFormat `json:"json_schema,omitempty"`
	}
	type toolFunction struct {
		Name        string          `json:"name"`
		Description string          `json:"description,omitempty"`
		Parameters  json.RawMessage `json:"parameters,omitempty"`
		Strict      bool            `json:"strict,omitempty"`
	}
	type toolPayload struct {
		Type     string       `json:"type"`
		Function toolFunction `json:"function"`
	}

	var messageContent interface{} = req.UserContent.Text
	if req.UserContent.ImageURL != "" {
		messageContent = []contentPart{
			{Type: "text", Text: req.UserContent.Text},
			{Type: "image_url", ImageURL: &imageURL{URL: req.UserContent.ImageURL}},
		}
	}

	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = defaultAIMaxTokens
	}

	var format responseFormat
	if req.ResponseSchema != nil && len(req.ResponseSchema.Schema) > 0 {
		format = responseFormat{
			Type: "json_schema",
			JSONSchema: &jsonSchemaFormat{
				Name:        req.ResponseSchema.Name,
				Description: req.ResponseSchema.Description,
				Schema:      req.ResponseSchema.Schema,
				Strict:      req.ResponseSchema.Strict,
			},
		}
	} else {
		format = responseFormat{Type: "json_object"}
	}

	var tools []toolPayload
	for _, tool := range req.Tools {
		tools = append(tools, toolPayload{
			Type: "function",
			Function: toolFunction{
				Name:        tool.Name,
				Description: tool.Description,
				Parameters:  tool.Parameters,
				Strict:      tool.Strict,
			},
		})
	}

	payload := struct {
		Messages       []chatMessage  `json:"messages"`
		MaxTokens      int            `json:"max_tokens"`
		Temperature    *float64       `json:"temperature,omitempty"`
		ResponseFormat responseFormat `json:"response_format"`
		Tools          []toolPayload  `json:"tools,omitempty"`
	}{
		Messages: []chatMessage{
			{Role: "system", Content: req.SystemPrompt},
			{Role: "user", Content: messageContent},
		},
		MaxTokens:      maxTokens,
		Temperature:    req.Temperature,
		ResponseFormat: format,
		Tools:          tools,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return AICompletionResponse{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return AICompletionResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("api-key", c.apiKey)

	response, err := c.client.Do(httpReq)
	if err != nil {
		return AICompletionResponse{}, fmt.Errorf("error comunicándose con Azure OpenAI: %w", err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return AICompletionResponse{}, fmt.Errorf("error leyendo respuesta de Azure OpenAI: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return AICompletionResponse{}, fmt.Errorf("Azure OpenAI respondió %d: %s", response.StatusCode, strings.TrimSpace(string(responseBody)))
	}

	var result struct {
		Choices []struct {
			Message struct {
				Content   string `json:"content"`
				Refusal   string `json:"refusal"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(responseBody, &result); err != nil {
		return AICompletionResponse{}, fmt.Errorf("respuesta inválida de Azure OpenAI: %w", err)
	}
	if len(result.Choices) == 0 {
		return AICompletionResponse{}, errors.New("Azure OpenAI no devolvió contenido")
	}

	message := result.Choices[0].Message
	out := AICompletionResponse{
		Refusal: strings.TrimSpace(message.Refusal),
	}
	for _, tc := range message.ToolCalls {
		out.ToolCalls = append(out.ToolCalls, AIToolCall{
			ID:        tc.ID,
			Name:      tc.Function.Name,
			Arguments: json.RawMessage(tc.Function.Arguments),
		})
	}
	if strings.TrimSpace(message.Content) != "" {
		out.Content = []byte(message.Content)
	}
	if len(out.Content) == 0 && len(out.ToolCalls) == 0 && out.Refusal == "" {
		return AICompletionResponse{}, errors.New("Azure OpenAI no devolvió contenido")
	}
	return out, nil
}

func (c *azureOpenAIClient) Configured() bool {
	return c.configErr == nil && c.endpoint != "" && c.apiKey != ""
}
