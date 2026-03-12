package main

import (
	"encoding/json"
	"gawker"
	"log"

	"github.com/rabbitmq/amqp091-go"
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

		err = ch.Publish(
			"",
			"results",
			false,
			false,
			amqp091.Publishing{
				ContentType: "application/json",
				Body:        data,
			},
		)

		if err != nil {
			log.Println("ERROR publishing result:", err)
			msg.Nack(false, true)
			continue
		}

		msg.Ack(false)
	}
}
