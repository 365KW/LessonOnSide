package api

import (
	"encoding/json"
	"testing"
)

type quizTestBlank struct {
	ID      int      `json:"id"`
	Answers []string `json:"answers"`
}

func testRaw(t *testing.T, value interface{}) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal test value: %v", err)
	}
	return data
}

func TestGradeQuizFillBlanks(t *testing.T) {
	module := map[string]json.RawMessage{
		"kind": testRaw(t, "fill"),
		"blanks": testRaw(t, []quizTestBlank{
			{ID: 1, Answers: []string{"Hello", "你好"}},
			{ID: 2, Answers: []string{"World"}},
		}),
	}
	cases := []struct {
		name   string
		answer map[string]string
		want   bool
	}{
		{"exact", map[string]string{"1": "Hello", "2": "World"}, true},
		{"alternate answer", map[string]string{"1": "你好", "2": "World"}, true},
		{"case ignored", map[string]string{"1": "hello", "2": "world"}, true},
		{"full width ignored", map[string]string{"1": "Ｈｅｌｌｏ", "2": "Ｗｏｒｌｄ"}, true},
		{"second blank wrong", map[string]string{"1": "Hello", "2": "There"}, false},
		{"second blank missing", map[string]string{"1": "Hello"}, false},
		{"empty blank", map[string]string{"1": "  ", "2": "World"}, false},
	}
	for _, test := range cases {
		if got := gradeQuizModule(module, testRaw(t, test.answer)); got != test.want {
			t.Fatalf("%s = %v, want %v", test.name, got, test.want)
		}
	}
}

func TestGradeQuizFillBlanksCaseSensitive(t *testing.T) {
	module := map[string]json.RawMessage{
		"kind":       testRaw(t, "fill"),
		"ignoreCase": testRaw(t, false),
		"blanks":     testRaw(t, []quizTestBlank{{ID: 1, Answers: []string{"Hello"}}}),
	}
	if gradeQuizModule(module, testRaw(t, map[string]string{"1": "hello"})) {
		t.Fatal("case difference was ignored")
	}
}

func TestPublicQuizModulesHideBlankAnswers(t *testing.T) {
	raw := testRaw(t, []struct {
		Kind   string          `json:"kind"`
		Title  string          `json:"title"`
		Blanks []quizTestBlank `json:"blanks"`
	}{
		{
			Kind:  "fill",
			Title: "{1}",
			Blanks: []quizTestBlank{
				{ID: 1, Answers: []string{"Secret"}},
			},
		},
	})
	modules, err := publicQuizModules(raw)
	if err != nil {
		t.Fatal(err)
	}
	blanks, ok := rawJSONArray(modules[0]["blanks"])
	if !ok || len(blanks) == 0 {
		t.Fatalf("blanks = %#v", modules[0]["blanks"])
	}
	blank, ok := rawJSONObject(blanks[0])
	if !ok {
		t.Fatalf("blank = %#v", blanks[0])
	}
	if _, ok := blank["answers"]; ok {
		t.Fatal("accepted answers leaked to the student")
	}
}

func TestValidateQuizFillBlanks(t *testing.T) {
	valid := testRaw(t, []struct {
		Kind   string          `json:"kind"`
		Title  string          `json:"title"`
		Blanks []quizTestBlank `json:"blanks"`
	}{
		{
			Kind:  "fill",
			Title: "1 + 1 = {1}, 2 + 2 = {2}",
			Blanks: []quizTestBlank{
				{ID: 1, Answers: []string{"2"}},
				{ID: 2, Answers: []string{"4"}},
			},
		},
	})
	if err := validateQuizModules(valid); err != nil {
		t.Fatalf("valid question rejected: %v", err)
	}
	missingAnswer := testRaw(t, []struct {
		Kind   string          `json:"kind"`
		Title  string          `json:"title"`
		Blanks []quizTestBlank `json:"blanks"`
	}{
		{
			Kind:  "fill",
			Title: "{1}",
			Blanks: []quizTestBlank{
				{ID: 1, Answers: []string{" "}},
			},
		},
	})
	if err := validateQuizModules(missingAnswer); err == nil {
		t.Fatal("blank without an answer was accepted")
	}
}
