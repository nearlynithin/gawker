package gawker

import (
	"encoding/json"
	"fmt"
	"log"

	"github.com/rabbitmq/amqp091-go"
)

func HandleJob(msg amqp091.Delivery) (job JobResult, err error) {
	var task ExecuteTask

	err = json.Unmarshal(msg.Body, &task)
	if err != nil {
		log.Println("Bad msg request")
		msg.Nack(false, false)
		return
	}
	jobResult, _, err := RunSandbox(&task)
	fmt.Printf("jobResult: %+v\n", jobResult)

	return jobResult, err
}
