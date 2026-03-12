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
	Results map[string]gawker.JobResult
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

func (s *Server) HandleResult(w http.ResponseWriter, r *http.Request) {
	var res gawker.JobResult

	err := json.NewDecoder(r.Body).Decode(&res)
	if err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}

	s.Results[res.JobID] = res
	w.WriteHeader(http.StatusOK)
}

func (s *Server) HandleGetResult(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("job_id")

	res, ok := s.Results[id]
	if !ok {
		http.Error(w, "result not ready", http.StatusNotFound)
		return
	}

	json.NewEncoder(w).Encode(res)
}
