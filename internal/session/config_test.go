package session

import "testing"

func TestNormalizeConfig(t *testing.T) {
	tests := []struct{ owner, repo, wantOwner, wantRepo string }{
		{"alice/diagrams", "", "alice", "diagrams"},
		{"https://github.com/alice/diagrams.git/tree/main", "", "alice", "diagrams"},
		{"https://github.com/alice/diagrams/", "diagrams.git", "alice", "diagrams"},
		{"git@github.com:alice/diagrams.git", "", "alice", "diagrams"},
		{"alice", "diagrams.git", "alice", "diagrams"},
		{"alice/diagrams", "other", "alice/diagrams", "other"},
		{"https://example.com/alice/diagrams", "", "https://example.com/alice/diagrams", ""},
	}
	for _, tt := range tests {
		t.Run(tt.owner+"/"+tt.repo, func(t *testing.T) {
			got := NormalizeConfig(Config{Token: " \ntoken \t", Owner: tt.owner, Repo: tt.repo, Directory: " /drawings/ "})
			if got.Token != "token" || got.Owner != tt.wantOwner || got.Repo != tt.wantRepo || got.Branch != "" || got.Directory != "drawings" {
				t.Fatalf("normalized: %#v", got)
			}
		})
	}
	if got := NormalizeConfig(Config{}); got.Directory != "diagrams" || got.Branch != "" {
		t.Fatal(got)
	}
}
