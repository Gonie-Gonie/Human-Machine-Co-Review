package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

func Discover(ctx context.Context, providerID, key string) ([]Model, error) {
	if key == "" {
		return nil, errors.New("먼저 API 키를 저장하세요.")
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var models []Model
	var err error
	switch providerID {
	case "openai":
		models, err = discoverOpenAI(ctx, client, key)
	case "google":
		models, err = discoverGoogle(ctx, client, key)
	case "anthropic":
		models, err = discoverAnthropic(ctx, client, key)
	case "xai":
		models, err = discoverXAI(ctx, client, key)
	default:
		return nil, errors.New("지원하지 않는 AI 회사입니다.")
	}
	if err != nil {
		return nil, err
	}
	// Providers sometimes reuse a display name across multiple model versions.
	seen := make(map[string]bool)
	names := make(map[string]int)
	unique := make([]Model, 0, len(models))
	for _, m := range models {
		if validModelID(m.ID) && !seen[m.ID] {
			seen[m.ID] = true
			names[m.Name]++
			unique = append(unique, m)
		}
	}
	for i, m := range unique {
		if names[m.Name] > 1 && m.Name != m.ID {
			unique[i].Name = fmt.Sprintf("%s (%s)", m.Name, m.ID)
		}
	}
	slices.SortFunc(unique, func(a, b Model) int { return strings.Compare(a.ID, b.ID) })
	return unique, nil
}

func fetchModelPage(ctx context.Context, client *http.Client, endpoint string, headers http.Header, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return errors.New("모델 목록 요청을 준비할 수 없습니다.")
	}
	req.Header = headers
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("모델 목록을 조회할 수 없습니다. 네트워크 연결을 확인하세요.")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("모델 목록을 조회할 수 없습니다 (HTTP %d).", resp.StatusCode)
	}
	const maxBytes = 8 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil || len(body) > maxBytes || json.Unmarshal(body, dst) != nil {
		return errors.New("모델 목록 응답을 읽을 수 없습니다.")
	}
	return nil
}
