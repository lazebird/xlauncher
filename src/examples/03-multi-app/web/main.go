package main

import (
	"fmt"
	"log"
	"net/http"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><body><h1>xlauncher Web</h1><p>Go frontend on :4104</p></body></html>`)
	})
	log.Println("Go web server running on :4104")
	if err := http.ListenAndServe(":4104", mux); err != nil {
		log.Fatalf("web server: %v", err)
	}
}
