package model

import (
	"context"
	"errors"
	"log"

	"volcproxy/internal/apikey"
	"volcproxy/internal/quota"
)

type Selector struct {
	models   []string
	quotaMgr *quota.Manager
	keyPool  *apikey.Pool
}

func NewSelector(models []string, quotaMgr *quota.Manager, keyPool *apikey.Pool) *Selector {
	return &Selector{
		models:   models,
		quotaMgr: quotaMgr,
		keyPool:  keyPool,
	}
}

func (s *Selector) Select(ctx context.Context) (string, *apikey.Key, error) {
	key, err := s.keyPool.Get()
	if err != nil {
		return "", nil, err
	}

	for _, m := range s.models {
		if !s.quotaMgr.IsExhausted(m) {
			return m, key, nil
		}
	}

	return "", nil, errors.New("all models exhausted for today")
}

func (s *Selector) SelectNext(ctx context.Context, failedModel string) (string, *apikey.Key, error) {
	key, err := s.keyPool.Get()
	if err != nil {
		return "", nil, err
	}

	found := false
	for _, m := range s.models {
		if m == failedModel {
			found = true
			continue
		}
		if found && !s.quotaMgr.IsExhausted(m) {
			return m, key, nil
		}
	}
	// wrap around
	for _, m := range s.models {
		if m == failedModel {
			break
		}
		if !s.quotaMgr.IsExhausted(m) {
			return m, key, nil
		}
	}

	return "", nil, errors.New("no other available model")
}

func (s *Selector) HandleQuotaError(modelID string) {
	log.Printf("[selector] marking model %s as exhausted", modelID)
	s.quotaMgr.MarkExhausted(modelID)
}

func (s *Selector) Models() []string {
	return s.models
}
