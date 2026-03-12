package main

import (
	"fmt"
	"gawker"
	"log"
	"net/http"
)

func main() {
	mux := http.NewServeMux()
	_, ch, err := gawker.ConnectRabbit("amqp://guest:guest@localhost:5672/")
	if err != nil {
		log.Panic("couln't connect to RabbitMQ")
	}
	srv := &Server{
		Channel: ch,
		Results: map[string]gawker.JobResult{},
	}

	mux.HandleFunc("/execute", corsMiddleware(srv.HandleExecute))
	mux.HandleFunc("/result", corsMiddleware(srv.HandleResult))
	mux.HandleFunc("/get_result", corsMiddleware(srv.HandleGetResult))
	fmt.Println("Listening on port : 8080")
	http.ListenAndServe(":8080", mux)
}

func corsMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next(w, r)
	}
}
