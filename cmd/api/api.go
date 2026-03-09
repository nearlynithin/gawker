package main

import (
	"encoding/json"
	"gawker"
	"log"
	"net/http"

	"github.com/google/uuid"
	"github.com/rabbitmq/amqp091-go"
)

type Server struct {
	Channel *amqp091.Channel
}

func (srv *Server) HandleExecute(w http.ResponseWriter, r *http.Request) {

	var payload gawker.ExecuteTask
	err := json.NewDecoder(r.Body).Decode(&payload)

	if err != nil {
		log.Println(err)
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	jobID := uuid.New().String()

	payload.JobID = jobID
	data, err := json.Marshal(payload)

	srv.Channel.Publish("", "jobs", false, false, amqp091.Publishing{
		ContentType: "application/json",
		Body:        data,
	})

	json.NewEncoder(w).Encode(map[string]string{
		"job_id": payload.JobID,
	})
}
