//go:build windows

package startup

func validateSQLiteAncestorPlatformSecurity(string) error { return nil }

func validateSQLitePlatformSecurity(string, bool) error { return nil }
