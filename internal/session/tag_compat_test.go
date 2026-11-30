package session

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestSceneTagCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name, scene string
		want        []string
	}{
		{"drawchi", `{"drawchi":{"tags":["New"]},"drawvault":{"tags":["Old"]},"goexcali":{"tags":["Older"]}}`, []string{"New"}},
		{"drawvault", `{"drawvault":{"tags":["Old"]},"goexcali":{"tags":["Older"]}}`, []string{"Old"}},
		{"goexcali", `{"goexcali":{"tags":["Older"]}}`, []string{"Older"}},
		{"first present", `{"drawchi":{},"drawvault":{"tags":["Old"]}}`, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := SceneTags([]byte(tc.scene))
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("tags: %v, %v", got, err)
			}
		})
	}
	for _, tags := range [][]string{nil, {"Test"}} {
		out, err := SceneWithTags(`{"elements":[],"drawchi":{},"drawvault":{},"goexcali":{}}`, tags)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]json.RawMessage
		if err := json.Unmarshal(out, &doc); err != nil {
			t.Fatal(err)
		}
		if _, ok := doc["drawvault"]; ok {
			t.Fatal("legacy drawvault metadata persisted")
		}
		if _, ok := doc["goexcali"]; ok {
			t.Fatal("legacy goexcali metadata persisted")
		}
		if _, ok := doc["drawchi"]; !ok {
			t.Fatal("missing drawchi metadata")
		}
	}
}
