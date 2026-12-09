package settings

import (
	"errors"
	"slices"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/prompts"
)

const DefaultAppLanguage = "en"

// Interface language options use native names so users can recognise their
// language in the menu regardless of the currently selected locale.
var supportedAppLanguages = []prompts.LanguageOption{
	{ID: "en", Name: "English", Search: "English 영어"},
	{ID: "ko", Name: "한국어", Search: "Korean 한국어 한국말"},
	{ID: "ja", Name: "日本語", Search: "Japanese 일본어 日本語"},
	{ID: "es", Name: "Español", Search: "Spanish 스페인어 Español"},
	{ID: "fr", Name: "Français", Search: "French 프랑스어 Français"},
	{ID: "de", Name: "Deutsch", Search: "German 독일어 Deutsch"},
	{ID: "pt", Name: "Português", Search: "Portuguese 포르투갈어 Português"},
	{ID: "it", Name: "Italiano", Search: "Italian 이탈리아어 Italiano"},
	{ID: "ru", Name: "Русский", Search: "Russian 러시아어 Русский"},
	{ID: "id", Name: "Bahasa Indonesia", Search: "Indonesian 인도네시아어 Bahasa Indonesia"},
}

func AppLanguages() []prompts.LanguageOption {
	return slices.Clone(supportedAppLanguages)
}

func ValidateAppLanguage(id string) error {
	for _, option := range supportedAppLanguages {
		if option.ID == id {
			return nil
		}
	}
	return errors.New("지원하지 않는 앱 언어입니다.")
}

func SavedAppLanguage(id string) string {
	if ValidateAppLanguage(id) == nil {
		return id
	}
	return DefaultAppLanguage
}
