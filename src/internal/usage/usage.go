// Package usage keeps local, per-document generation usage aggregates.
// A session begins on each successful file open, even if no API call follows.
package usage

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"math"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	Analysis = "analysis"
	Draft    = "draft"
	Polish   = "polish"

	// The UI uses JavaScript numbers; keep these integer aggregates exact.
	maxCount = 1<<53 - 1
)

type Metrics struct {
	Calls         int64   `json:"calls"`
	Tokens        int64   `json:"tokens"`
	UnknownTokens int64   `json:"unknownTokens"`
	CostUSD       float64 `json:"costUSD"`
	UnknownCosts  int64   `json:"unknownCosts"`
}

// ModelUse records a model and inference setting used in a generation attempt.
type ModelUse struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Effort   string `json:"effort"`
}

var modelUseIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:-]*$`)

func (m ModelUse) Valid() bool {
	return len(m.Provider) <= 64 && modelUseIDPattern.MatchString(m.Provider) &&
		len(m.Model) <= 4096 && modelUseIDPattern.MatchString(m.Model) &&
		len(m.Effort) <= 64 && modelUseIDPattern.MatchString(m.Effort)
}

type Session struct {
	ID       string     `json:"id"`
	OpenedAt time.Time  `json:"openedAt"`
	Document string     `json:"document"`
	Models   []ModelUse `json:"models,omitempty"`
	Analysis Metrics    `json:"analysis"`
	Draft    Metrics    `json:"draft"`
	Polish   Metrics    `json:"polish"`
}

var (
	errInput    = errors.New("사용량 기록 정보가 올바르지 않습니다.")
	errTooLarge = errors.New("사용량 기록이 저장 가능한 크기를 초과했습니다.")
	errNotFound = errors.New("사용량 기록을 찾을 수 없습니다.")
	errRead     = errors.New("저장된 사용량 기록을 읽을 수 없습니다.")
	errWrite    = errors.New("사용량 기록을 저장할 수 없습니다.")
)

func documentName(name string) (string, error) {
	// Accept a path defensively; only its basename can reach the persisted log.
	name = path.Base(strings.ReplaceAll(filepath.Base(name), "\\", "/"))
	if !utf8.ValidString(name) || strings.TrimSpace(name) == "" || name == "." || name == ".." ||
		strings.ContainsAny(name, ":/\\") || len(name) > 4096 ||
		strings.IndexFunc(name, unicode.IsControl) != -1 {
		return "", errInput
	}
	return name, nil
}

func validID(id string) bool {
	if len(id) != 32 || strings.ToLower(id) != id {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func newSession(document string, opened time.Time, models ...ModelUse) (Session, error) {
	name, err := documentName(document)
	if err != nil || opened.IsZero() || opened.UTC().Year() < 1 || opened.UTC().Year() > 9999 ||
		len(models) > 1 || len(models) == 1 && !models[0].Valid() {
		return Session{}, errInput
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return Session{}, errWrite
	}
	return Session{ID: hex.EncodeToString(id[:]), OpenedAt: opened.UTC(), Document: name, Models: append([]ModelUse(nil), models...)}, nil
}

func validCost(cost float64) bool {
	return cost >= 0 && !math.IsNaN(cost) && !math.IsInf(cost, 0)
}

func (m Metrics) valid() bool {
	return m.Calls >= 0 && m.Calls <= maxCount &&
		m.UnknownTokens >= 0 && m.UnknownTokens <= m.Calls &&
		m.UnknownCosts >= 0 && m.UnknownCosts <= m.Calls &&
		m.Tokens >= 0 && m.Tokens <= maxCount && validCost(m.CostUSD) &&
		(m.UnknownTokens < m.Calls || m.Tokens == 0) &&
		(m.UnknownCosts < m.Calls || m.CostUSD == 0)
}

// apply increments one count even if the service did not return usage.
// Unknown measurements are counted separately, not silently treated as zero.
func (m *Metrics) apply(tokens int64, tokensKnown bool, costUSD *float64) error {
	if tokens < 0 || tokens > maxCount || costUSD != nil && !validCost(*costUSD) {
		return errInput
	}
	next := *m
	if next.Calls == maxCount {
		return errTooLarge
	}
	next.Calls++
	if tokensKnown {
		if tokens > maxCount-next.Tokens {
			return errTooLarge
		}
		next.Tokens += tokens
	} else {
		next.UnknownTokens++
	}
	if costUSD != nil {
		next.CostUSD += *costUSD
		if !validCost(next.CostUSD) {
			return errTooLarge
		}
	} else {
		next.UnknownCosts++
	}
	*m = next
	return nil
}

func record(sessions []Session, sessionID, stage string, tokens int64, tokensKnown bool, costUSD *float64, models ...ModelUse) error {
	if !validID(sessionID) || (stage != Analysis && stage != Draft && stage != Polish) ||
		tokens < 0 || tokens > maxCount || costUSD != nil && !validCost(*costUSD) ||
		len(models) > 1 || len(models) == 1 && !models[0].Valid() {
		return errInput
	}
	for i := range sessions {
		session := &sessions[i]
		if session.ID != sessionID {
			continue
		}
		if len(models) == 1 && len(session.Models) != 0 && session.Models[0] != models[0] {
			return errInput
		}
		metrics := &session.Polish
		switch stage {
		case Analysis:
			metrics = &session.Analysis
		case Draft:
			metrics = &session.Draft
		}
		if err := metrics.apply(tokens, tokensKnown, costUSD); err != nil {
			return err
		}
		if len(models) == 1 && len(session.Models) == 0 {
			session.Models = append(session.Models, models[0])
		}
		return nil
	}
	return errNotFound
}

func validate(sessions []Session) error {
	seen := make(map[string]bool, len(sessions))
	for _, s := range sessions {
		name, err := documentName(s.Document)
		if err != nil || name != s.Document || !validID(s.ID) || seen[s.ID] ||
			s.OpenedAt.IsZero() || !s.Analysis.valid() || !s.Draft.valid() || !s.Polish.valid() ||
			len(s.Models) > 1 || len(s.Models) == 1 && !s.Models[0].Valid() {
			return errRead
		}
		seen[s.ID] = true
	}
	return nil
}

func newestFirst(sessions []Session) {
	sort.Slice(sessions, func(i, j int) bool {
		if sessions[i].OpenedAt.Equal(sessions[j].OpenedAt) {
			return sessions[i].ID < sessions[j].ID
		}
		return sessions[i].OpenedAt.After(sessions[j].OpenedAt)
	})
}

// Start persists a row for a file open or a change in generation settings.
func Start(document string, opened time.Time, models ...ModelUse) (string, error) {
	s, err := currentStore()
	if err != nil {
		return "", err
	}
	return s.start(document, opened, models...)
}

// Record atomically adds one API generation observation to the given session.
// A nil cost represents unknown pricing, and a known zero is a legitimate cost.
// The optional model identifies the model and inference level used in the call.
func Record(sessionID, stage string, tokens int64, tokensKnown bool, costUSD *float64, models ...ModelUse) error {
	s, err := currentStore()
	if err != nil {
		return err
	}
	return s.record(sessionID, stage, tokens, tokensKnown, costUSD, models...)
}

// Load returns every session with the most recently opened documents first.
func Load() ([]Session, error) {
	s, err := currentStore()
	if err != nil {
		return nil, err
	}
	return s.load()
}

type store string

func (s store) start(document string, opened time.Time, models ...ModelUse) (string, error) {
	session, err := newSession(document, opened, models...)
	if err != nil {
		return "", err
	}
	_, err = s.access(func(sessions *[]Session) error {
		for _, old := range *sessions {
			if old.ID == session.ID {
				return errWrite
			}
		}
		*sessions = append(*sessions, session)
		return nil
	})
	if err != nil {
		return "", err
	}
	return session.ID, nil
}

func (s store) record(sessionID, stage string, tokens int64, tokensKnown bool, costUSD *float64, models ...ModelUse) error {
	_, err := s.access(func(sessions *[]Session) error {
		return record(*sessions, sessionID, stage, tokens, tokensKnown, costUSD, models...)
	})
	return err
}

func (s store) load() ([]Session, error) {
	sessions, err := s.access(nil)
	if err != nil {
		return nil, err
	}
	newestFirst(sessions)
	if sessions == nil {
		sessions = []Session{}
	}
	return sessions, nil
}
