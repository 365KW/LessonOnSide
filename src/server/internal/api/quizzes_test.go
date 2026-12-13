package api

import (
	"encoding/json"
	"testing"
)

func TestGradeQuizFillBlanks(t *testing.T) {
	module := map[string]any{
		"kind": "fill",
		"blanks": []any{
			map[string]any{"id": float64(1), "answers": []any{"Hello", "你好"}},
			map[string]any{"id": float64(2), "answers": []any{"World"}},
		},
	}
	cases := []struct {
		name   string
		answer any
		want   bool
	}{
		{"exact", map[string]any{"1": "Hello", "2": "World"}, true},
		{"alternate answer", map[string]any{"1": "你好", "2": "World"}, true},
		{"case ignored", map[string]any{"1": "hello", "2": "world"}, true},
		{"full width ignored", map[string]any{"1": "Ｈｅｌｌｏ", "2": "Ｗｏｒｌｄ"}, true},
		{"second blank wrong", map[string]any{"1": "Hello", "2": "There"}, false},
		{"second blank missing", map[string]any{"1": "Hello"}, false},
		{"empty blank", map[string]any{"1": "  ", "2": "World"}, false},
	}
	for _, test := range cases {
		if got := gradeQuizModule(module, test.answer); got != test.want {
			t.Fatalf("%s = %v, want %v", test.name, got, test.want)
		}
	}
}

func TestGradeQuizFillBlanksCaseSensitive(t *testing.T) {
	module := map[string]any{
		"kind":       "fill",
		"ignoreCase": false,
		"blanks":     []any{map[string]any{"id": float64(1), "answers": []any{"Hello"}}},
	}
	if gradeQuizModule(module, map[string]any{"1": "hello"}) {
		t.Fatal("case difference was ignored")
	}
}

func TestPublicQuizModulesHideBlankAnswers(t *testing.T) {
	raw, _ := json.Marshal([]any{
		map[string]any{
			"kind":  "fill",
			"title": "{1}",
			"blanks": []any{
				map[string]any{"id": float64(1), "answers": []any{"Secret"}},
			},
		},
	})
	modules, err := publicQuizModules(raw)
	if err != nil {
		t.Fatal(err)
	}
	blank := modules[0]["blanks"].([]any)[0].(map[string]any)
	if _, ok := blank["answers"]; ok {
		t.Fatal("accepted answers leaked to the student")
	}
}

func TestValidateQuizFillBlanks(t *testing.T) {
	valid, _ := json.Marshal([]any{
		map[string]any{
			"kind":  "fill",
			"title": "1 + 1 = {1}, 2 + 2 = {2}",
			"blanks": []any{
				map[string]any{"id": float64(1), "answers": []any{"2"}},
				map[string]any{"id": float64(2), "answers": []any{"4"}},
			},
		},
	})
	if err := validateQuizModules(valid); err != nil {
		t.Fatalf("valid question rejected: %v", err)
	}
	missingAnswer, _ := json.Marshal([]any{
		map[string]any{
			"kind":  "fill",
			"title": "{1}",
			"blanks": []any{
				map[string]any{"id": float64(1), "answers": []any{" "}},
			},
		},
	})
	if err := validateQuizModules(missingAnswer); err == nil {
		t.Fatal("blank without an answer was accepted")
	}
}
