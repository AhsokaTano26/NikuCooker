package translation

import (
	"github.com/AhsokaTano26/NikuCooker/internal/provider"
	"github.com/AhsokaTano26/NikuCooker/internal/subtitle"
	"github.com/AhsokaTano26/NikuCooker/prompts"
	"testing"
)

func TestLanguageCacheDistinct(t *testing.T) {
	client, err := provider.NewClient(&provider.Provider{Type: provider.TypeOpenAICompatible, BaseURL: "http://localhost", Model: "m"}, provider.ClientOptions{})
	if err != nil {
		t.Fatal(err)
	}
	translator := &Translator{client: client, providerName: "p"}
	template, err := prompts.Load(DefaultPromptName)
	if err != nil {
		t.Fatal(err)
	}
	style, err := loadStyle("natural")
	if err != nil {
		t.Fatal(err)
	}
	set := []*subtitle.Segment{{ID: "s", SourceText: "こんにちは"}}
	keys := map[string]bool{}
	for _, pair := range [][2]string{{"ja", "zh"}, {"ja", "en"}, {"zh", "en"}} {
		lines, err := translator.plan(set, Options{SourceLanguage: pair[0], TargetLanguage: pair[1], Style: "natural"}, template, style, "")
		if err != nil {
			t.Fatal(err)
		}
		if keys[lines[0].key] {
			t.Fatalf("languages %v share translation key", pair)
		}
		keys[lines[0].key] = true
	}
}
