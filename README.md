## Компоненты

- **Node** (порт 8080) — приём и хранение сообщений в файлах
- **Coordinator** (порт 8081) — управление позициями и группами получателей
- **Client** — библиотека для отправителей и получателей (пакет `client`)

## Запуск через Docker

```bash
docker-compose up --build
```

## Тестирование

### 1. Сохранность данных при сбое

```bash
# отправляем 1000 сообщений
for i in $(seq 1 1000); do
  curl -s -X POST http://localhost:8080/send/orders \
    -H "Content-Type: application/json" \
    -d "{\"body\": \"Заказ номер $i\"}" > /dev/null
done

# убиваем узел как при аварийном отключении
docker kill -s SIGKILL async-mq-node-1
docker start async-mq-node-1

# проверяем что все сообщения на месте
curl "http://localhost:8080/read/orders?pos=0&batch=5"
curl "http://localhost:8080/read/orders?pos=995&batch=10"
```
**Ожидается:** все 1000 сообщений читаются без потерь.

### 2. Распределение нагрузки внутри группы

```bash
curl -X POST "http://localhost:8081/reserve/groupLB/orders?size=5" -d '{}'
curl -X POST "http://localhost:8081/reserve/groupLB/orders?size=5" -d '{}'
```
**Ожидается:** второй запрос вернёт диапазон, продолжающий первый (например `[0,5)` и `[5,10)`), без пересечения.

То же самое можно показать живыми получателями — запустить два экземпляра одной группы одновременно:
```bash
go run ./cmd/consume/ group1 orders   # терминал 1
go run ./cmd/consume/ group1 orders   # терминал 2
```

### 3. Возобновление с сохранённой позиции

```bash
curl http://localhost:8081/position/groupLB/orders          # текущая позиция
curl -X POST http://localhost:8080/send/orders -d '{"body":"новое"}'
curl http://localhost:8081/position/groupLB/orders          # позиция не сбросилась
```
**Ожидается:** позиция остаётся прежней до явного commit — новые сообщения не читаются автоматически, позиция не теряется при остановке/перезапуске получателя.

### 4. Независимая доставка разным группам

```bash
curl http://localhost:8081/position/groupA/orders
curl http://localhost:8081/position/groupB/orders

curl -X POST "http://localhost:8081/reserve/groupA/orders?size=5" -d '{}'
curl -X POST "http://localhost:8081/reserve/groupB/orders?size=5" -d '{}'
```
**Ожидается:** каждая группа получает одни и те же сообщения независимо — позиции хранятся отдельно в `store/positions.json`.
