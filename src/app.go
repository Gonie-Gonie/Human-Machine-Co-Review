package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/paper"
	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/provider"
	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/settings"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx context.Context
}

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

type Selection struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Effort   string `json:"effort"`
}

// SettingsView is the only settings representation returned across the JS bridge.
type SettingsView struct {
	Selection Selection           `json:"selection"`
	Providers []provider.Provider `json:"providers"`
	HasKey    map[string]bool     `json:"hasKey"`
}

func publicSettings(data settings.Data) SettingsView {
	providers := provider.Catalog()
	selected := Selection{data.Provider, data.Model, data.Effort}
	if selected.Provider == "" {
		first := providers[0]
		selected = Selection{first.ID, first.Models[0].ID, "default"}
	}
	hasKey := make(map[string]bool, len(providers))
	for _, p := range providers {
		hasKey[p.ID] = data.Keys[p.ID] != ""
	}
	return SettingsView{selected, providers, hasKey}
}

func (a *App) GetSettings() (SettingsView, error) {
	data, err := settings.Load()
	if err != nil {
		return SettingsView{}, err
	}
	return publicSettings(data), nil
}

func updateSelection(data *settings.Data, selected Selection, key string, removeKey bool) error {
	if err := provider.Validate(selected.Provider, selected.Model, selected.Effort); err != nil {
		return err
	}
	if len(key) > 4096 || strings.IndexFunc(key, func(r rune) bool { return r < 0x21 || r > 0x7e }) >= 0 {
		return errors.New("API 키 형식을 확인하세요.")
	}
	if removeKey && key != "" {
		return errors.New("키 교체와 삭제 중 하나를 선택하세요.")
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
	var view SettingsView
	err := settings.Update(func(data *settings.Data) error {
		if err := updateSelection(data, selected, key, removeKey); err != nil {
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
	Name string `json:"name"`
	Text string `json:"text"`
}

func (a *App) OpenPaper() (*Paper, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "파일 열기",
		Filters: []runtime.FileFilter{
			{DisplayName: "논문 (*.docx, *.pdf, *.tex)", Pattern: "*.docx;*.pdf;*.tex"},
		},
	})
	if err != nil {
		return nil, errors.New("파일 선택 창을 열 수 없습니다.")
	}
	if path == "" {
		return nil, nil
	}
	text, err := paper.Read(path)
	if err != nil {
		return nil, err
	}
	return &Paper{filepath.Base(path), text}, nil
}

func (a *App) Review(text string, selected Selection) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", errors.New("본문이 비어 있습니다.")
	}
	if len(text) > paper.MaxTextBytes {
		return "", errors.New("본문을 1 MiB 이하로 줄이세요.")
	}
	data, err := settings.Load()
	if err != nil {
		return "", err
	}
	// Another window may have changed the destination since this preview opened.
	if selected != (Selection{data.Provider, data.Model, data.Effort}) {
		return "", errors.New("설정이 바뀌었습니다. 모델을 확인하세요.")
	}
	return provider.Review(a.ctx, selected.Provider, selected.Model, selected.Effort, data.Keys[selected.Provider], text)
}
