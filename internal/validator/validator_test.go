package validator

import "testing"

func TestPhoneRxAndNormalization(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  bool
	}{
		// 6+ accepted
		{name: "ethio telecom 09", input: "0911223344", want: true},
		{name: "safaricom 07", input: "0712345678", want: true},
		{name: "international +251 09", input: "+251911223344", want: true},
		{name: "international +251 07", input: "+251712345678", want: true},
		{name: "spaced 09", input: "0911 22 33 44", want: true},
		{name: "hyphenated +251", input: "+251-911-223-344", want: true},

		// 6+ refused
		{name: "single char", input: "x", want: false},
		{name: "missing leading zero", input: "911223344", want: false},
		{name: "too short", input: "091122334", want: false},
		{name: "too long", input: "09112233445", want: false},
		{name: "invalid prefix 08", input: "0811223344", want: false},
		{name: "letters in number", input: "091122334a", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			normalized := NormalizePhone(tc.input)
			got := Matches(normalized, PhoneRx)
			if got != tc.want {
				t.Fatalf("input=%q normalized=%q: got %v, want %v", tc.input, normalized, got, tc.want)
			}
		})
	}
}

func TestIn(t *testing.T) {
	areas := []string{"Bole", "Kazanchis", "Piassa", "Megenagna"}
	tests := []struct {
		value string
		want  bool
	}{
		{value: "Bole", want: true},
		{value: "Piassa", want: true},
		{value: "Ayat", want: false},
		{value: "", want: false},
		{value: "bole", want: false},
	}

	for _, tc := range tests {
		if got := In(tc.value, areas...); got != tc.want {
			t.Fatalf("In(%q): got %v, want %v", tc.value, got, tc.want)
		}
	}
}

func TestUnique(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		want   bool
	}{
		{name: "empty", values: nil, want: true},
		{name: "single", values: []string{"d1"}, want: true},
		{name: "distinct", values: []string{"d1", "d2", "d3"}, want: true},
		{name: "duplicate", values: []string{"d1", "d2", "d1"}, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Unique(tc.values); got != tc.want {
				t.Fatalf("Unique(%v): got %v, want %v", tc.values, got, tc.want)
			}
		})
	}
}
