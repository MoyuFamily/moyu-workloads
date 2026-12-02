package service

import (
	"context"
	"testing"

	"github.com/basketikun/chatgpt2api/internal/config"
)

func TestMoyuLegacyImageModels(t *testing.T) {
	service := &AIService{config: &config.Config{ImageModelName: "gpt-image-2.6"}}
	for _, test := range []struct{ name, route, plan string }{
		{"gpt-image-2", "web", ""},
		{"codex-gpt-image-2", "codex", ""},
		{"plus-codex-gpt-image-2", "codex", "plus"},
		{"team-codex-gpt-image-2", "codex", "team"},
		{"pro-codex-gpt-image-2", "codex", "pro"},
	} {
		route, plan, ok := LegacyImageModel(test.name)
		if !ok || route != test.route || plan != test.plan || !service.IsImageModel(test.name) {
			t.Fatalf("unexpected legacy model mapping for %s", test.name)
		}
	}
	if service.IsImageModel("unrelated-model") || !service.IsImageModel("gpt-image-2.6") {
		t.Fatal("unexpected image model acceptance")
	}
}

func TestMoyuLegacyImageModelHonorsKeyPermissions(t *testing.T) {
	service := &AIService{}
	for _, identity := range []Identity{
		{ID: "user", Routes: []string{"web"}, Plans: []string{"plus"}},
		{ID: "user", Routes: []string{"codex"}, Plans: []string{"free"}},
	} {
		_, _, err := service.generateImage(context.Background(), ImageRequest{Model: "plus-codex-gpt-image-2"}, &CallLog{identity: identity}, 0)
		if err == nil {
			t.Fatal("legacy model bypassed route or plan permissions")
		}
	}
}
