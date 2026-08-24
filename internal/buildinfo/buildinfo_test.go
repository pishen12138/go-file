package buildinfo

import "testing"

func TestValidateValues(t *testing.T) {
	revision := "0123456789abcdef0123456789abcdef01234567"
	for _, version := range []string{
		"v0.0.0",
		"v1.2.3",
		"v1.2.3-rc.1",
		"v1.2.3-rc.1+build.5",
	} {
		if err := ValidateValues(version, revision); err != nil {
			t.Errorf("ValidateValues(%q, valid revision) error = %v", version, err)
		}
	}

	for _, version := range []string{"", "1.2.3", "v1.2", "v01.2.3", "v1.2.3-rc.01", "v1.2.3 rc1"} {
		if err := ValidateValues(version, revision); err == nil {
			t.Errorf("ValidateValues(%q, valid revision) succeeded", version)
		}
	}

	for _, invalidRevision := range []string{"", "0123456", "0123456789ABCDEF0123456789ABCDEF01234567", revision + "0"} {
		if err := ValidateValues("v1.2.3", invalidRevision); err == nil {
			t.Errorf("ValidateValues(valid version, %q) succeeded", invalidRevision)
		}
	}
}

func TestStringFor(t *testing.T) {
	oldVersion, oldRevision := Version, Revision
	Version = "v1.2.3"
	Revision = "0123456789abcdef0123456789abcdef01234567"
	t.Cleanup(func() {
		Version, Revision = oldVersion, oldRevision
	})

	if got, want := String(), "go-file v1.2.3 (0123456789abcdef0123456789abcdef01234567)"; got != want {
		t.Fatalf("String() = %q, want %q", got, want)
	}
	if got, want := StringFor("backupartifact"), "backupartifact v1.2.3 (0123456789abcdef0123456789abcdef01234567)"; got != want {
		t.Fatalf("StringFor() = %q, want %q", got, want)
	}
}
