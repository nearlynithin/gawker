package gawker

import (
	"log"

	"github.com/rabbitmq/amqp091-go"
)

func ConnectRabbit(url string) (*amqp091.Connection, *amqp091.Channel, error) {
	conn, err := amqp091.Dial(url)
	if err != nil {
		return nil, nil, err
	}

	ch, err := conn.Channel()
	if err != nil {
		log.Panicln("Could not connect to Rabbit")
		return nil, nil, err
	}

	_, err = ch.QueueDeclare(
		"jobs",
		true, false, false, false, nil,
	)

	return conn, ch, err
}
