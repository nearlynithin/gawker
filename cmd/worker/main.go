package main

import (
	"gawker"
	"log"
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
		gawker.HandleJob(msg)
	}
}
