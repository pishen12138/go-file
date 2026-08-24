package buildinfo

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	Version  string
	Revision string
)

var (
	versionPattern  = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)
	revisionPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

func Validate() error {
	return ValidateValues(Version, Revision)
}

func ValidateValues(version, revision string) error {
	if !versionPattern.MatchString(version) {
		return errors.New("version must be a canonical v-prefixed semantic version")
	}
	withoutBuild, _, _ := strings.Cut(version, "+")
	if _, prerelease, present := strings.Cut(withoutBuild, "-"); present {
		for _, identifier := range strings.Split(prerelease, ".") {
			if len(identifier) > 1 && identifier[0] == '0' && onlyDigits(identifier) {
				return errors.New("numeric prerelease identifiers must not contain leading zeroes")
			}
		}
	}
	if !revisionPattern.MatchString(revision) {
		return errors.New("revision must be a full lowercase Git commit ID")
	}
	return nil
}

func onlyDigits(value string) bool {
	for _, current := range value {
		if current < '0' || current > '9' {
			return false
		}
	}
	return true
}

func String() string {
	return StringFor("go-file")
}

func StringFor(program string) string {
	return fmt.Sprintf("%s %s (%s)", program, Version, Revision)
}
