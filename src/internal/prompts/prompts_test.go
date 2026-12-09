package prompts

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

func fileJSON(t *testing.T, name string) []byte {
	t.Helper()
	data, err := fs.ReadFile(files, name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// walkObject visits keys in the order a person wrote them in the JSON file.
func walkObject(t *testing.T, data []byte, visit func(string, json.RawMessage)) {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		t.Fatalf("expected a JSON object: %v", err)
	}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			t.Fatal(err)
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			t.Fatal(err)
		}
		visit(token.(string), value)
	}
}

func TestEmbeddedInstructions(t *testing.T) {
	var guidance []string
	walkObject(t, fileJSON(t, "general.json"), func(name string, raw json.RawMessage) {
		if name == "작성 지시" || name == "개인 검토 지시" || name == "개인 작성 지시" || name == "다듬기 지시" || name == "공개 진행 안내" {
			return
		}
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			t.Fatal(err)
		}
		guidance = append(guidance, name+": "+value)
	})
	var common Group
	var journals []Group
	instructions := map[string]map[string]string{}
	walkObject(t, fileJSON(t, "criteria.json"), func(name string, raw json.RawMessage) {
		g := Group{Name: name}
		items := map[string]string{}
		walkObject(t, raw, func(label string, instruction json.RawMessage) {
			var value string
			if err := json.Unmarshal(instruction, &value); err != nil {
				t.Fatal(err)
			}
			g.Items = append(g.Items, label)
			items[label] = value
		})
		instructions[name] = items
		g.Instructions = items
		if name == "common" {
			common = g
		} else {
			journals = append(journals, g)
		}
	})
	if got := Groups(); !reflect.DeepEqual(got, append([]Group{common}, journals...)) {
		t.Fatal("checkbox groups differ from the editable catalog or its ordering")
	}

	segments := []Segment{{"p1", "Abstract and introduction."}, {"p2", "Methods and findings."}, {"p3", "Discussion and conclusion."}}
	first := common.Items[0]
	commonCriteria := []criterion{{"common", first, instructions["common"][first]}}
	// A custom item may have the same label as a built-in criterion. Resolve
	// each within its group, preserve the saved order and send only checked text.
	saved := []CustomItem{{Name: first, Instruction: "Custom wording."}, {Name: "unused", Instruction: "Omitted."}, {Name: "last", Instruction: "Second custom."}}
	customCriteria := []criterion{{"custom", first, "Custom wording."}, {"custom", "last", "Second custom."}}
	customNames := []string{"last", first}
	check := func(s Selection, want []criterion) {
		t.Helper()
		system, user, err := ReviewRequest(segments, s, saved)
		if err != nil || system != strings.Join(guidance, "\n") {
			t.Fatalf("unexpected system instructions: %q, %v", system, err)
		}
		var payload struct {
			Journal  string      `json:"journal"`
			Criteria []criterion `json:"criteria"`
			Segments []Segment   `json:"segments"`
		}
		if err := json.Unmarshal([]byte(user), &payload); err != nil || payload.Journal != s.Journal ||
			!reflect.DeepEqual(payload.Criteria, want) || !reflect.DeepEqual(payload.Segments, segments) {
			t.Fatalf("unexpected structured request for %q: %q, %v", s.Journal, user, err)
		}
	}
	check(Selection{Common: []string{first}}, commonCriteria)
	check(Selection{Custom: customNames}, customCriteria)
	for _, j := range journals {
		last := j.Items[len(j.Items)-1]
		journalCriteria := []criterion{{"specific", last, instructions[j.Name][last]}}
		s := Selection{Journal: j.Name, Specific: []string{last}}
		check(s, journalCriteria)
		s.Common = []string{first}
		check(s, append(append([]criterion{}, commonCriteria...), journalCriteria...))
		s.Custom = customNames
		want := append(append([]criterion{}, commonCriteria...), customCriteria...)
		check(s, append(want, journalCriteria...))
	}
}

func TestInvalidSelection(t *testing.T) {
	item := Groups()[0].Items[0]
	saved := []CustomItem{{Name: "saved", Instruction: "Custom wording."}}
	for _, s := range []Selection{
		{}, {Common: []string{" "}}, {Common: []string{item, item}},
		{Specific: []string{item}}, {Journal: " ", Common: []string{item}},
		{Custom: []string{"removed after selection"}}, {Custom: []string{"saved", "saved"}},
	} {
		if system, user, err := ReviewRequest([]Segment{{"p1", "manuscript"}}, s, saved); err == nil || system != "" || user != "" {
			t.Fatal("invalid selection produced an outbound message")
		}
	}
	if _, _, err := ReviewRequest([]Segment{{"p1", " "}}, Selection{Common: []string{item}}, nil); err == nil {
		t.Fatal("empty manuscript produced an outbound message")
	}
}

func TestValidateCustomItems(t *testing.T) {
	if err := ValidateCustomItems(nil); err != nil {
		t.Fatal(err)
	}
	if err := ValidateCustomItems([]CustomItem{{Name: "검토", Instruction: "여러 줄\n지시사항"}}); err != nil {
		t.Fatal(err)
	}
	for _, items := range [][]CustomItem{
		{{Name: "", Instruction: "read"}},
		{{Name: " leading whitespace", Instruction: "read"}},
		{{Name: "term", Instruction: "\t \n"}},
		{{Name: "Item", Instruction: "one"}, {Name: "item", Instruction: "two"}},
	} {
		if err := ValidateCustomItems(items); err == nil {
			t.Errorf("accepted invalid custom items: %v", items)
		}
	}
}

func TestInvalidCatalog(t *testing.T) {
	for _, tc := range []struct{ file, description, json string }{
		{"general.json", "missing file", ""},
		{"general.json", "invalid JSON", `{"style":`},
		{"general.json", "empty", `{}`},
		{"general.json", "blank instruction", `{"style":"  "}`},
		{"general.json", "missing response instruction", `{"style":"brief","근거 위치":"cite"}`},
		{"general.json", "missing anchor instruction", `{"style":"brief","응답 형식":"JSON"}`},
		{"general.json", "missing draft instruction", `{"style":"brief","응답 형식":"JSON","근거 위치":"cite"}`},
		{"general.json", "missing personal review instruction", `{"응답 형식":"JSON","근거 위치":"cite","작성 지시":"draft","개인 작성 지시":"personal draft"}`},
		{"general.json", "missing personal draft instruction", `{"응답 형식":"JSON","근거 위치":"cite","작성 지시":"draft","개인 검토 지시":"personal review"}`},
		{"general.json", "missing polish instruction", `{"응답 형식":"JSON","근거 위치":"cite","작성 지시":"draft","개인 검토 지시":"personal review","개인 작성 지시":"personal draft"}`},
		{"general.json", "duplicate name", `{"style":"brief","style":"precise"}`},
		{"criteria.json", "missing common group", `{"A":{"a":"inspect"}}`},
		{"criteria.json", "extra document", `{"common":{"a":"inspect"}} {}`},
		{"criteria.json", "blank name", `{"common":{" ":"inspect"}}`},
		{"criteria.json", "duplicate common item", `{"common":{"a":"read","a":"verify"}}`},
		{"criteria.json", "wrong journal type", `{"common":{"a":"read"},"A":[{"b":"verify"}]}`},
		{"criteria.json", "empty journal", `{"common":{"a":"read"},"A":{}}`},
		{"criteria.json", "wrong instruction type", `{"common":{"a":"read"},"A":{"b":true}}`},
		{"criteria.json", "duplicate journal", `{"common":{"a":"read"},"A":{"b":"verify"},"A":{"c":"review"}}`},
		{"criteria.json", "duplicate journal item", `{"common":{"a":"read"},"A":{"a":"read","a":"verify"}}`},
	} {
		t.Run(tc.file+"/"+tc.description, func(t *testing.T) {
			input := fstest.MapFS{
				"general.json":  {Data: []byte(`{"응답 형식":"JSON","근거 위치":"cite","작성 지시":"draft","개인 검토 지시":"personal review","개인 작성 지시":"personal draft","다듬기 지시":"polish","공개 진행 안내":"commentary only","style":"brief"}`)},
				"criteria.json": {Data: []byte(`{"common":{"a":"read"},"A":{"b":"verify"}}`)},
			}
			if tc.json == "" {
				delete(input, tc.file)
			} else {
				input[tc.file].Data = []byte(tc.json)
			}
			_, err := load(input)
			if err == nil || !strings.Contains(err.Error(), tc.file) {
				t.Fatalf("expected error identifying %s, got %v", tc.file, err)
			}
		})
	}
}
