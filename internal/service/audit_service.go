package service

import (
	"sync"

	"semver-resolver/internal/domain"
	"semver-resolver/internal/store"
)

// AuditQuery is the input for the audit query API.
type AuditQuery struct {
	EntityType string
	EntityID   int64
	Action     string
	Limit      int64
	Cursor     int64
}

type auditCacheKey struct {
	entityType string
	entityID   int64
	action     string
	limit      int64
	cursor     int64
}

type auditPageCache struct {
	mu    sync.RWMutex
	pages map[auditCacheKey][]domain.ChangeLog
}

var auditPageCaches sync.Map

func auditCacheFor(s *Service) *auditPageCache {
	cache := &auditPageCache{pages: make(map[auditCacheKey][]domain.ChangeLog)}
	actual, _ := auditPageCaches.LoadOrStore(s, cache)
	return actual.(*auditPageCache)
}

func (s *Service) clearAuditCache() {
	value, ok := auditPageCaches.Load(s)
	if !ok {
		return
	}
	cache := value.(*auditPageCache)
	cache.mu.Lock()
	clear(cache.pages)
	cache.mu.Unlock()
}

// ListAudit returns a page of change-log entries matching the query. It maps
// the external query onto the store filter and normalises pagination bounds.
func (s *Service) ListAudit(q AuditQuery) ([]domain.ChangeLog, error) {
	limit := q.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	entityID := q.EntityID
	if entityID < 0 {
		entityID = 0
	}
	cursor := q.Cursor
	if cursor < 0 {
		cursor = 0
	}
	key := auditCacheKey{
		entityType: q.EntityType,
		entityID:   entityID,
		action:     q.Action,
		limit:      limit,
		cursor:     cursor,
	}
	f := store.AuditFilter{
		EntityType: q.EntityType,
		EntityID:   entityID,
		Action:     q.Action,
		Limit:      limit,
		Cursor:     cursor,
	}
	cache := auditCacheFor(s)
	cache.mu.RLock()
	items, ok := cache.pages[key]
	if ok {
		page := append([]domain.ChangeLog(nil), items...)
		cache.mu.RUnlock()
		return page, nil
	}
	cache.mu.RUnlock()

	cache.mu.Lock()
	defer cache.mu.Unlock()
	if items, ok := cache.pages[key]; ok {
		return append([]domain.ChangeLog(nil), items...), nil
	}
	items, err := s.auditRepo.List(f)
	if err != nil {
		return nil, err
	}
	cache.pages[key] = append([]domain.ChangeLog(nil), items...)
	return append([]domain.ChangeLog(nil), items...), nil
}
