package main

import (
	"bytes"
	"encoding/json"
	"gawker"
	"log"
	"net/http"
)

func main() {
	_, ch, err := gawker.ConnectRabbit("amqp://guest:guest@localhost:5672/")
	if err != nil {
		log.Fatal(err)
	}

	msgs, _ := ch.Consume(
		"jobs",
		"",
		false,
		false,
		false,
		false,
		nil,
	)

	for msg := range msgs {
		jobResult, err := gawker.HandleJob(msg)
		if err != nil {
			log.Println("ERROR handling job:", err)
			msg.Nack(false, false)
			continue
		}

		data, err := json.Marshal(jobResult)
		if err != nil {
			log.Println("ERROR marshalling job:", err)
			msg.Nack(false, false)
			continue
		}

		resp, err := http.Post(
			"http://localhost:8080/result",
			"application/json",
			bytes.NewBuffer(data),
		)

		if err != nil {
			log.Println("ERROR sending result:", err)
			msg.Nack(false, true)
			continue
		}

		msg.Ack(false)

		resp.Body.Close()
	}
}
