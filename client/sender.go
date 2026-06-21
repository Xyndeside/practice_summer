package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
)

// Sender отправляет сообщения в указанную очередь через узел.
type Sender struct {
	NodeAddr string
}

type sendResponse struct {
	Success bool   `json:"success"`
	Info    string `json:"info"`
}

// NewSender создаёт экземпляр Sender с адресом узла.
func NewSender(nodeAddr string) *Sender {
	return &Sender{NodeAddr: nodeAddr}
}

// Send сериализует payload и отправляет его в очередь.
func (s *Sender) Send(queue string, payload interface{}) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("ошибка сериализации сообщения: %v", err)
	}

	resp, err := http.Post(
		fmt.Sprintf("%s/send/%s", s.NodeAddr, queue),
		"application/json",
		bytes.NewBuffer(data),
	)
	if err != nil {
		return fmt.Errorf("не удалось отправить сообщение: %v", err)
	}
	defer resp.Body.Close()

	var result sendResponse
	json.NewDecoder(resp.Body).Decode(&result)

	if !result.Success {
		return fmt.Errorf("узел вернул ошибку: %s", result.Info)
	}

	return nil
}
