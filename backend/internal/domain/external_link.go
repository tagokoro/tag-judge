package domain

import (
	"errors"
	"regexp"
	"strings"
)

// ExternalService is a site a profile links to. Profiles store the user's
// name there, never a URL: ExternalLinkURL builds the URL from the name.
type ExternalService string

const (
	ExternalServiceAtCoder ExternalService = "atcoder"
	ExternalServiceX       ExternalService = "x"
	ExternalServiceGitHub  ExternalService = "github"
)

// ExternalServices is the order profiles show their links in.
var ExternalServices = []ExternalService{ExternalServiceAtCoder, ExternalServiceX, ExternalServiceGitHub}

var ErrInvalidExternalUsername = errors.New("invalid external username")

// Each service's own username rules. The DB checks mirror them.
var externalUsernamePatterns = map[ExternalService]*regexp.Regexp{
	ExternalServiceAtCoder: regexp.MustCompile(`^[A-Za-z0-9_]{3,16}$`),
	ExternalServiceX:       regexp.MustCompile(`^[A-Za-z0-9_]{1,15}$`),
	ExternalServiceGitHub:  regexp.MustCompile(`^[A-Za-z0-9](?:-?[A-Za-z0-9]){0,38}$`),
}

var externalURLPrefixes = map[ExternalService]string{
	ExternalServiceAtCoder: "https://atcoder.jp/users/",
	ExternalServiceX:       "https://x.com/",
	ExternalServiceGitHub:  "https://github.com/",
}

// ExternalLinks are a profile's usernames on other services; nil is unset.
type ExternalLinks struct {
	AtCoder *string
	X       *string
	GitHub  *string
}

// Username returns the profile's name on service, or nil.
func (l ExternalLinks) Username(service ExternalService) *string {
	switch service {
	case ExternalServiceAtCoder:
		return l.AtCoder
	case ExternalServiceX:
		return l.X
	case ExternalServiceGitHub:
		return l.GitHub
	}
	return nil
}

// NormalizeExternalUsername cleans what a user typed: surrounding spaces and
// one leading "@" go, and an empty result means "remove the link" (nil). What
// is left must follow the service's username rules.
func NormalizeExternalUsername(service ExternalService, raw string) (*string, error) {
	username := strings.TrimPrefix(strings.TrimSpace(raw), "@")
	if username == "" {
		return nil, nil
	}
	pattern, ok := externalUsernamePatterns[service]
	if !ok || !pattern.MatchString(username) {
		return nil, ErrInvalidExternalUsername
	}
	return &username, nil
}

// ExternalLinkURL is the profile page of username on service. Usernames are
// validated to letters, digits, "_" and "-", so they need no escaping.
func ExternalLinkURL(service ExternalService, username string) string {
	return externalURLPrefixes[service] + username
}
