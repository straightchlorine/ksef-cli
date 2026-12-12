// ksef converts an Invoify export to FA(3) XML and sends FA(3) invoices to KSeF,
// the Polish national e-invoice system (API 2.0).
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"slices"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
)

// command is a subcommand of ksef: the name it is called by and the function that runs
// it with the arguments after the name.
type command struct {
	name string
	run  func(args []string) error
}

// commands are the subcommands main dispatches to, in the order of the usage text; help
// is handled apart, as it reads this list.
var commands = []command{
	{"init", cmdInit},
	{"selfcheck", cmdSelfcheck},
	{"config", cmdConfig},
	{"convert", cmdConvert},
	{"correct", cmdCorrect},
	{"send", cmdSend},
	{"status", cmdStatus},
	{"list", cmdList},
	{"pull", cmdPull},
	{"version", cmdVersion},
}

func main() { os.Exit(execute(os.Args[1:])) }

// execute runs the command args name and returns the exit code: 0 on success and for
// help, 1 on an error, 2 on a command line that cannot work. Without arguments it prints
// the global help, as ksef -h does.
func execute(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		printUsage(os.Stdout, usage)

		return 0
	}

	run := cmdHelp
	if args[0] != "help" {
		i := slices.IndexFunc(commands, func(c command) bool { return c.name == args[0] })
		if i < 0 {
			return fail(unknownCommand(args[0]))
		}

		run = commands[i].run
	}

	return fail(run(args[1:]))
}

// unknownCommand is the usage error for a subcommand that does not exist.
func unknownCommand(name string) error {
	return &usageError{fmt.Sprintf("unknown subcommand %q - run ksef -h for the list", name)}
}

// fail prints err on stderr unless it is nothing to report (help was asked for), and
// gives the exit code for it: 2 for a usage error, else 1.
func fail(err error) int {
	var usage *usageError

	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
		return 0
	case errors.As(err, &usage):
		fmt.Fprintln(os.Stderr, paint(os.Stderr, red, "Error:"), err)

		return 2
	default:
		fmt.Fprintln(os.Stderr, paint(os.Stderr, red, "Error:"), err)

		return 1
	}
}

// cmdVersion prints the version.
func cmdVersion(args []string) error {
	if err := parseNoArguments("version", args); err != nil {
		return err
	}

	fmt.Println(version)

	return nil
}

// cmdHelp prints the global help, or the help of the command it is given, as that
// command's -h prints it.
func cmdHelp(args []string) error {
	flags := commandFlags("help")
	if err := parseFlags(flags, args); err != nil {
		return err
	}

	switch {
	case flags.NArg() == 0:
		printUsage(os.Stdout, usage)

		return nil
	case flags.NArg() > 1:
		return usageErr("help", "help takes at most one command, got %q", flags.Args())
	case flags.Arg(0) == "help":
		printUsage(os.Stdout, helpText("help", nil))

		return nil
	}

	i := slices.IndexFunc(commands, func(c command) bool { return c.name == flags.Arg(0) })
	if i < 0 {
		return unknownCommand(flags.Arg(0))
	}

	// every command prints its help for -h before it does anything else
	return commands[i].run([]string{"-h"})
}

// idArg is an argument that stands for an id KSeF gave out.
type idArg struct {
	what   string
	shape  *regexp.Regexp
	form   string // an example id, with digits counting up
	madeBy string // what produces such an id
}

var (
	sessionArg = idArg{"session number", api.ReferencePattern, api.ReferenceForm,
		"ksef send prints it"}
	ksefNumberArg = idArg{"KSeF number", api.KsefNumberPattern, api.KsefNumberForm,
		"ksef list shows yours"}
)

// check refuses an argument that cannot be the id it stands for, before any
// request is made: typically a placeholder typed as it stands.
func (a idArg) check(got string) error {
	if a.shape.MatchString(got) {
		return nil
	}

	return fmt.Errorf("%q is not a %s, which has the form %s - %s", got, a.what, a.form, a.madeBy)
}

// timeNow is the clock of the commands, which also hand it to the API client.
// Tests replace it.
var timeNow = time.Now

// version is set at release with -ldflags "-X main.version=...".
var version = "dev"

// userAgent is what the tool calls itself in a request, to KSeF and to NBP.
func userAgent() string { return "ksef-cli/" + version }
