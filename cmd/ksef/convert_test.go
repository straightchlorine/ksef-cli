package main

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
)

func TestConvertLayersFileAndLineOptions(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.json"), filepath.Join(dir, "out.xml")
	conf := filepath.Join(dir, "ksef.conf")
	writeFile(t, in, invoifyJSON(nil))
	options := `convert_options=--unit "" --place "Nowy Sącz" --paid-date 2026-03-01`
	writeFile(t, conf, []byte(options+"\n"))
	t.Setenv("KSEF_CONFIG", conf)

	if err := cmdConvert([]string{"--paid-date", "2026-03-05", in, out}); err != nil {
		t.Fatal(err)
	}

	got, _ := os.ReadFile(out)
	for _, want := range []string{"<P_1M>Nowy Sącz</P_1M>", "<DataZaplaty>2026-03-05<"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("missing %s", want)
		}
	}

	if strings.Contains(string(got), "P_8A") {
		t.Error(`--unit "" should leave the unit out`)
	}

	if err := cmdConvert([]string{in, in}); err == nil {
		t.Error("writing the result over the input should be refused")
	}
}

func TestConvertSend(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	c.NIP, srv.NIP = sampleSellerNIP, sampleSellerNIP
	useFake(t, c)
	srv.Invoice = "" // whatever convert wrote
	dir := t.TempDir()
	in := filepath.Join(dir, "faktura.json")
	out, upo := filepath.Join(dir, "faktura.xml"), filepath.Join(dir, "faktura.upo.xml")
	writeFile(t, in, invoifyJSON(nil))
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }

	withStdin(t, "")
	if err := cmdConvert([]string{"--send", in}); err == nil || exists(upo) {
		t.Errorf("no answer: err %v, sent %v", err, exists(upo))
	}

	declines := []string{"n\n", "\n", "maybe\n"}
	for _, answer := range declines {
		withStdin(t, answer)
		if err := cmdConvert([]string{"--send", in}); err != nil || !exists(out) || exists(upo) {
			t.Errorf("answer %q: err %v, written %v, sent %v", answer, err, exists(out), exists(upo))
		}
	}

	withStdin(t, "Y\n")
	if err := cmdConvert([]string{"--send", in}); err != nil || !exists(upo) {
		t.Fatalf("answer Y: err %v, sent %v", err, exists(upo))
	}

	// the sent file must stay as KSeF has it: no second convert over it
	before, _ := os.ReadFile(out)
	again := [][]string{{"--send", in}, {in, out}}
	for _, args := range again {
		withStdin(t, "y\n")
		if err := cmdConvert(args); err == nil || !strings.Contains(err.Error(), "already sent") {
			t.Errorf("%v over a sent invoice: %v", args, err)
		}
	}

	if after, _ := os.ReadFile(out); string(after) != string(before) {
		t.Error("the sent invoice file was changed")
	}
}

// A seller that is not the configured NIP is refused before the question, not after a yes.
func TestConvertSendRefusesAForeignSellerBeforeAsking(t *testing.T) {
	c, _ := fakeKSeF(t, 200, 200) // logs in as 1234567890, not as the draft's seller
	useFake(t, c)

	dir := t.TempDir()
	in := filepath.Join(dir, "faktura.json")
	writeFile(t, in, invoifyJSON(nil))
	withStdin(t, "y\n")

	var err error
	stderr := capturing(t, &os.Stderr, func() {
		capturing(t, &os.Stdout, func() { err = cmdConvert([]string{"--send", in}) })
	})

	if err == nil || !strings.Contains(err.Error(), "seller NIP") {
		t.Errorf("err %v, want the seller NIP refused", err)
	}
	if strings.Contains(stderr, "[y/N]") {
		t.Errorf("the question was asked:\n%s", stderr)
	}
}

// fakeNBP answers NBP's rate lookups with one table and says what the last one
// asked.
func fakeNBP(t *testing.T) *string {
	t.Helper()

	asked := new(string)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*asked = r.URL.Path

		// a table of 27 February, or of the last day asked for when that is earlier
		date := "2026-02-27"
		if parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/"); len(parts) == 3 && parts[2] < date {
			date = parts[2]
		}

		_, _ = w.Write([]byte(`{"rates":[{"no":"2/A","effectiveDate":"` + date + `","mid":4.3955}]}`))
	}))
	t.Cleanup(srv.Close)

	old := nbpBaseURL
	nbpBaseURL = srv.URL
	t.Cleanup(func() { nbpBaseURL = old })

	return asked
}

// confFile points the program at a config file holding convert_options.
func confFile(t *testing.T, options string) {
	t.Helper()

	conf := filepath.Join(t.TempDir(), "ksef.conf")
	writeFile(t, conf, []byte("convert_options="+options+"\n"))

	t.Setenv("KSEF_CONFIG", conf)
}

// The output path may name the input by another route. Converting over it would
// replace the draft with XML.
func TestConvertOverTheInput(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.json")
	writeFile(t, in, invoifyJSON(nil))

	link := filepath.Join(dir, "link.xml")
	if err := os.Symlink(in, link); err != nil {
		t.Skip("no symlinks here:", err)
	}

	hard := filepath.Join(dir, "hard.xml")
	if err := os.Link(in, hard); err != nil {
		t.Fatal(err)
	}

	want, _ := os.ReadFile(in)
	cases := map[string]string{
		"dot in the path": dir + "/./in.json",
		"symlink":         link,
		"hard link":       hard,
		"parent and back": dir + "/../" + filepath.Base(dir) + "/in.json",
	}

	for name, out := range cases {
		err := cmdConvert([]string{in, out})
		if err == nil || !strings.Contains(err.Error(), "same file") {
			t.Errorf("%s: err %v", name, err)
		}

		if got, _ := os.ReadFile(in); !bytes.Equal(got, want) {
			t.Fatalf("%s: the input was overwritten", name)
		}
	}

	// a source that is already .xml has no other default name
	xmlIn := filepath.Join(dir, "export.xml")
	writeFile(t, xmlIn, []byte("<root/>"))
	err := cmdConvert([]string{"--send", xmlIn})
	if err == nil || !strings.Contains(err.Error(), "same file") {
		t.Errorf("--send on an .xml source: %v", err)
	}
}

func TestConvertSendDate(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	c.NIP, srv.NIP = sampleSellerNIP, sampleSellerNIP
	useFake(t, c)
	srv.Invoice = ""

	dir := t.TempDir()
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }

	future := filepath.Join(dir, "future.json")
	writeFile(t, future, invoifyJSON(func(s string) string {
		return strings.Replace(s, "2026-02-28T23:00:00.000Z", "2049-06-01T12:00:00.000Z", 1)
	}))

	withStdin(t, "y\n")
	err := cmdConvert([]string{"--send", future})
	if err == nil || !strings.Contains(err.Error(), "after today") ||
		exists(filepath.Join(dir, "future.xml")) || exists(filepath.Join(dir, "future.upo.xml")) {
		t.Errorf("a later date: err %v", err)
	}

	if err := cmdConvert([]string{future, filepath.Join(dir, "future.xml")}); err != nil {
		t.Errorf("a later date without --send: %v", err)
	}

	past := filepath.Join(dir, "past.json")
	writeFile(t, past, invoifyJSON(nil))

	var out string
	withStdin(t, "n\n")
	out = capturing(t, &os.Stdout, func() {
		// one stream for both, to see the order
		stderr := os.Stderr
		os.Stderr = os.Stdout
		defer func() { os.Stderr = stderr }()

		err = cmdConvert([]string{"--send", past})
	})

	warned := strings.Index(out, "[ WARN ] the invoice is dated 2026-03-01")
	asked := strings.Index(out, "Send it to KSeF")
	if err != nil || warned < 0 || asked < warned {
		t.Errorf("err %v, warning at %d, question at %d:\n%s", err, warned, asked, out)
	}
}

func TestConvertRateOptions(t *testing.T) {
	asked := fakeNBP(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "in.json")
	writeFile(t, in, euroJSON(false))

	cases := map[string]struct {
		options string
		args    []string
		want    string // in the file, empty for an error
		lookup  bool
	}{
		"rate in the file, date on the line": {
			"--rate 4.2", []string{"--rate-date", "2026-02-27"}, "<KursWaluty>4.3955<", true},
		"date in the file, rate on the line": {
			"--rate-date 2026-02-27", []string{"--rate", "4.5"}, "<KursWaluty>4.5<", false},
		"the same one, other value": {"--rate 4.2", []string{"--rate", "4.5"}, "<KursWaluty>4.5<", false},
		"only the file":             {"--rate 4.2", nil, "<KursWaluty>4.2<", false},
		"both in the file":          {"--rate 4.2 --rate-date 2026-02-27", nil, "", false},
		"both on the line": {
			"", []string{"--rate", "4.2", "--rate-date", "2026-02-27"}, "", false},
		"both on the line over both": {
			"--rate 4.2 --rate-date 2026-02-27", []string{"--rate", "4.2", "--rate-date", "2026-02-27"},
			"", false},
		"a stray word in the file": {"4.2", nil, "", false},
	}

	for name, tc := range cases {
		confFile(t, tc.options)

		*asked = ""
		out := filepath.Join(dir, "out.xml")
		_ = os.Remove(out)

		err := cmdConvert(append(tc.args, in, out))
		got, _ := os.ReadFile(out)

		switch {
		case tc.want == "" && err == nil:
			t.Errorf("%s: should be refused", name)
		case tc.want != "" && (err != nil || !strings.Contains(string(got), tc.want)):
			t.Errorf("%s: err %v, wanted %s in\n%s", name, err, tc.want, got)
		case (*asked != "") != tc.lookup && tc.want != "":
			t.Errorf("%s: NBP asked %q, want a lookup: %v", name, *asked, tc.lookup)
		}
	}
}

func TestConvertRateDayWarning(t *testing.T) {
	fakeNBP(t)
	dir := t.TempDir()
	eur, pln := filepath.Join(dir, "eur.json"), filepath.Join(dir, "pln.json")
	writeFile(t, eur, euroJSON(false))
	writeFile(t, pln, invoifyJSON(nil))

	cases := map[string]struct {
		args []string
		warn bool
	}{
		"euros, nothing chosen": {[]string{eur}, true},
		"euros, sale date":      {[]string{"--sale-date", "2026-02-27", eur}, false},
		"euros, rate":           {[]string{"--rate", "4.2", eur}, false},
		"euros, rate date":      {[]string{"--rate-date", "2026-02-27", eur}, false},
		"zloty":                 {[]string{pln}, false},
	}

	for name, tc := range cases {
		confFile(t, "")

		var err error
		stderr := capturing(t, &os.Stderr, func() {
			capturing(t, &os.Stdout, func() { err = cmdConvert(tc.args) })
		})
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}

		if got := strings.Contains(stderr, "[ WARN ] no --sale-date: the rate is NBP's table up to 2026-02-27, "+
			"the working day before the invoice date"); got != tc.warn {
			t.Errorf("%s: stderr %q", name, stderr)
		}
	}
}

func TestCmdConvertEUService(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.json"), filepath.Join(dir, "out.xml")
	writeFile(t, in, euroJSON(true))
	confFile(t, "--eu-service --rate 4.2 --sale-date 2026-02-27")

	var err error
	stdout := capturing(t, &os.Stdout, func() { err = cmdConvert([]string{in, out}) })
	if err != nil {
		t.Fatal(err)
	}

	want := "  VAT:     np II, outside Polish VAT (art. 100 ust. 1 pkt 4), reverse charge\n"
	if !strings.Contains(stdout, want) {
		t.Errorf("summary lacks the VAT line:\n%s", stdout)
	}

	got, _ := os.ReadFile(out)
	if !strings.Contains(string(got), "<P_13_9>250.00</P_13_9>") {
		t.Errorf("convert_options did not reach the invoice:\n%s", got)
	}

	confFile(t, "--rate 4.2 --sale-date 2026-02-27")
	_ = os.Remove(out)

	stdout = capturing(t, &os.Stdout, func() { err = cmdConvert([]string{in, out}) })
	if err != nil || strings.Contains(stdout, "VAT:     np II") {
		t.Errorf("err %v, summary:\n%s", err, stdout)
	}
}

// clockAt makes the commands see at as the current time until the test ends.
func clockAt(t *testing.T, at time.Time) {
	t.Helper()

	timeNow = func() time.Time { return at }
	t.Cleanup(func() { timeNow = time.Now })
}

func TestConvertPaidOptions(t *testing.T) {
	clockAt(t, testNow) // 2 March in Poland
	dir := t.TempDir()
	in := filepath.Join(dir, "in.json")
	writeFile(t, in, invoifyJSON(nil))

	cases := map[string]struct {
		options string
		args    []string
		want    string
	}{
		"date in the file, --paid on the line": {
			"--paid-date 2026-02-27", []string{"--paid"}, "<DataZaplaty>2026-03-02<"},
		"--paid in the file, date on the line": {
			"--paid", []string{"--paid-date", "2026-02-27"}, "<DataZaplaty>2026-02-27<"},
		"only the date in the file": {"--paid-date 2026-02-27", nil, "<DataZaplaty>2026-02-27<"},
		"only --paid in the file":   {"--paid", nil, "<DataZaplaty>2026-03-02<"},
		"both in the file":          {"--paid --paid-date 2026-02-27", nil, "<DataZaplaty>2026-02-27<"},
	}

	for name, tc := range cases {
		confFile(t, tc.options)

		out := filepath.Join(dir, "out.xml")
		_ = os.Remove(out)

		err := cmdConvert(append(tc.args, in, out))
		got, _ := os.ReadFile(out)
		if err != nil || !strings.Contains(string(got), tc.want) {
			t.Errorf("%s: err %v, wanted %s in\n%s", name, err, tc.want, got)
		}
	}
}

// Every run renders the time it ran at, so a rewrite would change the bytes that
// KSeF may already hold.
func TestConvertKeepsPreparedFile(t *testing.T) {
	confFile(t, "")
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.json"), filepath.Join(dir, "out.xml")
	writeFile(t, in, invoifyJSON(nil))

	run := func(at time.Time) string {
		clockAt(t, at)

		var err error
		stdout := capturing(t, &os.Stdout, func() { err = cmdConvert([]string{in, out}) })
		if err != nil {
			t.Fatal(err)
		}

		return stdout
	}

	run(testNow)
	first, _ := os.ReadFile(out)

	stdout := run(testNow.Add(3 * time.Hour))
	if again, _ := os.ReadFile(out); !bytes.Equal(again, first) {
		t.Errorf("the prepared file was rewritten:\n%s\n%s", first, again)
	}
	if !strings.Contains(stdout, "[ INFO ] "+out+" is kept") || strings.Contains(stdout, "wrote") ||
		!strings.Contains(stdout, "invoice: FV/1") {
		t.Errorf("stdout %q", stdout)
	}

	// another amount is another invoice
	writeFile(t, in, invoifyJSON(func(s string) string {
		s = strings.Replace(s, `"100.50"`, `"101.00"`, 1)
		return strings.Replace(s, `"totalAmount": 250`, `"totalAmount": 251`, 1)
	}))

	withStdin(t, "y\n")

	stdout = run(testNow.Add(6 * time.Hour))
	if changed, _ := os.ReadFile(out); !strings.Contains(string(changed), "<P_15>251.00</P_15>") ||
		!strings.Contains(stdout, "wrote "+out) {
		t.Errorf("a changed draft should replace the file: %q\n%s", stdout, changed)
	}
}

func TestConvertSendAgainAfterUncertainSend(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	c.NIP, srv.NIP = sampleSellerNIP, sampleSellerNIP
	useFake(t, c)
	srv.Invoice = "" // whatever convert wrote
	dir := t.TempDir()
	in, out := filepath.Join(dir, "faktura.json"), filepath.Join(dir, "faktura.xml")
	writeFile(t, in, invoifyJSON(nil))

	// accepted, but the receipt cannot be fetched
	srv.UPOFails = true
	clockAt(t, testNow)

	var err error
	withStdin(t, "y\n")
	capturing(t, &os.Stdout, func() { err = cmdConvert([]string{"--send", in}) })
	if err == nil || !strings.Contains(err.Error(), "receipt is missing") {
		t.Fatalf("the first run should end uncertain, got %v", err)
	}

	sent, _ := os.ReadFile(out)

	// KSeF now holds the invoice, and answers a second send with "duplicate"
	srv.UPOFails = false
	clockAt(t, testNow.Add(2*time.Hour))

	withStdin(t, "y\n")
	capturing(t, &os.Stdout, func() { err = cmdConvert([]string{"--send", in}) })
	if err != nil {
		t.Fatalf("the second run: %v", err)
	}

	if again, _ := os.ReadFile(out); !bytes.Equal(again, sent) {
		t.Error("the file that was sent was rewritten")
	}

	upo, _ := os.ReadFile(upoPathOf(out))
	if !strings.Contains(string(upo), api.SHA256B64(sent)) {
		t.Errorf("the receipt of the sent file was not saved: %q", upo)
	}
}

// The command, not the lookup, says which table a rate came from, and only for
// a rate it looked up.
func TestConvertPrintsTheRateTable(t *testing.T) {
	fakeNBP(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "in.json")
	writeFile(t, in, euroJSON(false))

	const line = "[ INFO ] NBP EUR rate 4.3955 (table 2/A, 2026-02-27)\n"

	cases := map[string]struct {
		args []string
		want int
	}{
		"looked up":  {[]string{in}, 1},
		"rate typed": {[]string{"--rate", "4.2", in}, 0},
	}

	for name, tc := range cases {
		confFile(t, "")

		var err error
		stderr := capturing(t, &os.Stderr, func() {
			capturing(t, &os.Stdout, func() { err = cmdConvert(tc.args) })
		})

		if err != nil || strings.Count(stderr, line) != tc.want {
			t.Errorf("%s: err %v, want the line %d times in %q", name, err, tc.want, stderr)
		}
	}
}

// writeFile writes a file the test needs, and fails the test when it cannot.
func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()

	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// listing returns the names in dir, to see that a command left nothing else.
func listing(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}

	return names
}

// An OUT.xml that differs may hold the bytes KSeF holds after an uncertain
// send, so only a yes replaces it.
func TestConvertReplacesADifferingFileOnlyOnYes(t *testing.T) {
	confFile(t, "")

	cases := map[string]struct {
		args      []string
		typed     string
		replaced  bool
		wantError string
		usage     bool
	}{
		"yes at the question":   {nil, "y\n", true, "", false},
		"--yes":                 {[]string{"--yes"}, "", true, "", false},
		"-y":                    {[]string{"-y"}, "", true, "", false},
		"no at the question":    {nil, "n\n", false, "left as it was; nothing converted or sent", false},
		"an empty answer":       {nil, "\n", false, "left as it was; nothing converted or sent", false},
		"no terminal to ask on": {nil, "", false, "no terminal to ask on - run convert on a terminal or pass --yes", true},
	}

	for name, tc := range cases {
		dir := t.TempDir()
		in, out := filepath.Join(dir, "in.json"), filepath.Join(dir, "out.xml")
		writeFile(t, in, invoifyJSON(nil))
		writeFile(t, out, []byte("<Faktura>KSeF holds this</Faktura>"))

		if err := os.Chmod(out, 0o640); err != nil {
			t.Fatal(err)
		}

		withStdin(t, tc.typed)

		var err error
		stderr := capturing(t, &os.Stderr, func() {
			capturing(t, &os.Stdout, func() { err = cmdConvert(append(tc.args, in, out)) })
		})

		got, _ := os.ReadFile(out)
		if replaced := !strings.Contains(string(got), "KSeF holds this"); replaced != tc.replaced {
			t.Errorf("%s: replaced %v, want %v; file %q", name, replaced, tc.replaced, got)
		}

		var usage *usageError
		switch {
		case tc.wantError == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError)):
			t.Errorf("%s: err %v, want %q", name, err, tc.wantError)
		case errors.As(err, &usage) != tc.usage:
			t.Errorf("%s: usage error %v, want %v (%v)", name, !tc.usage, tc.usage, err)
		}

		if tc.typed != "" && !strings.Contains(stderr, out+" exists and differs from this conversion; "+
			"if it was sent, keep it (ksef status). Replace it? [y/N] ") {
			t.Errorf("%s: the question was not asked:\n%s", name, stderr)
		}

		if st, _ := os.Stat(out); st.Mode().Perm() != 0o640 {
			t.Errorf("%s: mode %v, want 640", name, st.Mode().Perm())
		}

		if names := listing(t, dir); len(names) != 2 {
			t.Errorf("%s: the directory holds %v", name, names)
		}
	}
}

// A no to the replacement must not read as a declined send: ryczalt takes
// exit 0 without a receipt for that, and the XML it then removes is the one
// that was never replaced.
func TestConvertNoToReplacementSendsNothing(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	c.NIP, srv.NIP = sampleSellerNIP, sampleSellerNIP
	useFake(t, c)
	srv.Invoice = ""
	confFile(t, "")

	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.json"), filepath.Join(dir, "in.xml")
	writeFile(t, in, invoifyJSON(nil))
	writeFile(t, out, []byte("<Faktura>old</Faktura>"))

	withStdin(t, "n\n")

	var err error
	stderr := capturing(t, &os.Stderr, func() {
		capturing(t, &os.Stdout, func() { err = cmdConvert([]string{"--send", in}) })
	})

	if err == nil || strings.Contains(stderr, "Send it to KSeF") {
		t.Errorf("err %v, stderr:\n%s", err, stderr)
	}

	if _, sent := receiptOf(out); sent {
		t.Error("a receipt was written")
	}
}

func TestConvertWritesANewFileWithoutAsking(t *testing.T) {
	confFile(t, "")

	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.json"), filepath.Join(dir, "out.xml")
	writeFile(t, in, invoifyJSON(nil))
	withStdin(t, "")

	var err error
	stderr := capturing(t, &os.Stderr, func() {
		capturing(t, &os.Stdout, func() { err = cmdConvert([]string{in, out}) })
	})
	if err != nil || strings.Contains(stderr, "[y/N]") {
		t.Fatalf("err %v, stderr:\n%s", err, stderr)
	}

	st, statErr := os.Stat(out)
	if statErr != nil || st.Mode().Perm()&0o600 != 0o600 || st.Mode().Perm()&^0o644 != 0 {
		t.Errorf("stat %v, %v", st, statErr)
	}

	if names := listing(t, dir); len(names) != 2 {
		t.Errorf("the directory holds %v", names)
	}
}

func TestConvertRefusesAnOutputWithAReceipt(t *testing.T) {
	confFile(t, "")

	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.json"), filepath.Join(dir, "out.xml")
	writeFile(t, in, invoifyJSON(nil))
	writeFile(t, out, []byte("<Faktura/>"))
	writeFile(t, upoPathOf(out), []byte("<UPO/>"))
	withStdin(t, "y\n")

	err := cmdConvert([]string{"--yes", in, out})
	if err == nil || !strings.Contains(err.Error(), "already sent") {
		t.Errorf("err %v", err)
	}

	if got, _ := os.ReadFile(out); string(got) != "<Faktura/>" {
		t.Errorf("the sent file now holds %q", got)
	}
}

func TestCheckOutputFile(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.json"), filepath.Join(dir, "out.xml")
	sent := filepath.Join(dir, "sent.xml")
	writeFile(t, in, []byte("{}"))
	writeFile(t, upoPathOf(sent), []byte("<UPO/>"))

	cases := map[string]struct {
		invoice, out string
		want         string
	}{
		"a new file":           {in, out, ""},
		"the invoice itself":   {in, in, "same file"},
		"an invoice with UPO":  {in, sent, "was already sent (" + upoPathOf(sent) + " exists)"},
		"both names are fresh": {out, filepath.Join(dir, "other.xml"), ""},
	}

	for name, tc := range cases {
		err := checkOutputFile(convertWords, tc.invoice, tc.out)

		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: err %v, want %q", name, err, tc.want)
		}
	}
}

func TestCheckConvertFiles(t *testing.T) {
	cases := map[string]struct {
		files []string
		send  bool
		want  []string
		err   string
	}{
		"one file":                {[]string{"a.json"}, false, []string{"a.json"}, ""},
		"two files":               {[]string{"a.json", "b.xml"}, false, []string{"a.json", "b.xml"}, ""},
		"send names the output":   {[]string{"dir/a.json"}, true, []string{"dir/a.json", "dir/a.xml"}, ""},
		"send with two files":     {[]string{"a.json", "b.xml"}, true, []string{"a.json", "b.xml"}, ""},
		"no file":                 {nil, false, nil, "convert needs INVOICE"},
		"three files":             {[]string{"a", "b", "c"}, false, nil, "convert needs INVOICE"},
		"an option after a file":  {[]string{"a.json", "--paid"}, false, nil, `got "--paid" after them`},
		"an option as the output": {[]string{"-x"}, false, nil, "options go before the files"},
	}

	for name, tc := range cases {
		got, err := checkConvertFiles(tc.files, tc.send)

		switch {
		case tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)):
			t.Errorf("%s: err %v, want %q", name, err, tc.err)
		case tc.err == "" && (err != nil || !slices.Equal(got, tc.want)):
			t.Errorf("%s: got %q, %v, want %q", name, got, err, tc.want)
		}
	}
}

func TestConvertCommandLineClearsAConfiguredPaid(t *testing.T) {
	clockAt(t, testNow)
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.json"), filepath.Join(dir, "out.xml")
	writeFile(t, in, invoifyJSON(nil))

	cases := map[string]struct {
		args     []string
		wantPaid bool
	}{
		"nothing on the line": {nil, true},
		"--paid=false":        {[]string{"--paid=false"}, false},
	}

	for name, tc := range cases {
		confFile(t, "--paid")
		_ = os.Remove(out)

		var err error
		capturing(t, &os.Stderr, func() {
			capturing(t, &os.Stdout, func() { err = cmdConvert(append(tc.args, in, out)) })
		})

		got, _ := os.ReadFile(out)
		if err != nil || strings.Contains(string(got), "<DataZaplaty>") != tc.wantPaid {
			t.Errorf("%s: err %v, paid mark wanted %v in\n%s", name, err, tc.wantPaid, got)
		}
	}
}

func TestConvertRefusesSendInConvertOptions(t *testing.T) {
	confFile(t, "--send")

	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.json"), filepath.Join(dir, "out.xml")
	writeFile(t, in, invoifyJSON(nil))

	err := cmdConvert([]string{in, out})
	if err == nil || !strings.Contains(err.Error(), "convert_options: --send is for one run") {
		t.Errorf("err %v", err)
	}

	if names := listing(t, dir); len(names) != 1 {
		t.Errorf("the directory holds %v", names)
	}
}

// sampleSellerNIP is the seller of invoifyJSON, whom send logs in as.
const sampleSellerNIP = "1234563218"
