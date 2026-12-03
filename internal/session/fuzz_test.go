package session

import "testing"

func FuzzValidBackupScene(f *testing.F) {
	for _, seed := range []string{DefaultScene, `{"type":"excalidraw","version":2,"elements":[]}`, ``, `{`, `null`, `[]`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, scene string) {
		_ = validBackupScene(scene)
	})
}

func FuzzParseLibrary(f *testing.F) {
	for _, seed := range []string{`[]`, `[{"id":"a","elements":[]}]`, ``, `[`, `null`, `[{"elements":{}}]`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		_, _ = parseLibrary(raw)
	})
}

func FuzzSceneTags(f *testing.F) {
	for _, seed := range []string{DefaultScene, `{"drawchi":{"tags":["a"]}}`, ``, `{`, `null`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, scene string) {
		_, _ = SceneTags([]byte(scene))
	})
}

func FuzzMatchSnippet(f *testing.F) {
	f.Add("hello world", "world")
	f.Add("café", "cafe")
	f.Add("", "")
	f.Add("a", "")
	f.Fuzz(func(t *testing.T, text, query string) {
		_, _ = matchSnippet(text, query)
	})
}
