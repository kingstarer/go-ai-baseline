package access

import (
	"fmt"
	"sort"
	"strings"
)

// Registry is immutable after assembly. Manual acquisition belongs to IoT.
type Registry struct {
	byCode map[string]Adapter
}

func NewRegistry(adapters ...Adapter) (*Registry, error) {
	registry := &Registry{byCode: make(map[string]Adapter, len(adapters))}
	for _, adapter := range adapters {
		if adapter == nil {
			return nil, fmt.Errorf("adapter is nil")
		}
		info := adapter.Info()
		if info.Code == "" || info.Code == ManualCode || strings.TrimSpace(info.Code) != info.Code || strings.TrimSpace(info.Name) == "" {
			return nil, fmt.Errorf("invalid adapter registration %q", info.Code)
		}
		if _, exists := registry.byCode[info.Code]; exists {
			return nil, fmt.Errorf("duplicate adapter code %q", info.Code)
		}
		registry.byCode[info.Code] = adapter
	}
	return registry, nil
}

func (r *Registry) Lookup(code string) (Adapter, bool) {
	if r == nil {
		return nil, false
	}
	adapter, ok := r.byCode[code]
	return adapter, ok
}

func (r *Registry) List() []Info {
	infos := []Info{}
	if r != nil {
		for _, adapter := range r.byCode {
			infos = append(infos, adapter.Info())
		}
	}
	sort.Slice(infos, func(i, j int) bool { return infos[i].Code < infos[j].Code })
	return infos
}
