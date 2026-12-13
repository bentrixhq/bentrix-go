package main

import "testing"

func TestPracticeBench(t *testing.T) {
	const uri = "bentrix://lab/sample/bench/first"
	state := func(labs ...any) map[string]any {
		return map[string]any{"laboratories": labs}
	}
	lab := func(benches ...any) map[string]any {
		return map[string]any{"benches": benches}
	}
	first := map[string]any{"uri": uri}
	second := map[string]any{"uri": "bentrix://lab/sample/bench/second"}
	for _, tc := range []struct {
		name  string
		state map[string]any
		want  string
		err   string
	}{
		{"empty workspace", state(), "", "the walk needs a laboratory containing the CI practice workbench"},
		{"empty first lab", state(lab(), lab(second)), "", "the first laboratory needs the CI practice workbench as its first workbench"},
		{"missing URI", state(lab(map[string]any{})), "", "the first workbench has no URI in the workspace state"},
		{"blank URI", state(lab(map[string]any{"uri": " "})), "", "the first workbench has no URI in the workspace state"},
		{"first bench wins", state(lab(first, second), lab(second)), uri, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := practiceBench(tc.state)
			var message string
			if err != nil {
				message = err.Error()
			}
			if got != tc.want || message != tc.err {
				t.Fatalf("got (%q, %q), want (%q, %q)", got, message, tc.want, tc.err)
			}
		})
	}
}
