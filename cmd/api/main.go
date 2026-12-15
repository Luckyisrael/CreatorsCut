// Command api serves the CreatorsCut control plane locally.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"creatorscut/internal/api"
	"creatorscut/internal/config"
	"creatorscut/internal/jobs"
	"creatorscut/internal/notify"
	"creatorscut/internal/store"
	"creatorscut/internal/upload"
	"creatorscut/workers/render"
)

func main() {
	config.LoadDotEnv(".env")
	var (
		addr   = flag.String("addr", ":8080", "listen address")
		data   = flag.String("data", "./data", "data dir for store + artifacts")
		aspect = flag.String("aspect", "9:16", "default output aspect")
	)
	flag.Parse()

	abs, err := filepath.Abs(*data)
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.New(filepath.Join(abs, "store"))
	if err != nil {
		log.Fatal(err)
	}
	mgr := jobs.NewManager(st, abs)
	mgr.Aspect = *aspect
	mgr.Quality = render.Quality(os.Getenv("RENDER_QUALITY"))
	mgr.Notify = notify.LogNotifier{}

	ups, err := upload.New(st, filepath.Join(abs, "uploads"))
	if err != nil {
		log.Fatal(err)
	}

	srv := api.NewServer(mgr, ups)
	fmt.Printf("creatorscut api listening on %s (data: %s)\n", *addr, abs)
	log.Fatal(http.ListenAndServe(*addr, srv))
}

var _ = os.Getenv // keep os import if unused later
