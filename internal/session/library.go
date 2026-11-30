package session

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/yuseferi/drawvault/internal/provider"
)

const LibraryKey = "goexcali_library"

type libraryItem struct {
	raw     json.RawMessage
	id      string
	created float64
}

// parseLibrary only enforces the shape required by the API; unknown fields and
// items without an ID remain valid and are preserved verbatim.
func parseLibrary(raw string) ([]libraryItem, error) {
	bad := func() ([]libraryItem, error) {
		return nil, fmt.Errorf("library must be an array of objects with elements arrays: %w", provider.ErrInvalidInput)
	}
	if !strings.HasPrefix(strings.TrimSpace(raw), "[") {
		return bad()
	}
	var entries []json.RawMessage
	if json.Unmarshal([]byte(raw), &entries) != nil {
		return bad()
	}
	items := make([]libraryItem, 0, len(entries))
	for _, entry := range entries {
		var object map[string]json.RawMessage
		if json.Unmarshal(entry, &object) != nil || object == nil {
			return bad()
		}
		elements := strings.TrimSpace(string(object["elements"]))
		if !strings.HasPrefix(elements, "[") {
			return bad()
		}
		var array []json.RawMessage
		if json.Unmarshal([]byte(elements), &array) != nil {
			return bad()
		}
		item := libraryItem{raw: entry}
		_ = json.Unmarshal(object["id"], &item.id)
		_ = json.Unmarshal(object["created"], &item.created)
		items = append(items, item)
	}
	return items, nil
}

func ValidateLibrary(raw string) error {
	_, err := parseLibrary(raw)
	return err
}

func (m *Manager) getLibrary() (string, error) {
	raw, err := m.blobs.Get(LibraryKey)
	if err == nil && raw == "" {
		raw = "[]"
	}
	return raw, err
}

func (m *Manager) GetLibrary() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.getLibrary()
}

func (m *Manager) SaveLibrary(raw string) error {
	if err := ValidateLibrary(raw); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.blobs.Set(LibraryKey, raw)
}

// ImportLibrary preserves local items on equal timestamps. Items without an ID
// cannot be matched and are retained independently.
func (m *Manager) ImportLibrary(raw string, replace bool) error {
	imported, err := parseLibrary(raw)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if replace {
		return m.blobs.Set(LibraryKey, raw)
	}
	local, err := m.getLibrary()
	if err != nil {
		return err
	}
	current, err := parseLibrary(local)
	if err != nil {
		return err
	}
	result := make([]libraryItem, 0, len(current)+len(imported))
	byID := make(map[string]int)
	for _, item := range append(current, imported...) {
		if item.id != "" {
			if i, exists := byID[item.id]; exists {
				if item.created > result[i].created {
					result[i] = item
				}
				continue
			}
			byID[item.id] = len(result)
		}
		result = append(result, item)
	}
	entries := make([]json.RawMessage, len(result))
	for i, item := range result {
		entries[i] = item.raw
	}
	encoded, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	return m.blobs.Set(LibraryKey, string(encoded))
}
