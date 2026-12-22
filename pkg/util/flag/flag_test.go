package flag

import (
	"os/exec"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQuoteValue(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		unix    string
		windows string
	}{
		{"word", "Dev", `Dev`, `Dev`},
		{"version", "0.0.3", `0.0.3`, `0.0.3`},
		{"tag", "Regions/us-east", `Regions/us-east`, `Regions/us-east`},
		{"space", "Soft Drinks", `'Soft Drinks'`, `"Soft Drinks"`},
		{"apostrophe", "Bob's Project", `'Bob'\''s Project'`, `"Bob's Project"`},
		{"curly apostrophe", "Bob’s Project", `'Bob’s Project'`, `"Bob’s Project"`},
		{"cmd operators", "R&D <x>|y^z", `'R&D <x>|y^z'`, `"R&D <x>|y^z"`},
		{"windows path", `C:\Program Files\App`, `'C:\Program Files\App'`, `"C:\Program Files\App"`},
		{"leading dash", "-a.b", `'-a.b'`, `"-a.b"`},
		{"leading equals", "=ls", `'=ls'`, `"=ls"`},
		{"tilde", "~/x", `'~/x'`, `"~/x"`},
		{"empty", "", `''`, `""`},
		{"dollar", "$HOME it's", `'$HOME it'\''s'`, `'$HOME it''s'`},
		{"backtick", "a`b", "'a`b'", "'a`b'"},
		{"double quote", `Say "hi"`, `'Say "hi"'`, `'Say "hi"'`},
		{"trailing backslash", `C:\My Apps\`, `'C:\My Apps\'`, `'C:\My Apps\'`},
		{"dollar and curly apostrophe", "$5 Bob’s", `'$5 Bob’s'`, `'$5 Bob’’s'`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.unix, quoteValue("linux", tt.value))
			assert.Equal(t, tt.windows, quoteValue("windows", tt.value))

			if runtime.GOOS != "windows" {
				out, err := exec.Command("sh", "-c", "printf %s "+quoteValue("linux", tt.value)).Output()
				require.NoError(t, err)
				assert.Equal(t, tt.value, string(out), "should survive a real shell")
			}
		})
	}
}

func TestGenerateAutomationCmd(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("quoted values are written differently on windows; see TestQuoteValue")
	}

	password := New[string]("password", true)
	password.Value = "hunter2"
	tags := New[[]string]("tenant-tag", false)
	tags.Value = []string{"Regions/us-east", "Regions/New Zealand"}
	empty := New[string]("channel", false)
	force := New[bool]("force", false)
	force.Value = true

	assert.Equal(t,
		`octopus x --space 'My Space' --password '***' --tenant-tag Regions/us-east --tenant-tag 'Regions/New Zealand' --force --no-prompt`,
		GenerateAutomationCmd("octopus x", "My Space", password, tags, empty, force))
}
