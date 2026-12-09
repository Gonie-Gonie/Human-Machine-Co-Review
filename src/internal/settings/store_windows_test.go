package settings

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Gonie-Gonie/Human-Machine-Co-Review/src/internal/prompts"
	"golang.org/x/sys/windows"
)

func TestProtectedSettings(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	s := store(dir)
	empty, err := s.access(nil)
	if err != nil || len(empty.Keys) != 0 || empty.Keys == nil {
		t.Fatalf("initial load failed: %v", err)
	}
	const secret = "fake-token-used-only-by-this-test"
	const personal = "Fixture personal instruction, stored alongside the credentials."
	_, err = s.access(func(data *Data) error {
		data.Provider, data.Model, data.Effort = "example", "model", "high"
		data.Keys["example"] = secret
		data.PersonalInstruction = personal
		data.ReviewLanguage, data.DraftLanguage = "ko", "ja"
		data.AppLanguage = "de"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, dataFile)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(original) == 0 || bytes.Contains(original, []byte(secret)) || bytes.Contains(original, []byte(personal)) {
		t.Fatal("expected encrypted settings on disk")
	}
	descriptor, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	control, _, err := descriptor.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		t.Fatal("store directory must have a protected DACL")
	}
	got, err := store(dir).access(nil)
	if err != nil || got.Keys["example"] != secret || got.Provider != "example" || got.Model != "model" || got.Effort != "high" || got.PersonalInstruction != personal || got.ReviewLanguage != "ko" || got.DraftLanguage != "ja" || got.AppLanguage != "de" {
		t.Fatalf("protected settings did not round-trip: %v", err)
	}
	rejected := errors.New("cancel")
	_, err = s.access(func(data *Data) error {
		delete(data.Keys, "example")
		return rejected
	})
	if !errors.Is(err, rejected) {
		t.Fatal("expected change to abort")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(after, original) {
		t.Fatal("aborted change modified the file")
	}
	broken := []byte("damaged record")
	if err := os.WriteFile(path, broken, 0600); err != nil {
		t.Fatal(err)
	}
	_, err = s.access(func(*Data) error {
		t.Fatal("update discarded unreadable data")
		return nil
	})
	after, readErr := os.ReadFile(path)
	if err == nil || readErr != nil || !bytes.Equal(after, broken) {
		t.Fatal("expected damaged file to remain intact")
	}
}

func TestSeparateProcessReadsProtectedRecord(t *testing.T) {
	const testDir = "HMCR_SETTINGS_CHILD_TEST_DIR"
	const personal = "Keep reviews concise.\nSI units."
	item := prompts.CustomItem{Name: "Units", Instruction: "Check the table units."}
	if dir := os.Getenv(testDir); dir != "" {
		data, err := store(dir).access(nil)
		if err != nil || data.Keys["provider"] != "restart-test" || len(data.CustomItems) != 1 || data.CustomItems[0] != item || data.PersonalInstruction != personal {
			t.Fatal("failed to reload protected record in a new process")
		}
		return
	}
	dir := filepath.Join(t.TempDir(), "app")
	_, err := store(dir).access(func(data *Data) error {
		data.Keys["provider"] = "restart-test"
		data.CustomItems = []prompts.CustomItem{item}
		data.PersonalInstruction = personal
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.CommandContext(t.Context(), binary, "-test.run=^TestSeparateProcessReadsProtectedRecord$")
	child.Env = append(os.Environ(), testDir+"="+dir)
	if output, err := child.CombinedOutput(); err != nil {
		t.Fatalf("second process: %v, %s", err, output)
	}
}

func TestParallelUpdatesPreserveKeys(t *testing.T) {
	s := store(filepath.Join(t.TempDir(), "app"))
	const count = 12
	var wg sync.WaitGroup
	for n := range count {
		wg.Go(func() {
			_, err := s.access(func(data *Data) error {
				data.Keys[fmt.Sprint(n)] = "test-only"
				return nil
			})
			if err != nil {
				t.Errorf("concurrent update failed: %v", err)
			}
		})
	}
	wg.Wait()
	got, err := s.access(nil)
	if err != nil || len(got.Keys) != count {
		t.Fatalf("lost concurrent updates: %d keys, %v", len(got.Keys), err)
	}
}
