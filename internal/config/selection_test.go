package config

import "testing"

func TestParseSelectionMode(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    SelectionMode
		wantErr bool
	}{
		{name: "full-auto", input: "full-auto", want: ModeFullAuto},
		{name: "trimmed-auto", input: "trimmed-auto", want: ModeTrimmedAuto},
		{name: "manual", input: "manual", want: ModeManual},
		{name: "empty", input: "", wantErr: true},
		{name: "unknown mode", input: "auto", wantErr: true},
		{name: "case sensitive", input: "Manual", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := ParseSelectionMode(test.input)
			if (err != nil) != test.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, test.wantErr)
			}
			if got != test.want {
				t.Fatalf("want %q, got %q", test.want, got)
			}
		})
	}
}

func TestSelectionModeSet(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    SelectionMode
		wantErr bool
	}{
		{name: "valid mode is set", input: "manual", want: ModeManual},
		{name: "invalid mode leaves value unchanged", input: "bogus", want: ModeFullAuto, wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mode := ModeFullAuto
			err := mode.Set(test.input)
			if (err != nil) != test.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, test.wantErr)
			}
			if mode != test.want {
				t.Fatalf("want %q, got %q", test.want, mode)
			}
		})
	}
}

func TestSelectionModeString(t *testing.T) {
	if got := ModeTrimmedAuto.String(); got != "trimmed-auto" {
		t.Fatalf("want %q, got %q", "trimmed-auto", got)
	}
}
