package domain

import (
	"sort"
	"time"
)

// Override pins a package to a specific version during dependency resolution,
// bypassing range selection. Overrides are applied after constraint matching:
// if a pinned version satisfies the accumulated constraints it is selected
// unconditionally; otherwise the override is reported as a conflict.
type Override struct {
	ID          int64     `json:"id"`
	PackageName string    `json:"package"`
	Version     string    `json:"version"`
	CreatedAt   time.Time `json:"created_at"`
}

// OverrideList is a collection of overrides with stable, sortable ordering.
// It normalises the slice so the resolver always sees deterministic input.
type OverrideList struct {
	items []Override
}

// NewOverrideList builds an OverrideList and orders it by package name.
func NewOverrideList(items []Override) OverrideList {
	out := make([]Override, len(items))
	copy(out, items)
	sort.Slice(out, func(i, j int) bool { return out[i].PackageName < out[j].PackageName })
	return OverrideList{items: out}
}

// Map returns a package->version lookup for the resolver.
func (l OverrideList) Map() map[string]string {
	m := make(map[string]string, len(l.items))
	for _, o := range l.items {
		m[o.PackageName] = o.Version
	}
	return m
}
