// cmd/transfer-simulator/main.go
package main

import (
	"encoding/json"
	"log"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"time"

	"context"
	"money-moved/internal/model"

	"github.com/redis/go-redis/v9"
)

var rdb *redis.Client

func main() {
	rdb = redis.NewClient(&redis.Options{Addr: env("REDIS_ADDR", "localhost:6379")})
	http.HandleFunc("/simulate", simulate)
	log.Fatal(http.ListenAndServe(":8081", nil))
}

func simulate(w http.ResponseWriter, r *http.Request) {
	ctx := context.Background()
	event := randomEvent()
	message := map[string]any{}
	b, _ := json.Marshal(event)
	_ = json.Unmarshal(b, &message)

	_, err := rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: "transfers",
		Values: message,
	}).Result()
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	_ = json.NewEncoder(w).Encode(event)
}

func randomEvent() model.TransferEvent {
	now := time.Now().UTC().Unix()
	sourceExchanges := []string{"EUR", "USD", "BRL"}
	targetExchanges := []string{"EUR", "USD", "BRL"}
	sx := sourceExchanges[rand.Intn(len(sourceExchanges))]
	tx := targetExchanges[rand.Intn(len(targetExchanges))]
	if tx == sx {
		tx = "EUR"
	}
	return model.TransferEvent{
		EventID:        strconvBase36(time.Now().UnixNano()),
		SourceCurrency: sx,
		TargetCurrency: tx,
		SourceAmount:   100 + float64(rand.Intn(900)),
		TargetAmount:   90 + float64(rand.Intn(910)),
		TsUnix:         now,
	}
}

func strconvBase36(n int64) string { return strconv.FormatInt(n, 36) }

func env(k, d string) string {
	v := os.Getenv(k)
	if v == "" {
		return d
	}
	return v
}
