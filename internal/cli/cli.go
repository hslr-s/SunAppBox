// Package cli implements POSIX short options, GNU long options and Git-style
// subcommands for SunAppBox.
package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

type Command int

const (
	Start Command = iota
	ConfigCheck
	ConfigReset
	AdminResetPassword
	Help
	Version
)

type Options struct {
	Command    Command
	Topic      string // help topic, e.g. "config check"
	ConfigDir  string // -c / --config-dir
	ConfigFile string // legacy -config / --config
}

// Parse interprets command-line arguments without reading configuration or
// touching the filesystem. Help and version short-circuit before validation.
func Parse(args []string) (Options, error) {
	var opts Options
	var words []string
	var help, version bool
	literal := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if literal || arg == "-" || !strings.HasPrefix(arg, "-") {
			words = append(words, arg)
			continue
		}
		if arg == "--" {
			literal = true
			continue
		}
		name, value, hasValue := strings.Cut(arg, "=")
		switch name {
		case "-h", "--help", "-help":
			help = true
		case "-V", "--version", "-version":
			version = true
		case "-c", "--config-dir":
			if !hasValue {
				if i+1 >= len(args) {
					return Options{}, fmt.Errorf("option %s requires a directory", name)
				}
				i++
				value = args[i]
			}
			if value == "" {
				return Options{}, fmt.Errorf("option %s requires a non-empty directory", name)
			}
			opts.ConfigDir = value
		case "-config", "--config":
			if !hasValue {
				if i+1 >= len(args) {
					return Options{}, fmt.Errorf("option %s requires a file", name)
				}
				i++
				value = args[i]
			}
			if value == "" {
				return Options{}, fmt.Errorf("option %s requires a non-empty file", name)
			}
			opts.ConfigFile = value
		default:
			return Options{}, fmt.Errorf("unknown option: %s", arg)
		}
	}
	if version {
		opts.Command = Version
		return opts, nil
	}
	if help {
		opts.Command = Help
		opts.Topic = strings.Join(words, " ")
		return opts, nil
	}
	switch strings.Join(words, " ") {
	case "", "start":
		opts.Command = Start
	case "config check":
		opts.Command = ConfigCheck
	case "config reset":
		opts.Command = ConfigReset
	case "admin reset-password":
		opts.Command = AdminResetPassword
	case "config", "admin":
		return Options{}, fmt.Errorf("command %q requires a subcommand", words[0])
	default:
		if len(words) > 0 {
			return Options{}, fmt.Errorf("unknown command: %s", strings.Join(words, " "))
		}
		return Options{}, errors.New("invalid arguments")
	}
	if opts.ConfigDir != "" && opts.ConfigFile != "" {
		return Options{}, errors.New("cannot specify both --config-dir and -config")
	}
	return opts, nil
}

// Usage prints general or subcommand-specific help including options and examples.
func Usage(w io.Writer, topic string) {
	common := "Options:\n" +
		"  -c, --config-dir <dir>   configuration directory (default ./conf; env APPBOX_CONFIG_DIR)\n" +
		"      -config <file>       legacy: explicit config.yaml path (env APPBOX_CONFIG)\n" +
		"  -V, --version            print version and exit\n" +
		"  -h, --help               show help and exit\n"
	switch topic {
	case "start":
		fmt.Fprint(w, "Usage: sun-appbox start [options]\n\n"+
			"Start the SunAppBox HTTP service (same as running sun-appbox without arguments).\n"+
			"Creates the configuration directory and default template on first start,\n"+
			"without overwriting an existing config.yaml.\n\n"+common+
			"\nExamples:\n"+
			"  sun-appbox start\n"+
			"  sun-appbox -c ./conf start\n"+
			"  sun-appbox start -config /opt/appbox/conf/config.yaml\n")
	case "config":
		fmt.Fprint(w, "Usage: sun-appbox config <check|reset> [options]\n\n"+
			"Manage the YAML configuration file.\n\n"+
			"Commands:\n"+
			"  check    validate the effective configuration (read-only)\n"+
			"  reset    back up and reset the configuration file to the default template\n\n"+
			"Run 'sun-appbox config <command> --help' for details.\n\n"+common+
			"\nExamples:\n"+
			"  sun-appbox config check\n"+
			"  sun-appbox -c ./conf config reset\n")
	case "config check":
		fmt.Fprint(w, "Usage: sun-appbox config check [options]\n\n"+
			"Read-only check of the selected config.yaml and all APPBOX_* environment\n"+
			"overrides. Validates addresses, paths and database type. Never creates files,\n"+
			"modifies data or starts the service, and never prints MySQL DSN.\n\n"+common+
			"\nExamples:\n"+
			"  sun-appbox config check\n"+
			"  sun-appbox --config-dir /opt/appbox/conf config check\n")
	case "config reset":
		fmt.Fprint(w, "Usage: sun-appbox config reset [options]\n\n"+
			"Reset the selected config.yaml to the current default template. An existing\n"+
			"file is backed up in the same directory with a timestamp before interactive\n"+
			"confirmation and atomic replacement. Database, apps and workspaces are untouched.\n\n"+common+
			"\nExamples:\n"+
			"  sun-appbox config reset\n"+
			"  sun-appbox -c ./conf config reset\n")
	case "admin":
		fmt.Fprint(w, "Usage: sun-appbox admin <reset-password> [options]\n\n"+
			"Administrative maintenance commands.\n\n"+
			"Commands:\n"+
			"  reset-password    reset the existing administrator password\n\n"+
			"Run 'sun-appbox admin reset-password --help' for details.\n\n"+common+
			"\nExamples:\n"+
			"  sun-appbox admin reset-password\n"+
			"  sun-appbox --config-dir /opt/appbox/conf admin reset-password\n")
	case "admin reset-password":
		fmt.Fprint(w, "Usage: sun-appbox admin reset-password [options]\n\n"+
			"Reset the existing administrator password in the configured SQLite/MySQL\n"+
			"database and revoke all login sessions in the same transaction. Stop the\n"+
			"running service first. Prompts for the new password and confirmation without\n"+
			"echo; never accepts a plaintext password on the command line.\n\n"+common+
			"\nExamples:\n"+
			"  sun-appbox admin reset-password\n"+
			"  sun-appbox --config-dir /opt/appbox/conf admin reset-password\n")
	default:
		fmt.Fprint(w, "SunAppBox - self-hosted web app desk\n\n"+
			"Usage:\n"+
			"  sun-appbox [options]                    start the service\n"+
			"  sun-appbox start [options]              explicit start\n"+
			"  sun-appbox config check [options]       validate effective configuration\n"+
			"  sun-appbox config reset [options]       back up and reset config.yaml\n"+
			"  sun-appbox admin reset-password [options]  reset administrator password\n"+
			"  sun-appbox -V | --version               print version and exit\n"+
			"  sun-appbox -h | --help                  show this help and exit\n\n"+
			common+
			"\nEnvironment:\n"+
			"  APPBOX_CONFIG_DIR        default configuration directory\n"+
			"  APPBOX_CONFIG            legacy explicit config.yaml path\n"+
			"  APPBOX_*                 configuration overrides (see docs)\n\n"+
			"Examples:\n"+
			"  sun-appbox\n"+
			"  sun-appbox -c ./conf\n"+
			"  sun-appbox --config-dir /opt/appbox/conf config check\n"+
			"  sun-appbox config reset\n"+
			"  sun-appbox admin reset-password\n")
	}
}
