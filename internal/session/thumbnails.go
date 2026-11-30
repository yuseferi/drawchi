package session

import (
	"fmt"
	"strings"

	"github.com/yuseferi/drawvault/internal/provider"
)

func thumbnailKey(id string) string { return "goexcali_thumb_" + id }

func (m *Manager) SetThumbnail(id, svg string) error {
	if len(svg) > 64*1024 || !strings.HasPrefix(svg, "<svg") {
		return fmt.Errorf("invalid SVG thumbnail: %w", provider.ErrInvalidInput)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.index()
	if err != nil {
		return err
	}
	if _, err = find(items, id); err != nil {
		return err
	}
	return m.blobs.Set(thumbnailKey(id), svg)
}

func (m *Manager) GetThumbnails(ids []string) (map[string]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]string{}
	for _, id := range ids {
		v, err := m.blobs.Get(thumbnailKey(id))
		if err != nil {
			return nil, err
		}
		if v != "" {
			out[id] = v
		}
	}
	return out, nil
}
