package main

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/paper"
	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/prompts"
	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/provider"
	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/settings"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx     context.Context
	preview pdfPreview
	usage   usageTracker
}

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

type Selection struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Effort   string `json:"effort"`
}

// SettingsView is the only settings representation returned across the JS bridge.
type SettingsView struct {
	Selection           Selection                `json:"selection"`
	Providers           []provider.Provider      `json:"providers"`
	Criteria            []prompts.Group          `json:"criteria"`
	CustomItems         []prompts.CustomItem     `json:"customItems"`
	HasKey              map[string]bool          `json:"hasKey"`
	PersonalInstruction string                   `json:"personalInstruction"`
	ReviewLanguage      string                   `json:"reviewLanguage"`
	DraftLanguage       string                   `json:"draftLanguage"`
	Languages           []prompts.LanguageOption `json:"languages"`
	AppLanguage         string                   `json:"appLanguage"`
	AppLanguages        []prompts.LanguageOption `json:"appLanguages"`
}

func publicSettings(data settings.Data) SettingsView {
	providers := data.ModelLists.Providers()
	selected := Selection{Provider: data.Provider, Model: data.Model, Effort: data.Effort}
	if selected.Provider == "" {
		first := providers[0]
		selected.Provider, selected.Model, selected.Effort = first.ID, first.Models[0].ID, "default"
	}
	hasKey := make(map[string]bool, len(providers))
	for _, p := range providers {
		hasKey[p.ID] = data.Keys[p.ID] != ""
	}
	items := data.CustomItems
	if items == nil {
		items = []prompts.CustomItem{}
	}
	return SettingsView{
		Selection: selected, Providers: providers, Criteria: prompts.Groups(), CustomItems: items,
		HasKey: hasKey, PersonalInstruction: data.PersonalInstruction,
		ReviewLanguage: prompts.SavedLanguage(data.ReviewLanguage, prompts.DefaultReviewLanguage),
		DraftLanguage:  prompts.SavedLanguage(data.DraftLanguage, prompts.DefaultDraftLanguage),
		Languages:      prompts.Languages(),
		AppLanguage:    settings.SavedAppLanguage(data.AppLanguage),
		AppLanguages:   settings.AppLanguages(),
	}
}

func (a *App) GetSettings() (SettingsView, error) {
	data, err := settings.Load()
	if err != nil {
		return SettingsView{}, err
	}
	return publicSettings(data), nil
}

// RefreshModels contacts only the selected provider's model listing endpoint.
// The key stays in Go and no manuscript content is included.
func (a *App) RefreshModels(providerID string) ([]provider.Model, error) {
	data, err := settings.Load()
	if err != nil {
		return nil, err
	}
	key := data.Keys[providerID]
	models, err := provider.Discover(a.ctx, providerID, key)
	if err != nil {
		return nil, err
	}
	if len(models) == 0 {
		return nil, errors.New("이 키로 조회된 검토용 텍스트 모델이 없습니다.")
	}
	err = settings.Update(func(current *settings.Data) error {
		if current.Keys[providerID] != key {
			return errors.New("API 키가 바뀌었습니다. 목록을 다시 여세요.")
		}
		if current.ModelLists == nil {
			current.ModelLists = make(provider.ModelLists)
		}
		current.ModelLists[providerID] = models
		return nil
	})
	if err != nil {
		return nil, err
	}
	return models, nil
}

func updateSelection(data *settings.Data, selected Selection, key string, removeKey bool) error {
	if err := data.ModelLists.Validate(selected.Provider, selected.Model, selected.Effort); err != nil {
		return err
	}
	if len(key) > 4096 || strings.IndexFunc(key, func(r rune) bool { return r < 0x21 || r > 0x7e }) >= 0 {
		return errors.New("API 키 형식을 확인하세요.")
	}
	if removeKey && key != "" {
		return errors.New("키 교체와 삭제 중 하나를 선택하세요.")
	}
	if removeKey || key != "" && key != data.Keys[selected.Provider] {
		delete(data.ModelLists, selected.Provider)
	}
	if removeKey {
		delete(data.Keys, selected.Provider)
	} else if key != "" {
		data.Keys[selected.Provider] = key
	}
	data.Provider, data.Model, data.Effort = selected.Provider, selected.Model, selected.Effort
	return nil
}

func (a *App) SaveSettings(selected Selection, key string, removeKey bool) (SettingsView, error) {
	return a.changeUsageSettings(func(data *settings.Data) error {
		return updateSelection(data, selected, key, removeKey)
	})
}

// updateAISettings validates the personal instruction before touching model
// selection or credentials. changeSettings commits both together.
func updateAISettings(data *settings.Data, selected Selection, key string, removeKey bool, personalInstruction string) error {
	instruction, err := prompts.NormalizePersonalInstruction(personalInstruction)
	if err != nil {
		return err
	}
	if err := updateSelection(data, selected, key, removeKey); err != nil {
		return err
	}
	data.PersonalInstruction = instruction
	return nil
}

func (a *App) SaveAISettings(selected Selection, key string, removeKey bool, personalInstruction string) (SettingsView, error) {
	return a.changeUsageSettings(func(data *settings.Data) error {
		return updateAISettings(data, selected, key, removeKey, personalInstruction)
	})
}

func updateGeneralSettings(data *settings.Data, reviewLanguage, draftLanguage string) error {
	if err := prompts.ValidateLanguage(reviewLanguage); err != nil {
		return err
	}
	if err := prompts.ValidateLanguage(draftLanguage); err != nil {
		return err
	}
	data.ReviewLanguage, data.DraftLanguage = reviewLanguage, draftLanguage
	return nil
}

func (a *App) SaveGeneralSettings(reviewLanguage, draftLanguage string) (SettingsView, error) {
	return changeSettings(func(data *settings.Data) error {
		return updateGeneralSettings(data, reviewLanguage, draftLanguage)
	})
}

func updateLanguageSettings(data *settings.Data, reviewLanguage, draftLanguage, appLanguage string) error {
	if err := settings.ValidateAppLanguage(appLanguage); err != nil {
		return err
	}
	if err := updateGeneralSettings(data, reviewLanguage, draftLanguage); err != nil {
		return err
	}
	data.AppLanguage = appLanguage
	return nil
}

func (a *App) SaveLanguageSettings(reviewLanguage, draftLanguage, appLanguage string) (SettingsView, error) {
	return changeSettings(func(data *settings.Data) error {
		return updateLanguageSettings(data, reviewLanguage, draftLanguage, appLanguage)
	})
}

// Delete only the requested provider's local credential and account-specific
// model cache. Unlike SaveAISettings, this action does not save other edits.
func removeAPIKey(data *settings.Data, providerID string) error {
	for _, p := range provider.Catalog() {
		if p.ID != providerID {
			continue
		}
		delete(data.Keys, providerID)
		delete(data.ModelLists, providerID)
		if data.Provider == providerID && data.ModelLists.Validate(data.Provider, data.Model, data.Effort) != nil {
			// Account-specific models may disappear when their key is removed.
			data.Model, data.Effort = p.Models[0].ID, p.Models[0].Efforts[0]
		}
		return nil
	}
	return errors.New("AI 회사를 확인하세요.")
}

func (a *App) RemoveAPIKey(providerID string) (SettingsView, error) {
	return a.changeUsageSettings(func(data *settings.Data) error {
		return removeAPIKey(data, providerID)
	})
}

func replaceCustomItems(data *settings.Data, items, previous []prompts.CustomItem) error {
	if !slices.Equal(data.CustomItems, previous) {
		return errors.New("다른 창에서 항목이 바뀌었습니다. 설정을 다시 열어 확인하세요.")
	}
	if err := prompts.ValidateCustomItems(items); err != nil {
		return err
	}
	data.CustomItems = slices.Clone(items)
	return nil
}

func (a *App) SaveCustomItems(items, previous []prompts.CustomItem) (SettingsView, error) {
	return changeSettings(func(data *settings.Data) error {
		return replaceCustomItems(data, items, previous)
	})
}

func changeSettings(change func(*settings.Data) error) (SettingsView, error) {
	var view SettingsView
	err := settings.Update(func(data *settings.Data) error {
		if err := change(data); err != nil {
			return err
		}
		view = publicSettings(*data)
		return nil
	})
	if err != nil {
		return SettingsView{}, err
	}
	return view, nil
}

type Paper struct {
	Name            string         `json:"name"`
	Text            string         `json:"text"`
	Preview         *paper.Preview `json:"preview,omitempty"`
	PDFURL          string         `json:"pdfURL,omitempty"`
	TextUnavailable string         `json:"textUnavailable,omitempty"`
}

func paperDialogLabels(appLanguage string) (title, filter string) {
	labels := map[string][2]string{
		"en": {"Open file", "Manuscripts"},
		"ko": {"파일 열기", "논문"},
		"ja": {"ファイルを開く", "論文"},
		"es": {"Abrir archivo", "Manuscritos"},
		"fr": {"Ouvrir un fichier", "Manuscrits"},
		"de": {"Datei öffnen", "Manuskripte"},
		"pt": {"Abrir arquivo", "Manuscritos"},
		"it": {"Apri file", "Manoscritti"},
		"ru": {"Открыть файл", "Рукописи"},
		"id": {"Buka file", "Naskah"},
	}
	label := labels[settings.SavedAppLanguage(appLanguage)]
	return label[0], label[1] + " (*.docx, *.pdf, *.tex)"
}

func (a *App) OpenPaper() (*Paper, error) {
	data, _ := settings.Load()
	title, filter := paperDialogLabels(data.AppLanguage)
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: title,
		Filters: []runtime.FileFilter{
			{DisplayName: filter, Pattern: "*.docx;*.pdf;*.tex"},
		},
	})
	if err != nil {
		return nil, errors.New("파일 선택 창을 열 수 없습니다.")
	}
	if path == "" {
		return nil, nil
	}
	doc, err := paper.Open(path)
	if err != nil {
		return nil, err
	}
	a.startUsageSession(filepath.Base(path))
	return &Paper{
		Name: filepath.Base(path), Text: doc.Text, Preview: doc.Preview,
		PDFURL: a.preview.replace(doc.PDF), TextUnavailable: doc.TextUnavailable,
	}, nil
}

type ReviewProgress struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Text string `json:"text"`
}

func (a *App) Review(segments []prompts.Segment, selected Selection, criteria prompts.Selection, requestID string) (prompts.ReviewResult, error) {
	data, ctx, err := a.generationSettings("analysis", selected)
	if err != nil {
		return prompts.ReviewResult{}, err
	}
	return reviewPaper(ctx, segments, selected, criteria, data, func(kind, text string) {
		runtime.EventsEmit(a.ctx, "review:progress", ReviewProgress{ID: requestID, Type: kind, Text: text})
	})
}

func reviewPaper(ctx context.Context, segments []prompts.Segment, selected Selection, criteria prompts.Selection, data settings.Data, emit provider.ProgressFunc) (prompts.ReviewResult, error) {
	// Another window may have changed the review settings since this preview opened.
	view := publicSettings(data)
	if selected != view.Selection {
		return prompts.ReviewResult{}, errors.New("분석 설정이 바뀌었습니다. 설정을 확인하세요.")
	}
	return provider.Review(ctx, selected.Provider, selected.Model, selected.Effort, data.Keys[selected.Provider], segments, criteria, data.CustomItems, data.ModelLists, emit, data.PersonalInstruction, view.ReviewLanguage)
}

func (a *App) Draft(input prompts.DraftInput, selected Selection, requestID string) (prompts.DraftResult, error) {
	data, ctx, err := a.generationSettings("draft", selected)
	if err != nil {
		return prompts.DraftResult{}, err
	}
	view := publicSettings(data)
	return provider.Draft(ctx, selected.Provider, selected.Model, selected.Effort, data.Keys[selected.Provider], input, data.ModelLists, func(kind, text string) {
		runtime.EventsEmit(a.ctx, "draft:progress", ReviewProgress{ID: requestID, Type: kind, Text: text})
	}, data.PersonalInstruction, view.DraftLanguage)
}

func (a *App) Polish(input prompts.PolishInput, selected Selection, requestID string) (prompts.DraftResult, error) {
	data, ctx, err := a.generationSettings("polish", selected)
	if err != nil {
		return prompts.DraftResult{}, err
	}
	view := publicSettings(data)
	return provider.Polish(ctx, selected.Provider, selected.Model, selected.Effort, data.Keys[selected.Provider], input, data.ModelLists, func(kind, text string) {
		runtime.EventsEmit(a.ctx, "polish:progress", ReviewProgress{ID: requestID, Type: kind, Text: text})
	}, data.PersonalInstruction, view.DraftLanguage)
}
