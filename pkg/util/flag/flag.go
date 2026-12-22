package flag

import (
	"fmt"
	"regexp"
	"runtime"
	"strings"
)

type Flag[T any] struct {
	Name   string
	Value  T
	Secure bool
}

//
//type CreateFlags struct {
//	Name         *Flag[string]
//	Description  *Flag[string]
//	AccessKey    *Flag[string]
//	SecretKey    *Flag[string]
//	Environments *Flag[[]string]
//}
//
//type CreateOptions struct {
//	CreateFlags
//	Writer   io.Writer
//	Octopus  *client.Client
//	Ask      question.Asker
//	Spinner  factory.Spinner
//	Space    string
//	Host     string
//	NoPrompt bool
//	CmdPath  string
//}

type Generatable interface {
	GetName() string
	GetValue() any
	IsSecure() bool
}

func (f *Flag[T]) GetName() string {
	return f.Name
}

func (f *Flag[T]) GetValue() any {
	return f.Value
}

func (f *Flag[T]) IsSecure() bool {
	return f.Secure
}

func New[T any](name string, secure bool) *Flag[T] {
	return &Flag[T]{
		Name:   name,
		Secure: secure,
	}
}

var (
	safeUnquotedInEveryShell      = regexp.MustCompile(`^[A-Za-z0-9_./:][A-Za-z0-9_./:-]*$`)
	unsafeInWindowsDoubleQuotes   = regexp.MustCompile("[\"$`“”„\r\n]|\\\\$")
	powerShellSingleQuoteEscaping = strings.NewReplacer("'", "''", "‘", "‘‘", "’", "’’", "‚", "‚‚", "‛", "‛‛")
)

func quoteValue(goos string, value string) string {
	switch {
	case safeUnquotedInEveryShell.MatchString(value):
		return value
	case goos != "windows":
		return quoteForUnixShells(value)
	case unsafeInWindowsDoubleQuotes.MatchString(value):
		return quoteForPowerShellOnly(value)
	default:
		return quoteForCmdAndPowerShell(value)
	}
}

func quoteForUnixShells(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func quoteForCmdAndPowerShell(value string) string {
	return `"` + value + `"`
}

func quoteForPowerShellOnly(value string) string {
	return "'" + powerShellSingleQuoteEscaping.Replace(value) + "'"
}

// GenerateAutomationCmd generates the command that can be used to achive
// the same results with the CLI in automation mode.
func GenerateAutomationCmd(cmdPath string, space string, flags ...Generatable) string {
	autoCmd := cmdPath
	if space != "" {
		autoCmd += fmt.Sprintf(" --space %s", quoteValue(runtime.GOOS, space))
	}
	for _, flag := range flags {
		switch value := flag.GetValue().(type) {
		case string:
			if value != "" {
				if flag.IsSecure() {
					autoCmd += fmt.Sprintf(" --%s %s", flag.GetName(), quoteValue(runtime.GOOS, "***"))
					continue
				}
				autoCmd += fmt.Sprintf(" --%s %s", flag.GetName(), quoteValue(runtime.GOOS, value))
			}
		case []string:
			for _, val := range value {
				if flag.IsSecure() {
					autoCmd += fmt.Sprintf(" --%s %s", flag.GetName(), quoteValue(runtime.GOOS, "***"))
					continue
				}
				autoCmd += fmt.Sprintf(" --%s %s", flag.GetName(), quoteValue(runtime.GOOS, val))
			}
		case bool:
			if value {
				autoCmd += fmt.Sprintf(" --%s", flag.GetName())
			}
		case int:
			if value != 0 {
				autoCmd += fmt.Sprintf(" --%s %d", flag.GetName(), value)
			}
		default:
			err := fmt.Errorf("can not generate automation cmd for unsupported flag type: %T", flag)
			panic(err)
		}
	}
	autoCmd += " --no-prompt"
	return autoCmd
}
