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

	mux.HandleFunc("/execute", srv.HandleExecute)
	mux.HandleFunc("/result", srv.HandleResult)
	mux.HandleFunc("/get_result", srv.HandleGetResult)
	fmt.Println("Listening on port : 8080")
	http.ListenAndServe(":8080", mux)
}
