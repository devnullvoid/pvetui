package components

import (
	"strings"
	"testing"
)

func TestHostnameValidation(t *testing.T) {
	tests := []struct {
		name     string
		hostname string
		expected bool
	}{
		// Valid hostnames
		{"simple lowercase", "test", true},
		{"with numbers", "test123", true},
		{"with hyphens", "test-vm", true},
		{"with multiple hyphens", "test-vm-01", true},
		{"single letter", "a", true},
		{"single digit", "1", true},
		{"mixed case", "TestVM", true},
		{"max length", "a" + strings.Repeat("b", 62), true}, // 63 characters
		{"fqdn", "runner01.example.com", true},
		{"fqdn over 63 characters", strings.Repeat("a", 40) + "." + strings.Repeat("b", 40), true},
		{"fqdn max length", strings.Repeat("a.", 126) + "a", true}, // 253 characters

		// Invalid hostnames
		{"fqdn too long", strings.Repeat("a.", 126) + "aa", false}, // 254 characters
		{"empty string", "", false},
		{"leading dot", ".example.com", false},
		{"trailing dot", "example.com.", false},
		{"empty label", "runner01..com", false},
		{"label ends with hyphen", "runner01-.example.com", false},
		{"starts with hyphen", "-test", false},
		{"ends with hyphen", "test-", false},
		{"starts and ends with hyphen", "-test-", false},
		{"contains underscore", "test_vm", false},
		{"contains space", "test vm", false},
		{"contains special chars", "test@vm", false},
		{"too long", "a" + strings.Repeat("b", 63), false}, // 64 characters
		{"only hyphens", "---", false},
		{"single hyphen", "-", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isValidDomainName(tt.hostname)
			if result != tt.expected {
				t.Errorf("isValidDomainName(%q) = %v, want %v", tt.hostname, result, tt.expected)
			}
		})
	}
}

func TestHostnameCharValidation(t *testing.T) {
	tests := []struct {
		name     string
		char     rune
		expected bool
	}{
		// Valid characters
		{"lowercase a", 'a', true},
		{"lowercase z", 'z', true},
		{"uppercase A", 'A', true},
		{"uppercase Z", 'Z', true},
		{"digit 0", '0', true},
		{"digit 9", '9', true},
		{"hyphen", '-', true},
		{"period", '.', true},

		// Invalid characters
		{"underscore", '_', false},
		{"space", ' ', false},
		{"at symbol", '@', false},
		{"exclamation", '!', false},
		{"hash", '#', false},
		{"dollar", '$', false},
		{"percent", '%', false},
		{"ampersand", '&', false},
		{"asterisk", '*', false},
		{"plus", '+', false},
		{"equals", '=', false},
		{"question", '?', false},
		{"pipe", '|', false},
		{"backslash", '\\', false},
		{"forward slash", '/', false},
		{"backtick", '`', false},
		{"tilde", '~', false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isValidHostnameChar(tt.char)
			if result != tt.expected {
				t.Errorf("isValidHostnameChar(%q) = %v, want %v", string(tt.char), result, tt.expected)
			}
		})
	}
}
