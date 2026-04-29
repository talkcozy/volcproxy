package proxy

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"volcproxy/internal/apikey"
	"volcproxy/internal/model"
	"volcproxy/internal/quota"
)

type Handler struct {
	selector *model.Selector
	client   *model.Client
	quotaMgr *quota.Manager
	maxRetry int
}

func NewHandler(selector *model.Selector, client *model.Client, quotaMgr *quota.Manager) *Handler {
	return &Handler{
		selector: selector,
		client:   client,
		quotaMgr: quotaMgr,
		maxRetry: 3,
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/v1/chat/completions" && r.Method == "POST":
		h.handleChatCompletions(w, r)
	case r.URL.Path == "/v1/models" && r.Method == "GET":
		h.handleListModels(w, r)
	case r.URL.Path == "/health":
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	default:
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
	}
}

func (h *Handler) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	defer r.Body.Close()

	var reqMap map[string]interface{}
	if err := json.Unmarshal(body, &reqMap); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}

	isStream := false
	if s, ok := reqMap["stream"].(bool); ok {
		isStream = s
	}

	// ensure stream_options.include_usage = true for streaming
	if isStream {
		so, _ := reqMap["stream_options"].(map[string]interface{})
		if so == nil {
			so = make(map[string]interface{})
		}
		so["include_usage"] = true
		reqMap["stream_options"] = so
	}

	modelID, key, err := h.selector.Select(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}

	for attempt := 0; attempt <= h.maxRetry; attempt++ {
		reqMap["model"] = modelID
		newBody, _ := json.Marshal(reqMap)

		if isStream {
			if h.handleStream(w, r.Context(), newBody, key, modelID) {
				return
			}
		} else {
			if h.handleNonStream(w, r.Context(), newBody, key, modelID) {
				return
			}
		}

		// current model failed, try next
		nextModel, nextKey, err := h.selector.SelectNext(r.Context(), modelID)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "all models failed: "+err.Error())
			return
		}
		log.Printf("[proxy] retrying with model %s (attempt %d)", nextModel, attempt+1)
		modelID = nextModel
		key = nextKey
	}

	writeError(w, http.StatusServiceUnavailable, "all retry attempts exhausted")
}

func (h *Handler) handleNonStream(w http.ResponseWriter, ctx context.Context, body []byte, key *apikey.Key, modelID string) bool {
	chatResp, rawBody, err := h.client.ChatCompletionsNonStream(ctx, body, key.Value)
	if err != nil {
		errStr := err.Error()
		h.quotaMgr.RecordError(modelID, errStr)

		if isQuotaError(errStr) {
			h.selector.HandleQuotaError(modelID)
			return false
		}

		// non-quota error, still return to client
		w.Header().Set("Content-Type", "application/json")
		if rawBody != nil {
			w.WriteHeader(http.StatusBadGateway)
			w.Write(rawBody)
		} else {
			writeError(w, http.StatusBadGateway, errStr)
		}
		return true
	}

	if chatResp.Usage != nil {
		h.quotaMgr.RecordUsage(modelID, chatResp.Usage.PromptTokens, chatResp.Usage.CompletionTokens)
	}

	w.Header().Set("Content-Type", "application/json")
	w.Write(rawBody)
	return true
}

func (h *Handler) handleStream(w http.ResponseWriter, ctx context.Context, body []byte, key *apikey.Key, modelID string) bool {
	resp, err := h.client.ChatCompletions(ctx, body, key.Value)
	if err != nil {
		h.quotaMgr.RecordError(modelID, err.Error())
		if isQuotaError(err.Error()) {
			h.selector.HandleQuotaError(modelID)
			return false
		}
		writeError(w, http.StatusBadGateway, err.Error())
		return true
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		errStr := string(respBody)
		h.quotaMgr.RecordError(modelID, errStr)

		if isQuotaError(errStr) {
			h.selector.HandleQuotaError(modelID)
			return false
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		w.Write(respBody)
		return true
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming not supported")
		return true
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 256*1024), 256*1024)

	var totalPrompt, totalCompletion int64

	for scanner.Scan() {
		line := scanner.Text()

		if strings.HasPrefix(line, "data: ") {
			data := strings.TrimPrefix(line, "data: ")
			if data == "[DONE]" {
				fmt.Fprintf(w, "data: [DONE]\n\n")
				flusher.Flush()
				break
			}

			// extract usage from the last chunk
			var chunk struct {
				Usage *model.Usage `json:"usage"`
			}
			if json.Unmarshal([]byte(data), &chunk) == nil && chunk.Usage != nil {
				totalPrompt = chunk.Usage.PromptTokens
				totalCompletion = chunk.Usage.CompletionTokens
			}
		}

		fmt.Fprintf(w, "%s\n", line)
		if line == "" {
			flusher.Flush()
		}
	}

	if totalPrompt > 0 || totalCompletion > 0 {
		h.quotaMgr.RecordUsage(modelID, totalPrompt, totalCompletion)
	}

	return true
}

func (h *Handler) handleListModels(w http.ResponseWriter, r *http.Request) {
	models := h.selector.Models()
	var data []map[string]interface{}
	for _, m := range models {
		data = append(data, map[string]interface{}{
			"id":       m,
			"object":   "model",
			"owned_by": "volcengine",
		})
	}

	resp := map[string]interface{}{
		"object": "list",
		"data":   data,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func isQuotaError(errStr string) bool {
	lower := strings.ToLower(errStr)
	return strings.Contains(lower, "quota") ||
		strings.Contains(lower, "rate limit") ||
		strings.Contains(lower, "429") ||
		strings.Contains(lower, "insufficient") ||
		strings.Contains(lower, "exceeded") ||
		strings.Contains(lower, "free_tokens_exhausted") ||
		strings.Contains(lower, "token limit")
}

func writeError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	resp := map[string]interface{}{
		"error": map[string]interface{}{
			"message": msg,
			"type":    "proxy_error",
		},
	}
	json.NewEncoder(w).Encode(resp)
}

func NewProxyMux(handler *Handler) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/", handler)
	return mux
}
