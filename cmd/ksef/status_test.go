package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A session's receipt is saved once, never over a file that exists, and the
// other states of a session are told as they are.
func TestStatusSavesTheReceiptOnce(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	useFake(t, c)
	upo := filepath.Join(t.TempDir(), "faktura.upo.xml")

	if err := cmdStatus([]string{srv.Session, upo}); err != nil {
		t.Fatal(err)
	}

	if got, _ := os.ReadFile(upo); !strings.Contains(string(got), "<Potwierdzenie") {
		t.Errorf("UPO %q", got)
	}

	if err := cmdStatus([]string{srv.Session, upo}); err == nil {
		t.Error("an existing UPO file must not be overwritten")
	}
	if err := cmdStatus([]string{srv.Session}); err != nil {
		t.Errorf("without UPO_FILE: %v", err)
	}

	srv.SessionEmpty = true

	err := cmdStatus([]string{srv.Session})
	if err == nil || !strings.Contains(err.Error(), "no invoice") {
		t.Errorf("an empty session should say so, got %v", err)
	}
}

func TestStatusPrintable(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	useFake(t, c)
	srv.Escapes = true

	var err error
	got := capturing(t, &os.Stdout, func() { err = cmdStatus([]string{srv.Session}) })

	if err != nil || !strings.Contains(got, "FV[31m/1 accepted, KSeF number "+srv.KsefNumber) ||
		strings.Contains(got, "\x1b") {
		t.Errorf("stdout %q, err %v", got, err)
	}
}

func TestStatusNotAccepted(t *testing.T) {
	cases := []struct {
		code int
		want string
	}{
		{150, "still processing"},
		{440, "rejected"},
	}

	for _, tc := range cases {
		c, srv := fakeKSeF(t, 200, tc.code)
		useFake(t, c)
		upo := filepath.Join(t.TempDir(), "faktura.upo.xml")

		err := cmdStatus([]string{srv.Session, upo})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("status %d: want %q, got %v", tc.code, tc.want, err)
		}

		if _, statErr := os.Stat(upo); statErr == nil {
			t.Errorf("status %d: a UPO file was written", tc.code)
		}
	}
}

// An invoice KSeF finished as a duplicate has its receipt in the original's
// session, so the status says where to fetch it.
func TestStatusDuplicateNamesTheNextStep(t *testing.T) {
	cases := []struct {
		name         string
		noSession    bool
		wantNextStep bool
	}{
		{"original named", false, true},
		{"original without a session", true, false},
	}

	for _, tc := range cases {
		c, srv := fakeKSeF(t, 200, 440)
		useFake(t, c)
		srv.DupNoSession = tc.noSession

		var err error
		out := capturing(t, &os.Stdout, func() { err = cmdStatus([]string{srv.Session}) })

		next := "next:    ksef status " + srv.OriginalSession + " FILE.upo.xml"
		if err == nil || !strings.Contains(out, "rejected") || strings.Contains(out, next) != tc.wantNextStep {
			t.Errorf("%s: want the next step %v, got %v and\n%s", tc.name, tc.wantNextStep, err, out)
		}
	}
}
