// Command linuxsitting hands the kit for a Linux sitting to a virtual machine
// on this computer and takes the readings back.
//
// It listens on 127.0.0.1 only. A VirtualBox machine with ordinary NAT
// reaches that as 10.0.2.2, so nothing is opened to the network and no
// firewall question is asked.
//
//	linuxsitting -dir <kit> [-port 8090]
package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// maxReading bounds what a machine may send back.
const maxReading = 20 << 20

var readingName = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,80}\.(txt|tar\.gz)$`)

func main() {
	dir := flag.String("dir", ".", "the kit")
	port := flag.Int("port", 8090, "the port on 127.0.0.1")
	flag.Parse()
	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	fmt.Println("The kit is at http://10.0.2.2:" + fmt.Sprint(*port) + " inside a virtual machine. Close this window when done.")
	srv := &http.Server{Addr: addr, Handler: handler(*dir, os.Stdout), ReadHeaderTimeout: 10 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		fmt.Fprintln(os.Stderr, "linuxsitting:", err)
		os.Exit(1)
	}
}

func handler(dir string, out io.Writer) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServer(http.Dir(dir)))
	mux.HandleFunc("PUT /readings/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if !readingName.MatchString(name) {
			http.Error(w, "that is not a reading's name", http.StatusBadRequest)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxReading))
		if err != nil {
			http.Error(w, "too large", http.StatusRequestEntityTooLarge)
			return
		}
		to := filepath.Join(dir, "readings")
		if err := os.MkdirAll(to, 0o700); err != nil {
			http.Error(w, "not kept", http.StatusInternalServerError)
			return
		}
		if err := os.WriteFile(filepath.Join(to, name), body, 0o600); err != nil {
			http.Error(w, "not kept", http.StatusInternalServerError)
			return
		}
		_, _ = fmt.Fprintf(out, "%s kept %s, %d bytes\n", time.Now().Format("15:04:05"), name, len(body))
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}
