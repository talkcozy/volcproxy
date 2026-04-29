package apikey

import (
	"errors"
	"sync"
)

type Pool struct {
	mu   sync.RWMutex
	keys []*Key
	idx  int
}

type Key struct {
	Value    string
	Active   bool
	Suffix   string
}

func NewPool(keys []string) *Pool {
	p := &Pool{}
	for _, k := range keys {
		suffix := k
		if len(k) > 4 {
			suffix = k[len(k)-4:]
		}
		p.keys = append(p.keys, &Key{
			Value:  k,
			Active: true,
			Suffix: suffix,
		})
	}
	return p
}

func (p *Pool) Get() (*Key, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	if len(p.keys) == 0 {
		return nil, errors.New("no api keys configured")
	}

	for i := 0; i < len(p.keys); i++ {
		idx := (p.idx + i) % len(p.keys)
		if p.keys[idx].Active {
			return p.keys[idx], nil
		}
	}
	return nil, errors.New("no active api keys")
}

func (p *Pool) Next() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.idx = (p.idx + 1) % len(p.keys)
}

func (p *Pool) Add(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	suffix := key
	if len(key) > 4 {
		suffix = key[len(key)-4:]
	}
	p.keys = append(p.keys, &Key{
		Value:  key,
		Active: true,
		Suffix: suffix,
	})
}

func (p *Pool) Remove(suffix string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, k := range p.keys {
		if k.Suffix == suffix {
			p.keys = append(p.keys[:i], p.keys[i+1:]...)
			return true
		}
	}
	return false
}

func (p *Pool) Toggle(suffix string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, k := range p.keys {
		if k.Suffix == suffix {
			k.Active = !k.Active
			return true
		}
	}
	return false
}

func (p *Pool) List() []*Key {
	p.mu.RLock()
	defer p.mu.RUnlock()
	result := make([]*Key, len(p.keys))
	for i, k := range p.keys {
		cp := *k
		result[i] = &cp
	}
	return result
}
