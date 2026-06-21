package main

import (
	"async-mq/client"
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	group := "group1"
	if len(os.Args) > 1 {
		group = os.Args[1]
	}

	queue := "orders"
	if len(os.Args) > 2 {
		queue = os.Args[2]
	}

	fmt.Printf("Запуск получателя: группа=%s очередь=%s\n", group, queue)

	receiver := client.NewReceiver(
		"http://localhost:8080",
		"http://localhost:8081",
		group,
	)

	receiver.Listen(queue, func(msg json.RawMessage) error {
		fmt.Printf("[%s] ← %s\n", group, string(msg))
		return nil
	})
}
