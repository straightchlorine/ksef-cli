package main

import (
	"flag"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
)

// commandHelp is what every help text of one command is built from: its synopsis lines
// and the lines that explain its arguments. The global help, the command's own -h and the
// usage errors all read this table, so they cannot drift apart.
type commandHelp struct {
	name     string
	synopsis []string // each line starts with "ksef"
	extra    []string
}

// helps is in the order of the global help, which is the order of the subcommand list.
var helps = []commandHelp{
	{
		name:     "init",
		synopsis: []string{"ksef init [" + strings.Join(api.EnvironmentNames(), "|") + "]"},
		extra:    []string{"The environment is " + api.EnvironmentChoices() + " (default " + defaultEnv + ")."},
	},
	{
		name:     "selfcheck",
		synopsis: []string{"ksef selfcheck"},
	},
	{
		name:     "config",
		synopsis: []string{"ksef config"},
	},
	{
		name:     "convert",
		synopsis: []string{"ksef convert [OPTIONS] INVOICE [OUT.xml]"},
		extra: []string{
			"INVOICE is an Invoify JSON or XML export. Options go before the files.",
			"Without OUT.xml the FA(3) XML goes to stdout.",
		},
	},
	{
		name:     "correct",
		synopsis: []string{"ksef correct [OPTIONS] ORIGINAL.xml KSEF_NUMBER OUT.xml"},
		extra: []string{
			"ORIGINAL.xml is the exempt invoice as it was sent, KSEF_NUMBER its number in",
			"KSeF (ksef list shows it). OUT.xml is the correcting invoice, to send with",
			"ksef send.",
		},
	},
	{
		name:     "send",
		synopsis: []string{"ksef send FILE.xml"},
		extra:    []string{"FILE.xml is an FA(3) invoice, as ksef convert writes it."},
	},
	{
		name:     "status",
		synopsis: []string{"ksef status SESSION [UPO_FILE]"},
		extra: []string{
			"SESSION is the number ksef send prints. UPO_FILE is where the receipt of an",
			"accepted invoice is saved.",
		},
	},
	{
		name:     "list",
		synopsis: []string{"ksef list [--received] [YEAR|YYYY-MM]"},
		extra:    []string{"The period defaults to this year."},
	},
	{
		name:     "pull",
		synopsis: []string{"ksef pull KSEF_NUMBER [OUT_FILE]"},
		extra: []string{
			"KSEF_NUMBER is one that ksef list shows. Without OUT_FILE the invoice goes to",
			"stdout.",
		},
	},
	{
		name:     "version",
		synopsis: []string{"ksef version"},
	},
	{
		name:     "help",
		synopsis: []string{"ksef help [CMD]"},
		extra:    []string{"CMD is a subcommand; without one, this is the help of all of them."},
	},
}

// subcommands is the list of the global help, under the synopsis block built from helps.
// The markers stand for the text built from the code.
const subcommands = `
Subcommands:
  init        Write a starter config, never overwriting an existing one.
              Environment defaults to test; nip is filled in from
              $KSEF_TOKEN when the token carries it.
  selfcheck   Checks the setup: AES/RSA crypto round-trip, KSeF's live
              published public key and, when a token is configured, a login.
  config      Print the settings ksef would use, one key=value per line on
              stdout and nothing else, for other programs to read: config
              (the file read, empty when there is none), env, nip, ksef_token
              (set or unset, never the token), cache_dir, convert_options.
  convert     Turn an Invoify JSON or XML export into an FA(3) XML, to stdout
              or OUT.xml. The invoice is VAT-exempt (art. 113) unless Invoify
              has a percentage tax of 23, 8 or 5: then its prices are net and
              VAT is added on top (PLN only). Read from the invoice:
              the seller's NIP (custom field NIP), the buyer's id (custom
              field NIP, VAT or NrID), the buyer's country and a SWIFT code
              (sender's custom field SWIFT). Item descriptions, payment terms,
              the order number and any other custom field are carried over. A
              non-PLN invoice gets NBP's rate from the last table before the
              earliest of the sale, invoice and paid dates. Options, all
              before the files:
@CONVERT_OPTIONS@
  correct     Write the correcting invoice (KOR) that turns an exempt invoice
              already in KSeF into an EU service: np II, the sum in P_13_9,
              reverse charge, P_19N, the buyer's EU VAT number. Items and
              amounts stay; the original shows as it was (StanPrzed) and the
              total, P_15, is 0. Reads no config and calls no server. Send
              OUT.xml with ksef send. Options:
@CORRECT_OPTIONS@
  send        Send a ready FA XML invoice and wait until KSeF accepts it.
              Saves the UPO receipt next to it as FILE.upo.xml and prints the
              KSeF number, the session and a public verification link. Exit 0
              with the UPO file present means sent and receipted; an invoice
              KSeF already holds gets its receipt saved the same way. Accepted
              without a receipt, rejected, or maybe sent: exit 1, and the
              error says what to check. An invoice dated after today is not
              sent; one dated earlier is sent with a warning (Offline mode).
  status      Show what became of an invoice when send ended before KSeF
              gave its verdict; send prints the SESSION to use. With UPO_FILE
              it saves the receipt of an accepted invoice.
  list        List the invoices KSeF holds with you as the seller, issued in
              a year or a month (default: this year), with the mode KSeF
              recorded: Offline when an invoice arrived after the day it is
              dated. --received lists the ones issued to you instead.
  pull        Fetch an invoice as KSeF stored it, to stdout or OUT_FILE,
              which it never overwrites. On a terminal the XML is cleaned of
              control characters; to a file or a pipe it is written as it is.
  version     Print version.
  help        Show this help, or the help of CMD (the same as CMD -h).

Config (key=value; $KSEF_CONFIG if set, else $XDG_CONFIG_HOME/ksef.conf,
default ~/.config/ksef.conf - same paths on every OS). A key not listed here,
a line that is not key=value and a quote never closed are errors; a file with
a token in it should be mode 600, ksef warns when it is accessible to others:
  env         @ENVS@ (default: test)
  nip         your NIP (tax id) - the context you log in as; when unset,
              send uses the invoice's seller NIP
  ksef_token  KSeF token; $KSEF_TOKEN overrides it - leave the config value
              blank and export the secret instead
  cache_dir   public-key cache (default: ~/.cache/ksef)
  convert_options
              options that convert always starts with
`

// usage is the global help: every synopsis from helps, then the subcommand list.
var usage = globalUsage()

func globalUsage() string {
	var lines []string
	for _, h := range helps {
		lines = append(lines, h.synopsis...)
	}

	var o convertFlags
	options := strings.Join(flagLines(convertFlagSet(&o), 14), "\n")

	var c correctFlags
	correctOptions := strings.Join(flagLines(correctFlagSet(&c), 14), "\n")

	list := strings.NewReplacer("@CONVERT_OPTIONS@", options, "@CORRECT_OPTIONS@", correctOptions,
		"@ENVS@", api.EnvironmentChoices())

	return synopsisBlock(append(lines, "ksef -h")) + list.Replace(subcommands)
}

// helpFor is the entry of helps for the command name.
func helpFor(name string) (commandHelp, bool) {
	i := slices.IndexFunc(helps, func(h commandHelp) bool { return h.name == name })
	if i < 0 {
		return commandHelp{}, false
	}

	return helps[i], true
}

// synopsisBlock is lines under a "Usage:" label, each line below the first lined up with
// the first.
func synopsisBlock(lines []string) string {
	return "Usage: " + strings.Join(lines, "\n       ") + "\n"
}

// usageHint is the synopsis of a command for the end of an error message.
func usageHint(name string) string {
	h, ok := helpFor(name)
	if !ok {
		return "usage: ksef " + name
	}

	return "usage: " + strings.Join(h.synopsis, "; ")
}

// usageErr is a usage error that says what was wrong, then shows the synopsis of the
// command. The program exits 2 on it.
func usageErr(name, format string, a ...any) error {
	return &usageError{fmt.Sprintf("%s (%s)", fmt.Sprintf(format, a...), usageHint(name))}
}

// helpWidth is the width a help text is wrapped to.
const helpWidth = 80

// helpText is what the command name prints for -h: its synopsis, the lines about its
// arguments, then the flags it registered on flags (nil when it has none).
func helpText(name string, flags *flag.FlagSet) string {
	h, ok := helpFor(name)
	if !ok {
		return "Usage: ksef " + name + "\n"
	}

	var b strings.Builder
	b.WriteString(synopsisBlock(h.synopsis))

	for _, l := range h.extra {
		b.WriteString(l + "\n")
	}

	if flags != nil {
		if lines := flagLines(flags, 0); len(lines) > 0 {
			b.WriteString("\nFlags:\n" + strings.Join(lines, "\n") + "\n")
		}
	}

	return b.String()
}

// aliasHelp is the help text of a one-letter flag that repeats a long one.
var aliasHelp = regexp.MustCompile(`^short for --([-a-z]+)$`)

// flagLines lists the flags of flags the way the program writes them in its synopsis:
// --name, or -c for one letter, an alias after the long name (--yes, -y), the value's
// placeholder from the backquotes of its help, then the help, wrapped under its own
// column. Each line is indented by indent spaces besides its own two.
func flagLines(flags *flag.FlagSet, indent int) []string {
	aliases := map[string][]string{}

	var shown []*flag.Flag
	flags.VisitAll(func(f *flag.Flag) {
		if m := aliasHelp.FindStringSubmatch(f.Usage); m != nil {
			aliases[m[1]] = append(aliases[m[1]], dashed(f.Name))
			return
		}

		shown = append(shown, f)
	})

	names := make([]string, len(shown))
	width := 0

	for i, f := range shown {
		placeholder, _ := flag.UnquoteUsage(f)
		names[i] = dashed(f.Name)

		if placeholder != "" {
			names[i] += " " + placeholder
		}
		for _, a := range aliases[f.Name] {
			names[i] += ", " + a
		}

		width = max(width, len(names[i]))
	}

	pad := strings.Repeat(" ", indent)

	var lines []string
	for i, f := range shown {
		_, help := flag.UnquoteUsage(f)
		wrapped := wrapWords(help, helpWidth-indent-4-width)

		lines = append(lines, fmt.Sprintf("%s  %-*s  %s", pad, width, names[i], wrapped[0]))
		for _, w := range wrapped[1:] {
			lines = append(lines, pad+strings.Repeat(" ", width+4)+w)
		}
	}

	return lines
}

// wrapWords breaks text into lines of at most width characters, at spaces. A word longer
// than width stays whole on a line of its own.
func wrapWords(text string, width int) []string {
	var lines []string
	line := ""

	for _, w := range strings.Fields(text) {
		if line != "" && len(line)+1+len(w) > width {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}

		line += w
	}

	return append(lines, line)
}
