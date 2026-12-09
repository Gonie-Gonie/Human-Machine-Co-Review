package usage

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestProtectedUsageSessions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	s := store(dir)
	empty, err := s.load()
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("initial load must return an empty array: %v", err)
	}
	opened := time.Date(2026, 12, 9, 12, 34, 56, 0, time.FixedZone("KST", 9*3600))
	const name = "검토용 confidential paper.pdf"
	id, err := s.start(filepath.Join(dir, "private", name), opened)
	if err != nil {
		t.Fatal(err)
	}
	newer, err := s.start(name, opened.Add(time.Minute))
	if err != nil || newer == id {
		t.Fatal("each file open must create a distinct session")
	}
	initial, err := s.load()
	if err != nil || len(initial) != 2 || initial[0].ID != newer || initial[1].ID != id ||
		initial[0].Analysis != (Metrics{}) || initial[1].Document != name || !initial[1].OpenedAt.Equal(opened) {
		t.Fatalf("expected distinct empty sessions, newest first: %v", err)
	}
	known, zero := 0.0025, 0.0
	for _, call := range []struct {
		stage  string
		tokens int64
		known  bool
		cost   *float64
	}{
		{Analysis, 220, true, &known},
		{Analysis, 0, false, nil},
		{Draft, 50, true, &zero},
		{Polish, 130, true, nil},
	} {
		if err := s.record(id, call.stage, call.tokens, call.known, call.cost); err != nil {
			t.Fatal(err)
		}
	}
	reloaded, err := store(dir).load()
	if err != nil || len(reloaded) != 2 {
		t.Fatal("could not reload encrypted records")
	}
	session := reloaded[1]
	if session.Analysis != (Metrics{Calls: 2, Tokens: 220, UnknownTokens: 1, CostUSD: known, UnknownCosts: 1}) ||
		session.Draft != (Metrics{Calls: 1, Tokens: 50}) ||
		session.Polish != (Metrics{Calls: 1, Tokens: 130, UnknownCosts: 1}) ||
		!reflect.DeepEqual(reloaded[0], initial[0]) {
		t.Fatalf("unexpected metrics after reload: %+v", session)
	}
	descriptor, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal("could not verify directory protection")
	}
	control, _, err := descriptor.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		t.Fatal("usage store must have a protected directory DACL")
	}
	recordPath := filepath.Join(dir, dataFile)
	original, err := os.ReadFile(recordPath)
	if err != nil || len(original) == 0 || bytes.Contains(original, []byte(name)) || bytes.Contains(original, []byte(id)) {
		t.Fatal("usage records must be encrypted on disk")
	}
	if err := s.record(id, "unregistered-stage", 10, true, nil); err == nil {
		t.Fatal("unsupported stages must not be saved")
	}
	if err := s.record("00000000000000000000000000000000", Analysis, 1, true, nil); err == nil {
		t.Fatal("unknown sessions must not be added")
	}
	current, err := os.ReadFile(recordPath)
	if err != nil || !bytes.Equal(current, original) {
		t.Fatal("failed updates changed the original record")
	}
	broken := []byte("corrupt record")
	if err := os.WriteFile(recordPath, broken, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.start("replacement.pdf", opened); err == nil {
		t.Fatal("corrupt records must not be replaced")
	}
	current, err = os.ReadFile(recordPath)
	if err != nil || !bytes.Equal(current, broken) {
		t.Fatal("corrupt records must be left intact")
	}
}

func TestModelSessionPersistence(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	s := store(dir)
	opened := time.Now()
	old, err := s.start("same paper.pdf", opened)
	if err != nil || s.record(old, Analysis, 20, true, nil) != nil {
		t.Fatal("could not write a legacy record", err)
	}
	first := ModelUse{Provider: "openai", Model: "gpt-model", Effort: "low"}
	second := ModelUse{Provider: "openai", Model: "gpt-model", Effort: "high"}
	id, err := s.start("same paper.pdf", opened.Add(time.Second), first)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.record(id, Analysis, 30, true, nil, first); err != nil {
		t.Fatal(err)
	}
	if err := s.record(id, Draft, 10, true, nil, first); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, dataFile)
	before, err := os.ReadFile(path)
	if err != nil || bytes.Contains(before, []byte(first.Model)) {
		t.Fatal("model metadata must be encrypted")
	}
	if err := s.record(id, Polish, 50, true, nil, second); err == nil {
		t.Fatal("different effort must use a new session")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(after, before) {
		t.Fatal("rejected model change must not mutate a session")
	}
	newer, err := s.start("same paper.pdf", opened.Add(2*time.Second), second)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := store(dir).load()
	if err != nil || len(rows) != 3 {
		t.Fatal("could not reload model sessions", err)
	}
	if rows[0].ID != newer || !reflect.DeepEqual(rows[0].Models, []ModelUse{second}) || rows[0].Analysis.Calls != 0 ||
		rows[1].ID != id || !reflect.DeepEqual(rows[1].Models, []ModelUse{first}) || rows[1].Analysis.Tokens != 30 || rows[1].Draft.Tokens != 10 || rows[1].Polish.Calls != 0 ||
		rows[2].ID != old || len(rows[2].Models) != 0 || rows[2].Analysis.Tokens != 20 {
		t.Fatalf("unexpected session metadata after reload: %+v", rows)
	}
}

func TestConcurrentUsageUpdates(t *testing.T) {
	// Use a separate process as well as goroutines to exercise the stable file
	// lock when multiple app windows are recording a session.
	const childDir = "HMCR_USAGE_TEST_DIR"
	const childID = "HMCR_USAGE_TEST_ID"
	if dir := os.Getenv(childDir); dir != "" {
		if err := store(dir).record(os.Getenv(childID), Analysis, 19, true, nil); err != nil {
			t.Fatal(err)
		}
		return
	}
	dir := filepath.Join(t.TempDir(), "app")
	s := store(dir)
	id, err := s.start("usage fixture.pdf", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal("could not start fixture process")
	}
	child := exec.CommandContext(t.Context(), binary, "-test.run=^TestConcurrentUsageUpdates$")
	child.Env = append(os.Environ(), childDir+"="+dir, childID+"="+id)
	if err := child.Start(); err != nil {
		t.Fatal("could not start fixture process")
	}
	const count = 12
	var wg sync.WaitGroup
	for range count {
		wg.Go(func() {
			if err := s.record(id, Analysis, 7, true, nil); err != nil {
				t.Errorf("concurrent recording failed: %v", err)
			}
			if _, err := s.start("another paper.pdf", time.Now()); err != nil {
				t.Errorf("concurrent session creation failed: %v", err)
			}
		})
	}
	wg.Wait()
	if err := child.Wait(); err != nil {
		t.Fatalf("second process failed: %v", err)
	}
	sessions, err := s.load()
	if err != nil || len(sessions) != count+1 {
		t.Fatalf("parallel sessions missing: %v", err)
	}
	for _, session := range sessions {
		if session.ID == id {
			if session.Analysis != (Metrics{Calls: count + 1, Tokens: count*7 + 19, UnknownCosts: count + 1}) {
				t.Fatalf("parallel observations missing: %+v", session.Analysis)
			}
			return
		}
	}
	t.Fatal("initial session missing after parallel updates")
}
