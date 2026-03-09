package gawker

import (
	"encoding/json"
	"log"

	"github.com/rabbitmq/amqp091-go"
)

func HandleJob(msg amqp091.Delivery) {
	var task ExecuteTask

	err := json.Unmarshal(msg.Body, &task)
	if err != nil {
		log.Println("Bad msg request")
		msg.Nack(false, false)
		return
	}
	stdout, stderr, err := RunSandbox(&task)
	log.Println("job:", task.JobID)
	log.Println("stdout:", stdout)
	log.Println("stderr:", stderr)

	if err != nil {
		log.Println(err)
	}

	msg.Ack(false)
}
