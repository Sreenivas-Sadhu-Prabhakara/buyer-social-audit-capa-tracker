// Command buyer-social-audit-capa-tracker helps a garment export factory keep
// its own record of its own audit preparation: a self-assessment against the
// code its customer sent it, an index of where its evidence is kept with
// expiry reminders, and an append-only ledger of corrective actions with an
// owner, a due date and — the part that is usually missing — whether any
// evidence stands behind each claimed closure.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything
// in a plain JSON file on the same machine. It makes no outbound network
// connection of any kind: no telemetry, no update check, no link to any brand
// portal, no link to Sedex, amfori, WRAP or SAI.
//
// WHAT IT IS NOT. It does not establish compliance, and it cannot. A
// self-assessment is the factory's own record and proves nothing to an
// auditor. The tool will never produce a narrative that presents a factory as
// compliant, and it is built so that an open non-conformance stays visible to
// the factory's own managers rather than tidied away before a follow-up audit.
//
// WHAT IT DOES NOT CONTAIN. SMETA/Sedex, amfori BSCI, WRAP and SA8000 are real
// schemes and their audit codes are their owners' copyrighted property. None of
// their clause text, pillars, question sets or checklists is reproduced here,
// paraphrased or otherwise, and nothing is seeded. The factory loads its own
// copy of the code it is audited against, at the version its customer sent.
//
// WHAT IT STORES. References, not documents. No scan, no photograph and no
// certificate is ever uploaded. Age proofs and wage registers are the most
// sensitive paper in a garment factory and a tool that held copies of them
// would be a tool that could leak them.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./buyer-social-audit-capa-tracker-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("buyer-social-audit-capa-tracker: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
	if err != nil {
		return err
	}

	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	out := log.New(os.Stdout, "", 0)
	out.Printf("Buyer social-audit CAPA tracker")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")
	out.Printf("  honesty   this is your own record; it proves nothing to an auditor")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
