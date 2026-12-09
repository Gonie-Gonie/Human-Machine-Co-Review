// Package prompts builds review instructions from the editable JSON files.
package prompts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"

	assets "github.com/Gonie-Gonie/Human-Machine-Co-Review/src/prompts"
)

type entry[T any] struct {
	name  string
	value T
}

// An ordinary Go map would lose the author's ordering and silently discard duplicate keys.
type object[T any] []entry[T]

func (o *object[T]) UnmarshalJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if start, err := d.Token(); err != nil || start != json.Delim('{') {
		return fmt.Errorf("expected an object")
	}
	var entries object[T]
	seen := make(map[string]bool)
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return err
		}
		name := token.(string)
		if name == "" || strings.TrimSpace(name) != name {
			return fmt.Errorf("invalid name %q", name)
		}
		key := strings.ToLower(name)
		if seen[key] {
			return fmt.Errorf("duplicate name %q", name)
		}
		seen[key] = true
		var value T
		if err := d.Decode(&value); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		entries = append(entries, entry[T]{name, value})
	}
	if len(entries) == 0 {
		return fmt.Errorf("empty object")
	}
	*o = entries
	return nil
}

type instructions = object[string]

type catalog struct {
	general  instructions
	common   instructions
	journals object[instructions]
}

var files = assets.Prompts
var embedded, loadErr = load(files)

func readObject(fsys fs.FS, file string, dst any) error {
	raw, err := fs.ReadFile(fsys, file)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	return nil
}

func (items object[T]) lookup(name string) (T, bool) {
	for _, it := range items {
		if it.name == name {
			return it.value, true
		}
	}
	var zero T
	return zero, false
}

func validateText(items instructions) error {
	for _, it := range items {
		if strings.TrimSpace(it.value) == "" {
			return fmt.Errorf("blank instruction for %q", it.name)
		}
	}
	return nil
}

func load(fsys fs.FS) (catalog, error) {
	var c catalog
	if err := readObject(fsys, "general.json", &c.general); err != nil {
		return catalog{}, err
	}
	if err := validateText(c.general); err != nil {
		return catalog{}, fmt.Errorf("general.json: %w", err)
	}
	for _, name := range []string{"응답 형식", "근거 위치", "작성 지시", "개인 검토 지시", "개인 작성 지시", "다듬기 지시", "공개 진행 안내"} {
		if _, ok := c.general.lookup(name); !ok {
			return catalog{}, fmt.Errorf("general.json: %s 지시사항이 필요합니다.", name)
		}
	}
	var groups object[instructions]
	if err := readObject(fsys, "criteria.json", &groups); err != nil {
		return catalog{}, err
	}
	for _, group := range groups {
		if err := validateText(group.value); err != nil {
			return catalog{}, fmt.Errorf("criteria.json: %s: %w", group.name, err)
		}
		if group.name == "common" {
			c.common = group.value
		} else {
			c.journals = append(c.journals, group)
		}
	}
	if c.common == nil {
		return catalog{}, fmt.Errorf("criteria.json: missing common")
	}
	return c, nil
}

// PublicProgressInstruction is appended only for APIs and models with a
// separate assistant commentary phase, not to the final response format.
func PublicProgressInstruction() string {
	value, _ := embedded.general.lookup("공개 진행 안내")
	return value
}

type Group struct {
	Name         string            `json:"name"`
	Items        []string          `json:"items"`
	Instructions map[string]string `json:"instructions"`
}

type Selection struct {
	Journal  string   `json:"journal"`
	Common   []string `json:"common"`
	Custom   []string `json:"custom"`
	Specific []string `json:"specific"`
}

type CustomItem struct {
	Name        string `json:"name"`
	Instruction string `json:"instruction"`
}

func ValidateCustomItems(items []CustomItem) error {
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if item.Name == "" || strings.TrimSpace(item.Name) != item.Name {
			return fmt.Errorf("항목 이름을 앞뒤 공백 없이 입력하세요.")
		}
		if strings.TrimSpace(item.Instruction) == "" {
			return fmt.Errorf("지시사항을 입력하세요.")
		}
		key := strings.ToLower(item.Name)
		if seen[key] {
			return fmt.Errorf("이름이 같은 사용자 항목이 있습니다.")
		}
		seen[key] = true
	}
	return nil
}

func group(name string, items instructions) Group {
	g := Group{Name: name, Items: make([]string, len(items)), Instructions: make(map[string]string, len(items))}
	for i, it := range items {
		g.Items[i] = it.name
		g.Instructions[it.name] = it.value
	}
	return g
}

func Groups() []Group {
	groups := []Group{group("common", embedded.common)}
	for _, j := range embedded.journals {
		groups = append(groups, group(j.name, j.value))
	}
	return groups
}

type criterion struct {
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Instruction string `json:"instruction"`
}

func appendChecked(checked *[]criterion, kind string, items instructions, names []string) error {
	if len(names) == 0 {
		return nil
	}
	wanted := make(map[string]bool, len(names))
	for _, name := range names {
		if wanted[name] {
			return fmt.Errorf("중복된 검토 항목입니다.")
		}
		wanted[name] = true
	}
	for _, it := range items {
		if wanted[it.name] {
			*checked = append(*checked, criterion{kind, it.name, it.value})
			delete(wanted, it.name)
		}
	}
	if len(wanted) != 0 {
		return fmt.Errorf("선택할 수 없는 검토 항목입니다.")
	}
	return nil
}

func selectedCriteria(selected Selection, customItems []CustomItem) ([]criterion, error) {
	if loadErr != nil {
		return nil, loadErr
	}
	if len(selected.Common)+len(selected.Custom)+len(selected.Specific) == 0 {
		return nil, fmt.Errorf("검토 항목을 선택하세요.")
	}
	var specific instructions
	if selected.Journal != "" {
		var ok bool
		specific, ok = embedded.journals.lookup(selected.Journal)
		if !ok {
			return nil, fmt.Errorf("등록되지 않은 저널입니다.")
		}
	}
	var checked []criterion
	if err := appendChecked(&checked, "common", embedded.common, selected.Common); err != nil {
		return nil, err
	}
	if len(selected.Custom) > 0 {
		if err := ValidateCustomItems(customItems); err != nil {
			return nil, err
		}
		custom := make(instructions, len(customItems))
		for i, item := range customItems {
			custom[i] = entry[string]{item.Name, item.Instruction}
		}
		if err := appendChecked(&checked, "custom", custom, selected.Custom); err != nil {
			return nil, err
		}
	}
	if err := appendChecked(&checked, "specific", specific, selected.Specific); err != nil {
		return nil, err
	}
	return checked, nil
}
