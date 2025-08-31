// cmd/api-service/main.go
package main

import (
	"context"
	"embed"
	"encoding/json"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"time"

	"money-moved/internal/fx"

	"github.com/redis/go-redis/v9"
)

//go:embed public/*
var publicFS embed.FS

var (
	rdb   *redis.Client
	base  string
	rates *fx.Client
)

func main() {
	rdb = redis.NewClient(&redis.Options{Addr: getEnv("REDIS_ADDR", "localhost:6379")})
	base = getEnv("BASE_CURRENCY", "EUR")
	rates = fx.NewClient(getEnv("RATE_URL", "http://localhost:8082"))

	http.HandleFunc("/total", handleTotal)
	http.HandleFunc("/widget", handleWidget)
	http.Handle("/public/", http.FileServer(http.FS(publicFS)))
	log.Fatal(http.ListenAndServe(":8080", nil))
}

// Uma função Handle para retornar o total amount das últimas 24h na moeda do usuário
func handleTotal(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	currency := r.URL.Query().Get("currency")
	if currency == "" {
		currency = base
	}

	totalBase, err := sumLast24h(ctx, base)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	total := totalBase
	// Se currency != EUR, chamo rates.Rate(EUR, currency)
	if currency != base {
		// Aqui faço uso da brincadeira com Circuit Braker caso o Rate esteja indisponível
		rate, src, err := rates.Rate(ctx, base, currency)
		if err != nil {
			// Se não houver cache, não converto e respondo em EUR, com X-Rate-Fallback: true.
			// Fallback: Rate indisponível, então devolvo X-Rate-Fallback true e
			// X-Rate-Source none no header
			w.Header().Set("X-Rate-Fallback", "true")
			w.Header().Set("X-Rate-Source", "none")
		} else {
			total = totalBase * rate
			// expõe de onde veio a taxa
			if src == fx.RateCache {
				w.Header().Set("X-Rate-Source", "cache")
			} else {
				w.Header().Set("X-Rate-Source", "live")
			}
		}

	}

	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"base":           base,
		"currency":       currency,
		"total_base_24h": round(totalBase),
		"total_24h":      round(total),
		"window_minutes": 1440,
	})
}

func sumLast24h(ctx context.Context, base string) (float64, error) {
	now := time.Now().UTC()
	end := now.Unix() / 60
	start := end - 1439 // Calculo o minuto inicial que é agora menos 1439 minutos

	// Pega os membros no range da base informada no currency
	members, err := rdb.ZRangeByScore(ctx, "mm:minutes:"+base, &redis.ZRangeBy{
		Min: strconv.FormatInt(start, 10),
		Max: strconv.FormatInt(end, 10),
	}).Result()
	if err != nil {
		return 0, err
	}
	if len(members) == 0 {
		return 0, nil
	}

	// Com todos os membros daquele range, monto uma pipeline pra buscar cada membro e somá-los
	// Pipeline GET das keys mm:minute:BASE:{member}
	pipe := rdb.Pipeline()
	transfersEvents := make([]*redis.StringCmd, 0, len(members))
	for _, m := range members {
		key := "mm:minute:" + base + ":" + m
		transfersEvents = append(transfersEvents, pipe.Get(ctx, key))
	}
	_, _ = pipe.Exec(ctx)

	var totalAmount float64
	for _, transfer := range transfersEvents {
		amount, err := transfer.Result()
		if err == nil {
			amountFloat, _ := strconv.ParseFloat(amount, 64)
			totalAmount += amountFloat
		}
	}
	return totalAmount, nil
}

func round(v float64) float64 { return math.Round(v*100) / 100 }

func getEnv(k, d string) string {
	v := os.Getenv(k)
	if v == "" {
		return d
	}
	return v
}

func handleWidget(w http.ResponseWriter, r *http.Request) {
	b, err := publicFS.ReadFile("public/widget.html")
	if err != nil {
		http.Error(w, "widget not found", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// HTML em si não precisa de cache forte; quem cacheia é o /total
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}
