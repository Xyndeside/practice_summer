package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Receiver читает сообщения из очереди в рамках группы потребителей.
type Receiver struct {
	NodeAddr       string
	CoordinatorAddr string
	Group          string
}

type readResponse struct {
	Success bool              `json:"success"`
	Items   []json.RawMessage `json:"items"`
	Pos     int               `json:"pos"`
	Count   int               `json:"count"`
}

type positionResponse struct {
	Success  bool   `json:"success"`
	Position int    `json:"position"`
	Group    string `json:"group"`
	Queue    string `json:"queue"`
}

// NewReceiver создаёт экземпляр Receiver.
func NewReceiver(nodeAddr, coordinatorAddr, group string) *Receiver {
	return &Receiver{
		NodeAddr:       nodeAddr,
		CoordinatorAddr: coordinatorAddr,
		Group:          group,
	}
}

// Listen запускает цикл чтения сообщений из очереди.
// Для каждого сообщения вызывается handle; цикл работает до остановки процесса.
func (rc *Receiver) Listen(queue string, handle func(msg json.RawMessage) error) error {
	fmt.Printf("[%s] Начало прослушивания очереди '%s'\n", rc.Group, queue)

	for {
		start, end, err := rc.claimRange(queue)
		if err != nil {
			fmt.Printf("[%s] ошибка резервирования диапазона: %v\n", rc.Group, err)
			time.Sleep(2 * time.Second)
			continue
		}

		items, err := rc.pullMessages(queue, start)
		if err != nil {
			fmt.Printf("[%s] ошибка получения сообщений: %v\n", rc.Group, err)
			time.Sleep(2 * time.Second)
			continue
		}

		if len(items) == 0 {
			rc.confirmPosition(queue, start)
			time.Sleep(2 * time.Second)
			continue
		}

		fmt.Printf("[%s] получено %d сообщений (позиции %d–%d)\n", rc.Group, len(items), start, end)

		processed := 0
		for _, item := range items {
			if err := handle(item); err != nil {
				fmt.Printf("[%s] ошибка обработки сообщения: %v\n", rc.Group, err)
				break
			}
			processed++
		}

		if processed < len(items) {
			rc.confirmPosition(queue, start+processed)
		}

		time.Sleep(500 * time.Millisecond)
	}
}

func (rc *Receiver) claimRange(queue string) (int, int, error) {
	resp, err := http.Post(
		fmt.Sprintf("%s/reserve/%s/%s?size=5", rc.CoordinatorAddr, rc.Group, queue),
		"application/json",
		bytes.NewBufferString("{}"),
	)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()

	var result struct {
		Success bool `json:"success"`
		Start   int  `json:"start"`
		End     int  `json:"end"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return 0, 0, err
	}

	return result.Start, result.End, nil
}

func (rc *Receiver) fetchCurrentPosition(queue string) (int, error) {
	resp, err := http.Get(fmt.Sprintf("%s/position/%s/%s", rc.CoordinatorAddr, rc.Group, queue))
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	var result positionResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return 0, err
	}

	return result.Position, nil
}

func (rc *Receiver) pullMessages(queue string, pos int) ([]json.RawMessage, error) {
	url := fmt.Sprintf("%s/read/%s?pos=%d&batch=5", rc.NodeAddr, queue, pos)
	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result readResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	return result.Items, nil
}

func (rc *Receiver) confirmPosition(queue string, pos int) error {
	body, _ := json.Marshal(map[string]interface{}{
		"group":    rc.Group,
		"queue":    queue,
		"position": pos,
	})

	resp, err := http.Post(
		fmt.Sprintf("%s/commit", rc.CoordinatorAddr),
		"application/json",
		bytes.NewBuffer(body),
	)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return nil
}
