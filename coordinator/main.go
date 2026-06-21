package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
)

// PositionMap хранит позиции чтения: группа -> очередь -> позиция
type PositionMap map[string]map[string]int

type NodeStatus struct {
	Success   bool                   `json:"success"`
	Positions PositionMap            `json:"positions"`
	Nodes     map[string]string      `json:"nodes"`
}

type CommitRequest struct {
	Group     string `json:"group"`
	Queue     string `json:"queue"`
	Position  int    `json:"position"`
}

var (
	lock         sync.Mutex
	positionsFile = configDir() + "/positions.json"
	knownNodes   = map[string]string{
		"node1": nodeURL(),
	}
)

func configDir() string {
	if v := os.Getenv("STORE_DIR"); v != "" {
		return v
	}
	return "../store"
}

func nodeURL() string {
	if v := os.Getenv("NODE_URL"); v != "" {
		return v
	}
	return "http://localhost:8080"
}

func main() {
	if err := ensurePositionsFile(); err != nil {
		fmt.Fprintf(os.Stderr, "ошибка инициализации позиций: %v\n", err)
		os.Exit(1)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/position/", getPosition)
	mux.HandleFunc("/reserve/", reserveRange)
	mux.HandleFunc("/commit", commitPosition)
	mux.HandleFunc("/overview", overview)
	mux.HandleFunc("/ping", coordinatorPing)
	mux.HandleFunc("/seek/", seekPosition)

	fmt.Println("Координатор запущен, порт 8081")
	if err := http.ListenAndServe(":8081", mux); err != nil {
		fmt.Fprintf(os.Stderr, "ошибка запуска координатора: %v\n", err)
		os.Exit(1)
	}
}

func getPosition(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respond(w, http.StatusMethodNotAllowed, map[string]interface{}{"success": false})
		return
	}

	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/position/"), "/")
	if len(parts) != 2 {
		respond(w, http.StatusBadRequest, map[string]interface{}{
			"success": false,
			"info":    "формат: /position/{группа}/{очередь}",
		})
		return
	}

	group, queue := parts[0], parts[1]

	positions, err := readPositions()
	if err != nil {
		respond(w, http.StatusInternalServerError, map[string]interface{}{"success": false, "info": err.Error()})
		return
	}

	pos := 0
	if gp, ok := positions[group]; ok {
		if p, ok := gp[queue]; ok {
			pos = p
		}
	}

	respond(w, http.StatusOK, map[string]interface{}{
		"success":  true,
		"group":    group,
		"queue":    queue,
		"position": pos,
	})
}

func commitPosition(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respond(w, http.StatusMethodNotAllowed, map[string]interface{}{"success": false})
		return
	}

	var req CommitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respond(w, http.StatusBadRequest, map[string]interface{}{
			"success": false,
			"info":    "некорректный JSON",
		})
		return
	}
	defer r.Body.Close()

	if req.Group == "" || req.Queue == "" {
		respond(w, http.StatusBadRequest, map[string]interface{}{
			"success": false,
			"info":    "group и queue обязательны",
		})
		return
	}

	lock.Lock()
	defer lock.Unlock()

	positions, err := readPositions()
	if err != nil {
		respond(w, http.StatusInternalServerError, map[string]interface{}{"success": false, "info": err.Error()})
		return
	}

	if positions[req.Group] == nil {
		positions[req.Group] = map[string]int{}
	}

	if req.Position > positions[req.Group][req.Queue] {
		positions[req.Group][req.Queue] = req.Position
	}

	if err := writePositions(positions); err != nil {
		respond(w, http.StatusInternalServerError, map[string]interface{}{"success": false, "info": err.Error()})
		return
	}

	respond(w, http.StatusOK, map[string]interface{}{
		"success":  true,
		"position": positions[req.Group][req.Queue],
	})
}

func overview(w http.ResponseWriter, r *http.Request) {
	positions, err := readPositions()
	if err != nil {
		respond(w, http.StatusInternalServerError, map[string]interface{}{"success": false})
		return
	}

	nodeStatuses := map[string]string{}
	for name, addr := range knownNodes {
		resp, err := http.Get(addr + "/ping/")
		if err != nil || resp.StatusCode != 200 {
			nodeStatuses[name] = "недоступен"
		} else {
			nodeStatuses[name] = "активен"
		}
	}

	respond(w, http.StatusOK, NodeStatus{
		Success:   true,
		Positions: positions,
		Nodes:     nodeStatuses,
	})
}

func coordinatorPing(w http.ResponseWriter, r *http.Request) {
	respond(w, http.StatusOK, map[string]interface{}{"success": true, "info": "координатор активен"})
}

func reserveRange(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respond(w, http.StatusMethodNotAllowed, map[string]interface{}{"success": false})
		return
	}

	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/reserve/"), "/")
	if len(parts) != 2 {
		respond(w, http.StatusBadRequest, map[string]interface{}{
			"success": false,
			"info":    "формат: /reserve/{группа}/{очередь}",
		})
		return
	}

	group, queue := parts[0], parts[1]

	var size int
	fmt.Sscanf(r.URL.Query().Get("size"), "%d", &size)
	if size <= 0 {
		size = 10
	}

	lock.Lock()
	defer lock.Unlock()

	positions, err := readPositions()
	if err != nil {
		respond(w, http.StatusInternalServerError, map[string]interface{}{"success": false})
		return
	}

	if positions[group] == nil {
		positions[group] = map[string]int{}
	}

	start := positions[group][queue]
	positions[group][queue] = start + size

	if err := writePositions(positions); err != nil {
		respond(w, http.StatusInternalServerError, map[string]interface{}{"success": false})
		return
	}

	respond(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"start":   start,
		"end":     start + size,
	})
}

func seekPosition(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respond(w, http.StatusMethodNotAllowed, map[string]interface{}{"success": false})
		return
	}

	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/seek/"), "/")
	if len(parts) != 2 {
		respond(w, http.StatusBadRequest, map[string]interface{}{"success": false})
		return
	}

	group, queue := parts[0], parts[1]

	var body struct {
		Position int `json:"position"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	defer r.Body.Close()

	lock.Lock()
	defer lock.Unlock()

	positions, err := readPositions()
	if err != nil {
		respond(w, http.StatusInternalServerError, map[string]interface{}{"success": false})
		return
	}

	if positions[group] == nil {
		positions[group] = map[string]int{}
	}

	positions[group][queue] = body.Position
	writePositions(positions)

	respond(w, http.StatusOK, map[string]interface{}{
		"success":  true,
		"position": body.Position,
	})
}

func readPositions() (PositionMap, error) {
	data, err := os.ReadFile(positionsFile)
	if err != nil {
		return PositionMap{}, fmt.Errorf("не удалось прочитать файл позиций: %v", err)
	}

	var pm PositionMap
	if err := json.Unmarshal(data, &pm); err != nil {
		return PositionMap{}, fmt.Errorf("не удалось разобрать файл позиций: %v", err)
	}

	return pm, nil
}

func writePositions(pm PositionMap) error {
	data, err := json.MarshalIndent(pm, "", "  ")
	if err != nil {
		return fmt.Errorf("ошибка сериализации позиций: %v", err)
	}
	return os.WriteFile(positionsFile, data, 0644)
}

func ensurePositionsFile() error {
	if _, err := os.Stat(positionsFile); os.IsNotExist(err) {
		return writePositions(PositionMap{})
	}
	return nil
}

func respond(w http.ResponseWriter, code int, body interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(body)
}
