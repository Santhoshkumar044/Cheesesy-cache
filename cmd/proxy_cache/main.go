
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/Santhoshkumar044/proxy_cache/internal/proxy"
)

func main() {
	port := flag.Int("port", 0, "Define the target port")
	origin := flag.String("origin", "", "Define the URL of the server to which requests should forward")
	cacheClean := flag.Bool("clear-cache", false, "Clear the cache")

	flag.Parse()

	if *cacheClean {
		p := proxy.NewProxy("")
		fmt.Println("Clearing cache...")
		p.ClearCache()
		os.Exit(0)
	}

	if *port == 0 || *origin == "" {
		fmt.Println("No action specified.")
		fmt.Println("Use --clear-cache to clear the cache")
		fmt.Println("Provide --port and --origin to start the server")
		flag.Usage()
		return
	}

	p := proxy.NewProxy(*origin)

	http.HandleFunc("/", p.ServeHTTP)

	log.Printf("Starting proxy server on port %d", *port)
	log.Printf("Forwarding requests to %s", *origin)

	log.Fatal(http.ListenAndServe(fmt.Sprintf(":%d",*port), nil))
}
