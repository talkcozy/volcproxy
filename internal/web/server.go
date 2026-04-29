package web

import (
	"encoding/json"
	"net/http"
	"strconv"

	"volcproxy/internal/apikey"
	"volcproxy/internal/config"
	"volcproxy/internal/quota"
)

type Server struct {
	cfg      *config.Config
	quotaMgr *quota.Manager
	keyPool  *apikey.Pool
	models   []string
}

func NewServer(cfg *config.Config, quotaMgr *quota.Manager, keyPool *apikey.Pool, models []string) *Server {
	return &Server{
		cfg:      cfg,
		quotaMgr: quotaMgr,
		keyPool:  keyPool,
		models:   models,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/stats/summary", s.handleStatsSummary)
	mux.HandleFunc("/api/stats/models", s.handleStatsModels)
	mux.HandleFunc("/api/stats/history", s.handleStatsHistory)
	mux.HandleFunc("/api/keys", s.handleKeys)
	mux.HandleFunc("/api/models", s.handleModels)
	mux.HandleFunc("/", s.handleIndex)

	return mux
}

func (s *Server) handleStatsSummary(w http.ResponseWriter, r *http.Request) {
	usage := s.quotaMgr.GetAllUsage()
	var totalUsed, totalQuota int64
	for range s.models {
		totalQuota += int64(s.quotaMgr.GetDailyQuota())
	}
	for _, u := range usage {
		totalUsed += u.TotalTokens
	}

	writeJSON(w, map[string]interface{}{
		"total_used":    totalUsed,
		"total_quota":   totalQuota,
		"model_count":   len(s.models),
		"key_count":     len(s.keyPool.List()),
		"daily_quota":   s.quotaMgr.GetDailyQuota(),
	})
}

func (s *Server) handleStatsModels(w http.ResponseWriter, r *http.Request) {
	usage := s.quotaMgr.GetAllUsage()
	dailyQuota := int64(s.quotaMgr.GetDailyQuota())

	var models []map[string]interface{}
	for _, m := range s.models {
		u := usage[m]
		var totalTokens, promptTokens, completionTokens, requestCount int64
		if u != nil {
			totalTokens = u.TotalTokens
			promptTokens = u.PromptTokens
			completionTokens = u.CompletionTokens
			requestCount = u.RequestCount
		}
		status := "available"
		if totalTokens >= dailyQuota {
			status = "exhausted"
		}
		models = append(models, map[string]interface{}{
			"model_id":          m,
			"total_tokens":      totalTokens,
			"prompt_tokens":     promptTokens,
			"completion_tokens": completionTokens,
			"request_count":     requestCount,
			"daily_quota":       dailyQuota,
			"status":            status,
			"usage_percent":     float64(totalTokens) / float64(dailyQuota) * 100,
		})
	}

	writeJSON(w, map[string]interface{}{"models": models})
}

func (s *Server) handleStatsHistory(w http.ResponseWriter, r *http.Request) {
	days := 7
	if d := r.URL.Query().Get("days"); d != "" {
		if v, err := strconv.Atoi(d); err == nil && v > 0 && v <= 90 {
			days = v
		}
	}

	history, err := s.quotaMgr.GetHistory(days)
	if err != nil {
		writeJSON(w, map[string]interface{}{"error": err.Error()})
		return
	}

	writeJSON(w, map[string]interface{}{"history": history})
}

func (s *Server) handleKeys(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		keys := s.keyPool.List()
		var result []map[string]interface{}
		for _, k := range keys {
			result = append(result, map[string]interface{}{
				"suffix": k.Suffix,
				"active": k.Active,
			})
		}
		writeJSON(w, map[string]interface{}{"keys": result})

	case "POST":
		var req struct {
			Key string `json:"key"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Key == "" {
			http.Error(w, `{"error":"invalid key"}`, http.StatusBadRequest)
			return
		}
		s.keyPool.Add(req.Key)
		writeJSON(w, map[string]interface{}{"status": "ok"})

	case "DELETE":
		suffix := r.URL.Query().Get("suffix")
		if suffix == "" {
			http.Error(w, `{"error":"suffix required"}`, http.StatusBadRequest)
			return
		}
		if s.keyPool.Remove(suffix) {
			writeJSON(w, map[string]interface{}{"status": "ok"})
		} else {
			http.Error(w, `{"error":"key not found"}`, http.StatusNotFound)
		}

	case "PUT":
		suffix := r.URL.Query().Get("suffix")
		if suffix == "" {
			http.Error(w, `{"error":"suffix required"}`, http.StatusBadRequest)
			return
		}
		if s.keyPool.Toggle(suffix) {
			writeJSON(w, map[string]interface{}{"status": "ok"})
		} else {
			http.Error(w, `{"error":"key not found"}`, http.StatusNotFound)
		}
	}
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{"models": s.models})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(indexHTML))
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
