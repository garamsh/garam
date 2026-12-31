// Command notarize sends a signed disk image to Apple's notary service
// from a PC that is not a Mac, waits for the answer and prints the
// service's log. It reads the App Store Connect API key from a file whose
// path it is given, and prints none of it, nor any token made from it.
//
// Usage: notarize -dmg garam.dmg -key AuthKey.p8
//        notarize -id <submission> -key AuthKey.p8
//
// GARAM_NOTARY_KEY (the file's path) stands in for -key. The key's ID and
// the issuer's ID are read from GARAM_NOTARY_KEY_ID and
// GARAM_NOTARY_ISSUER_ID alone, so that neither is left in a shell's
// history. -id waits again for an image already sent. It exits with 0
// where Apple accepted the image and 1 otherwise.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"time"
)

func main() {
	dmg := flag.String("dmg", "", "the signed disk image")
	key := flag.String("key", os.Getenv("GARAM_NOTARY_KEY"), "the path of the API key's .p8 file")
	id := flag.String("id", "", "a submission to wait for, in place of -dmg")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 40*time.Minute)
	defer cancel()
	if err := run(ctx, os.Stdout, *dmg, *id, *key, os.Getenv("GARAM_NOTARY_KEY_ID"), os.Getenv("GARAM_NOTARY_ISSUER_ID")); err != nil {
		fmt.Fprintln(os.Stderr, "notarize:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out io.Writer, dmg, id, keyFile, keyID, issuer string) error {
	if (dmg == "") == (id == "") {
		return fmt.Errorf("one of -dmg and -id is needed")
	}
	if keyFile == "" || keyID == "" || issuer == "" {
		return fmt.Errorf("-key, GARAM_NOTARY_KEY_ID and GARAM_NOTARY_ISSUER_ID are all needed")
	}
	signer, err := readSigner(keyFile, keyID, issuer)
	if err != nil {
		return err
	}
	n := &notary{
		api:    "https://appstoreconnect.apple.com/notary/v2",
		upload: s3URL,
		client: &http.Client{Timeout: 10 * time.Minute},
		signer: signer,
		now:    time.Now,
		pause:  30 * time.Second,
		out:    out,
	}
	if id != "" {
		return n.await(ctx, id)
	}
	return n.notarize(ctx, dmg)
}
