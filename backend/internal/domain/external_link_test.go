package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeExternalUsername(t *testing.T) {
	valid := []struct {
		service ExternalService
		raw     string
		want    string
	}{
		{ExternalServiceAtCoder, "tourist", "tourist"},
		{ExternalServiceAtCoder, "  @user_01 ", "user_01"},
		{ExternalServiceAtCoder, strings.Repeat("a", 16), strings.Repeat("a", 16)},
		{ExternalServiceX, "@jack", "jack"},
		{ExternalServiceX, "a", "a"},
		{ExternalServiceGitHub, "octo-cat", "octo-cat"},
		{ExternalServiceGitHub, strings.Repeat("a", 39), strings.Repeat("a", 39)},
	}
	for _, test := range valid {
		got, err := NormalizeExternalUsername(test.service, test.raw)
		if err != nil || got == nil || *got != test.want {
			t.Fatalf("NormalizeExternalUsername(%s, %q) = %v, %v; want %q", test.service, test.raw, got, err, test.want)
		}
	}

	for _, raw := range []string{"", "   ", "@"} {
		got, err := NormalizeExternalUsername(ExternalServiceGitHub, raw)
		if err != nil || got != nil {
			t.Fatalf("NormalizeExternalUsername(%q) = %v, %v; want nil to remove the link", raw, got, err)
		}
	}

	invalid := []struct {
		service ExternalService
		raw     string
	}{
		{ExternalServiceAtCoder, "ab"},
		{ExternalServiceAtCoder, strings.Repeat("a", 17)},
		{ExternalServiceAtCoder, "user-name"},
		{ExternalServiceX, strings.Repeat("a", 16)},
		{ExternalServiceX, "a.b"},
		{ExternalServiceGitHub, "-octo"},
		{ExternalServiceGitHub, "octo-"},
		{ExternalServiceGitHub, "octo--cat"},
		{ExternalServiceGitHub, strings.Repeat("a", 40)},
		{ExternalServiceGitHub, "javascript:alert(1)"},
		{ExternalServiceGitHub, "https://github.com/octo"},
		{ExternalServiceGitHub, "@@octo"},
		{"topcoder", "tourist"},
	}
	for _, test := range invalid {
		if _, err := NormalizeExternalUsername(test.service, test.raw); !errors.Is(err, ErrInvalidExternalUsername) {
			t.Fatalf("NormalizeExternalUsername(%s, %q) err = %v, want invalid", test.service, test.raw, err)
		}
	}
}

func TestExternalLinkURL(t *testing.T) {
	for service, want := range map[ExternalService]string{
		ExternalServiceAtCoder: "https://atcoder.jp/users/tourist",
		ExternalServiceX:       "https://x.com/tourist",
		ExternalServiceGitHub:  "https://github.com/tourist",
	} {
		if got := ExternalLinkURL(service, "tourist"); got != want {
			t.Fatalf("ExternalLinkURL(%s) = %q, want %q", service, got, want)
		}
	}
}
