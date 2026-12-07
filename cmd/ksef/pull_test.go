package main

import (
	"os"
	"strings"
	"testing"
)

const pulledNumber = "1234563218-20260301-0123456789AB-CD"

func TestPullToFile(t *testing.T) {
	c, _ := fakeKSeF(t, 200, 200)
	out := useFake(t, c) + ".pulled"

	if err := cmdPull([]string{pulledNumber, out}); err != nil {
		t.Fatal(err)
	}

	if got, _ := os.ReadFile(out); string(got) != sampleInvoice {
		t.Errorf("pulled %q", got)
	}
}

func TestPullNeverOverwrites(t *testing.T) {
	c, _ := fakeKSeF(t, 200, 200)
	out := useFake(t, c) + ".pulled"

	if err := cmdPull([]string{pulledNumber, out}); err != nil {
		t.Fatal(err)
	}

	err := cmdPull([]string{pulledNumber, out})
	if err == nil || !strings.Contains(err.Error(), out) {
		t.Errorf("want a refusal naming %s, got %v", out, err)
	}
}

// To a pipe the invoice is written as KSeF stored it.
func TestPullToStdout(t *testing.T) {
	c, _ := fakeKSeF(t, 200, 200)
	useFake(t, c)

	var err error
	got := capturing(t, &os.Stdout, func() { err = cmdPull([]string{pulledNumber}) })

	if err != nil || got != sampleInvoice {
		t.Errorf("stdout %q, err %v", got, err)
	}
}
