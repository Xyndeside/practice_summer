package main

import (
	"async-mq/client"
	"fmt"
	"time"
)

func main() {
	sender := client.NewSender("http://localhost:8080")

	fmt.Println("Начинаем отправку 1000 сообщений...")

	for i := 1; i <= 1000; i++ {
		err := sender.Send("orders", map[string]interface{}{
			"num":       i,
			"text":      fmt.Sprintf("Сообщение %d", i),
			"timestamp": time.Now().Unix(),
		})
		if err != nil {
			fmt.Printf("Сбой на сообщении %d: %v\n", i, err)
		}

		if i%100 == 0 {
			fmt.Printf("Прогресс: %d/1000\n", i)
		}
	}

	fmt.Println("Отправка завершена.")
}
