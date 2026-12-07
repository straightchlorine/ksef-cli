package main

import (
	"errors"
	"flag"
	"io"
	"os"
)

// commandFlags is an empty flag set for the command name, which must be in helps: -h
// prints that command's help from it.
func commandFlags(name string) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	quiet(flags)

	return flags
}

// quiet stops the flag package from printing: errors are printed once, by main, and -h
// gets the help of helpText instead of the package's own usage.
func quiet(flags *flag.FlagSet) {
	flags.SetOutput(io.Discard)
	flags.Usage = func() {}
}

// parseError is the error of a command whose flags did not parse. For -h and --help it
// prints the command's help on stdout and returns flag.ErrHelp, which is not a failure;
// for anything else it is a usage error that shows the synopsis.
func parseError(flags *flag.FlagSet, err error) error {
	if errors.Is(err, flag.ErrHelp) {
		printUsage(os.Stdout, helpText(flags.Name(), flags))

		return err
	}

	return usageErr(flags.Name(), "%v", err)
}

// parseOptions is flags.Parse that turns its errors into the command's: the options end
// at the first argument that is not one.
func parseOptions(flags *flag.FlagSet, args []string) error {
	quiet(flags)

	if err := flags.Parse(args); err != nil {
		return parseError(flags, err)
	}

	return nil
}

// parseFlags is flags.Parse that also takes flags after the arguments, as in
// "ksef list 2026 --received"; "--" ends the flags.
func parseFlags(flags *flag.FlagSet, args []string) error {
	quiet(flags)

	var positional []string
	for {
		if err := flags.Parse(args); err != nil {
			return parseError(flags, err)
		}

		// Parse swallows the "--" that ends the flags, so it shows only as the
		// last argument it consumed
		rest := flags.Args()
		if consumed := len(args) - len(rest); consumed > 0 && args[consumed-1] == "--" {
			positional = append(positional, rest...)
			break
		}

		args = rest
		if len(args) == 0 {
			break
		}

		positional, args = append(positional, args[0]), args[1:]
	}

	return flags.Parse(append([]string{"--"}, positional...))
}

// parseNoArguments parses the arguments of a command that takes no flags and no
// arguments, such as selfcheck: -h prints its help and anything else is a usage error.
func parseNoArguments(name string, args []string) error {
	flags := commandFlags(name)
	if err := parseFlags(flags, args); err != nil {
		return err
	}

	if flags.NArg() > 0 {
		return usageErr(name, "%s takes no arguments, got %q", name, flags.Args())
	}

	return nil
}
