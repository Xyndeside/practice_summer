package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
)

var writeLock sync.Mutex

type IncomingMessage struct {
	Content string `json:"content"`
}

type Result struct {
	Success bool   `json:"success"`
	Info    string `json:"info,omitempty"`
}

func storageRoot() string {
	if v := os.Getenv("STORE_DIR"); v != "" {
		return v
	}
	return "../store"
}

func main() {
	root := storageRoot()
	if err := os.MkdirAll(root+"/queues", 0755); err != nil {
		fmt.Fprintf(os.Stderr, "не удалось создать каталог хранилища: %v\n", err)
		os.Exit(1)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/send/", receiveMessage)
	mux.HandleFunc("/read/", readMessages)
	mux.HandleFunc("/ping/", pingHandler)

	fmt.Println("Узел запущен, порт 8080")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		fmt.Fprintf(os.Stderr, "ошибка сервера: %v\n", err)
		os.Exit(1)
	}
}

func receiveMessage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		sendResult(w, http.StatusMethodNotAllowed, Result{Success: false, Info: "требуется POST"})
		return
	}

	queue := strings.TrimPrefix(r.URL.Path, "/send/")
	if queue == "" {
		sendResult(w, http.StatusBadRequest, Result{Success: false, Info: "не указана очередь"})
		return
	}

	raw, err := io.ReadAll(r.Body)
	if err != nil {
		sendResult(w, http.StatusBadRequest, Result{Success: false, Info: "ошибка чтения тела запроса"})
		return
	}
	defer r.Body.Close()

	if len(raw) == 0 {
		sendResult(w, http.StatusBadRequest, Result{Success: false, Info: "тело запроса пустое"})
		return
	}

	if err := persistMessage(queue, raw); err != nil {
		sendResult(w, http.StatusInternalServerError, Result{Success: false, Info: err.Error()})
		return
	}

	sendResult(w, http.StatusOK, Result{Success: true, Info: "сохранено"})
}

func readMessages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		sendResult(w, http.StatusMethodNotAllowed, Result{Success: false, Info: "требуется GET"})
		return
	}

	queue := strings.TrimPrefix(r.URL.Path, "/read/")
	if queue == "" {
		sendResult(w, http.StatusBadRequest, Result{Success: false, Info: "не указана очередь"})
		return
	}

	var startPos, batchSize int
	fmt.Sscanf(r.URL.Query().Get("pos"), "%d", &startPos)
	fmt.Sscanf(r.URL.Query().Get("batch"), "%d", &batchSize)
	if batchSize <= 0 {
		batchSize = 10
	}

	items, err := loadMessages(queue, startPos, batchSize)
	if err != nil {
		sendResult(w, http.StatusInternalServerError, Result{Success: false, Info: err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"items":   items,
		"pos":     startPos,
		"count":   len(items),
	})
}

func pingHandler(w http.ResponseWriter, r *http.Request) {
	sendResult(w, http.StatusOK, Result{Success: true, Info: "узел активен"})
}

func persistMessage(queue string, payload []byte) error {
	writeLock.Lock()
	defer writeLock.Unlock()

	path := storageRoot() + "/queues/" + queue + ".log"
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("не удалось открыть файл очереди: %v", err)
	}
	defer f.Close()

	_, err = fmt.Fprintf(f, "%s\n", payload)
	return err
}

func loadMessages(queue string, pos, batch int) ([]json.RawMessage, error) {
	path := storageRoot() + "/queues/" + queue + ".log"

	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []json.RawMessage{}, nil
		}
		return nil, fmt.Errorf("не удалось прочитать файл очереди: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return []json.RawMessage{}, nil
	}

	if pos >= len(lines) {
		return []json.RawMessage{}, nil
	}

	var out []json.RawMessage
	for i := pos; i < len(lines) && i < pos+batch; i++ {
		if lines[i] != "" {
			out = append(out, json.RawMessage(lines[i]))
		}
	}
	return out, nil
}

func sendResult(w http.ResponseWriter, code int, body interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(body)
}
