package prompts

import "fmt"

const (
	DefaultReviewLanguage = "auto"
	DefaultDraftLanguage  = "en"
)

// LanguageOption is shared with the searchable language menus. Search contains
// common English and native-language aliases in addition to the Korean label.
type LanguageOption struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Search string `json:"search"`
}

type language struct {
	LanguageOption
	promptName string
}

func lang(id, name, promptName, aliases string) language {
	return language{LanguageOption{id, name, promptName + " " + aliases}, promptName}
}

var supportedLanguages = []language{
	lang("auto", "자동", "Automatic", "원고 언어 문서 언어 manuscript"),
	lang("ko", "한국어", "Korean", "한국말"),
	lang("en", "영어", "English", ""),
	lang("ja", "일본어", "Japanese", "日本語"),
	lang("zh-Hans", "중국어(간체)", "Simplified Chinese", "简体中文 普通话 Mandarin"),
	lang("zh-Hant", "중국어(번체)", "Traditional Chinese", "繁體中文 國語 Mandarin"),
	lang("es", "스페인어", "Spanish", "Español"),
	lang("fr", "프랑스어", "French", "Français 불어"),
	lang("de", "독일어", "German", "Deutsch"),
	lang("it", "이탈리아어", "Italian", "Italiano"),
	lang("pt", "포르투갈어", "Portuguese", "Português"),
	lang("nl", "네덜란드어", "Dutch", "Nederlands"),
	lang("ru", "러시아어", "Russian", "Русский"),
	lang("uk", "우크라이나어", "Ukrainian", "Українська"),
	lang("pl", "폴란드어", "Polish", "Polski"),
	lang("cs", "체코어", "Czech", "Čeština"),
	lang("sk", "슬로바키아어", "Slovak", "Slovenčina"),
	lang("sl", "슬로베니아어", "Slovenian", "Slovenščina"),
	lang("hr", "크로아티아어", "Croatian", "Hrvatski"),
	lang("sr", "세르비아어", "Serbian", "Српски Srpski"),
	lang("bg", "불가리아어", "Bulgarian", "Български"),
	lang("ro", "루마니아어", "Romanian", "Română"),
	lang("hu", "헝가리어", "Hungarian", "Magyar"),
	lang("el", "그리스어", "Greek", "Ελληνικά"),
	lang("da", "덴마크어", "Danish", "Dansk"),
	lang("no", "노르웨이어", "Norwegian", "Norsk"),
	lang("sv", "스웨덴어", "Swedish", "Svenska"),
	lang("fi", "핀란드어", "Finnish", "Suomi"),
	lang("is", "아이슬란드어", "Icelandic", "Íslenska"),
	lang("et", "에스토니아어", "Estonian", "Eesti"),
	lang("lv", "라트비아어", "Latvian", "Latviešu"),
	lang("lt", "리투아니아어", "Lithuanian", "Lietuvių"),
	lang("tr", "튀르키예어", "Turkish", "Türkçe 터키어"),
	lang("ar", "아랍어", "Arabic", "العربية"),
	lang("he", "히브리어", "Hebrew", "עברית"),
	lang("fa", "페르시아어", "Persian", "فارسی Farsi"),
	lang("ur", "우르두어", "Urdu", "اردو"),
	lang("hi", "힌디어", "Hindi", "हिन्दी 인도어"),
	lang("bn", "벵골어", "Bengali", "বাংলা Bangla"),
	lang("ta", "타밀어", "Tamil", "தமிழ்"),
	lang("te", "텔루구어", "Telugu", "తెలుగు"),
	lang("mr", "마라티어", "Marathi", "मराठी"),
	lang("gu", "구자라트어", "Gujarati", "ગુજરાતી"),
	lang("ne", "네팔어", "Nepali", "नेपाली"),
	lang("si", "싱할라어", "Sinhala", "සිංහල"),
	lang("id", "인도네시아어", "Indonesian", "Bahasa Indonesia"),
	lang("ms", "말레이어", "Malay", "Bahasa Melayu"),
	lang("th", "태국어", "Thai", "ไทย"),
	lang("vi", "베트남어", "Vietnamese", "Tiếng Việt"),
	lang("tl", "필리핀어", "Filipino", "Tagalog 타갈로그어"),
	lang("my", "미얀마어", "Burmese", "မြန်မာ Myanmar"),
	lang("km", "크메르어", "Khmer", "ភាសាខ្មែរ 캄보디아어"),
	lang("lo", "라오어", "Lao", "ລາວ 라오스어"),
	lang("mn", "몽골어", "Mongolian", "Монгол"),
	lang("kk", "카자흐어", "Kazakh", "Қазақша"),
	lang("uz", "우즈베크어", "Uzbek", "Oʻzbekcha"),
	lang("ka", "조지아어", "Georgian", "ქართული"),
	lang("hy", "아르메니아어", "Armenian", "Հայերեն"),
	lang("az", "아제르바이잔어", "Azerbaijani", "Azərbaycanca"),
	lang("sw", "스와힐리어", "Swahili", "Kiswahili"),
	lang("af", "아프리칸스어", "Afrikaans", ""),
	lang("am", "암하라어", "Amharic", "አማርኛ"),
}

func Languages() []LanguageOption {
	options := make([]LanguageOption, len(supportedLanguages))
	for i, item := range supportedLanguages {
		options[i] = item.LanguageOption
	}
	return options
}

func languageByID(id string) (language, bool) {
	for _, item := range supportedLanguages {
		if item.ID == id {
			return item, true
		}
	}
	return language{}, false
}

// SavedLanguage supplies the default when reading settings created before
// language selection was added or when a saved option is unavailable.
func SavedLanguage(id, defaultID string) string {
	if _, ok := languageByID(id); ok {
		return id
	}
	return defaultID
}

func ValidateLanguage(id string) error {
	if _, ok := languageByID(id); !ok {
		return fmt.Errorf("지원되는 출력 언어를 선택하세요.")
	}
	return nil
}
