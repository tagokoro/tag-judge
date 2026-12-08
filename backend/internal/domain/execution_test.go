package domain

import "testing"

func TestExecutionLanguage(t *testing.T) {
	tests := []struct {
		language  ExecutionLanguage
		valid     bool
		extension string
	}{
		{ExecutionLanguagePython, true, ".py"},
		{ExecutionLanguageRust, true, ".rs"},
		{ExecutionLanguageCpp, true, ".cpp"},
		{"ruby", false, ".txt"},
		{"", false, ".txt"},
	}
	for _, tt := range tests {
		if got := tt.language.Valid(); got != tt.valid {
			t.Errorf("%q.Valid() = %v, want %v", tt.language, got, tt.valid)
		}
		if got := tt.language.SourceExtension(); got != tt.extension {
			t.Errorf("%q.SourceExtension() = %q, want %q", tt.language, got, tt.extension)
		}
	}
}
