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
	srv := &Server{Channel: ch}

	mux.HandleFunc("/execute", srv.HandleExecute)
	fmt.Println("Listening on port : 8080")
	http.ListenAndServe(":8080", mux)
}
