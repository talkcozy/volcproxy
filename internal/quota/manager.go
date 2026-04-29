package quota

import (
	"database/sql"
	"fmt"
	"log"
	"sync"
	"time"
)

type Manager struct {
	mu         sync.RWMutex
	db         *sql.DB
	usage      map[string]*ModelUsage // model_id -> usage
	dailyQuota int
	timezone   *time.Location
	today      string
}

type ModelUsage struct {
	ModelID          string
	PromptTokens     int64
	CompletionTokens int64
	TotalTokens      int64
	RequestCount     int64
}

func NewManager(db *sql.DB, dailyQuota int, tz string) (*Manager, error) {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("invalid timezone %s: %w", tz, err)
	}

	m := &Manager{
		db:         db,
		usage:      make(map[string]*ModelUsage),
		dailyQuota: dailyQuota,
		timezone:   loc,
		today:      time.Now().In(loc).Format("2006-01-02"),
	}

	if err := m.loadToday(); err != nil {
		return nil, err
	}

	go m.resetLoop()

	return m, nil
}

func (m *Manager) loadToday() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	rows, err := m.db.Query(
		"SELECT model_id, prompt_tokens, completion_tokens, total_tokens, request_count FROM model_usage WHERE date = ?",
		m.today,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		u := &ModelUsage{}
		if err := rows.Scan(&u.ModelID, &u.PromptTokens, &u.CompletionTokens, &u.TotalTokens, &u.RequestCount); err != nil {
			return err
		}
		m.usage[u.ModelID] = u
	}
	return rows.Err()
}

func (m *Manager) RecordUsage(modelID string, promptTokens, completionTokens int64) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.checkDateReset()

	total := promptTokens + completionTokens
	u, ok := m.usage[modelID]
	if !ok {
		u = &ModelUsage{ModelID: modelID}
		m.usage[modelID] = u
	}
	u.PromptTokens += promptTokens
	u.CompletionTokens += completionTokens
	u.TotalTokens += total
	u.RequestCount++

	_, err := m.db.Exec(`
		INSERT INTO model_usage (model_id, date, prompt_tokens, completion_tokens, total_tokens, request_count)
		VALUES (?, ?, ?, ?, ?, 1)
		ON CONFLICT(model_id, date) DO UPDATE SET
			prompt_tokens = prompt_tokens + ?,
			completion_tokens = completion_tokens + ?,
			total_tokens = total_tokens + ?,
			request_count = request_count + 1`,
		modelID, m.today, promptTokens, completionTokens, total,
		promptTokens, completionTokens, total,
	)
	if err != nil {
		log.Printf("[quota] failed to persist usage: %v", err)
	}

	_, err = m.db.Exec(`
		INSERT INTO requests (model_id, prompt_tokens, completion_tokens, total_tokens, success)
		VALUES (?, ?, ?, ?, TRUE)`,
		modelID, promptTokens, completionTokens, total,
	)
	if err != nil {
		log.Printf("[quota] failed to persist request: %v", err)
	}
}

func (m *Manager) RecordError(modelID string, errMsg string) {
	_, err := m.db.Exec(`
		INSERT INTO requests (model_id, prompt_tokens, completion_tokens, total_tokens, success, error_message)
		VALUES (?, 0, 0, 0, FALSE, ?)`,
		modelID, errMsg,
	)
	if err != nil {
		log.Printf("[quota] failed to persist error: %v", err)
	}
}

func (m *Manager) GetUsage(modelID string) int64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if u, ok := m.usage[modelID]; ok {
		return u.TotalTokens
	}
	return 0
}

func (m *Manager) IsExhausted(modelID string) bool {
	return m.GetUsage(modelID) >= int64(m.dailyQuota)
}

func (m *Manager) MarkExhausted(modelID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.usage[modelID]
	if !ok {
		u = &ModelUsage{ModelID: modelID}
		m.usage[modelID] = u
	}
	u.TotalTokens = int64(m.dailyQuota)
}

func (m *Manager) GetAllUsage() map[string]*ModelUsage {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make(map[string]*ModelUsage, len(m.usage))
	for k, v := range m.usage {
		cp := *v
		result[k] = &cp
	}
	return result
}

func (m *Manager) GetDailyQuota() int {
	return m.dailyQuota
}

func (m *Manager) GetHistory(days int) ([]map[string]interface{}, error) {
	endDate := time.Now().In(m.timezone).Format("2006-01-02")
	startDate := time.Now().In(m.timezone).AddDate(0, 0, -days).Format("2006-01-02")

	rows, err := m.db.Query(`
		SELECT date, model_id, total_tokens, request_count
		FROM model_usage
		WHERE date >= ? AND date <= ?
		ORDER BY date ASC`,
		startDate, endDate,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []map[string]interface{}
	for rows.Next() {
		var date, modelID string
		var totalTokens, requestCount int64
		if err := rows.Scan(&date, &modelID, &totalTokens, &requestCount); err != nil {
			return nil, err
		}
		results = append(results, map[string]interface{}{
			"date":          date,
			"model_id":      modelID,
			"total_tokens":  totalTokens,
			"request_count": requestCount,
		})
	}
	return results, rows.Err()
}

func (m *Manager) checkDateReset() {
	today := time.Now().In(m.timezone).Format("2006-01-02")
	if today != m.today {
		log.Printf("[quota] date changed from %s to %s, resetting usage", m.today, today)
		m.today = today
		m.usage = make(map[string]*ModelUsage)
	}
}

func (m *Manager) resetLoop() {
	for {
		now := time.Now().In(m.timezone)
		tomorrow := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 1, 0, m.timezone)
		time.Sleep(time.Until(tomorrow))

		m.mu.Lock()
		m.today = time.Now().In(m.timezone).Format("2006-01-02")
		m.usage = make(map[string]*ModelUsage)
		m.mu.Unlock()
		log.Printf("[quota] daily reset completed for %s", m.today)
	}
}
