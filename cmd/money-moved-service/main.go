// cmd/money-moved-service/main.go
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"money-moved/internal/fx"
	"money-moved/internal/model"

	"github.com/redis/go-redis/v9"
)

var (
	rdb   *redis.Client
	base  string
	rates *fx.Client
)

func main() {
	// Cria um novo Redis Client
	rdb = redis.NewClient(&redis.Options{
		Addr: getEnv("REDIS_ADDR", "localhost:6379"),
	})
	base = getEnv("BASE_CURRENCY", "EUR")
	rates = fx.NewClient(getEnv("RATE_URL", "http://localhost:8082"))

	// Cria um Consumer Group
	ctx := context.Background()
	stream := "transfers"
	group := "mm"
	_ = rdb.XGroupCreateMkStream(ctx, stream, group, "$").Err()

	for {
		// Leitura do lote
		res, err := rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group:    group,
			Consumer: "mm-1",
			Streams:  []string{stream, ">"},
			Count:    100,
			Block:    2 * time.Second,
		}).Result()
		if err != nil && err != redis.Nil {
			log.Printf("xreadgroup error: %v", err)
			continue
		}
		if len(res) == 0 {
			continue
		}

		for _, s := range res {
			for _, msg := range s.Messages {
				if err := handle(ctx, msg); err != nil {
					log.Printf("handle error: %v", err)
					// nao ACK para reprocessar
				} else {
					// ACK
					_ = rdb.XAck(ctx, stream, group, msg.ID).Err()
				}
			}
		}
	}
}

// Uma função Handle para processar os eventos de transferências
func handle(ctx context.Context, msg redis.XMessage) error {
	m := msg.Values

	ev := model.TransferEvent{
		EventID:        s(m, "event_id"),
		SourceCurrency: s(m, "source_currency"),
		TargetCurrency: s(m, "target_currency"),
	}

	var err error
	if ev.SourceAmount, err = f64(m, "source_amount"); err != nil {
		return fmt.Errorf("parse source_amount: %w", err)
	}
	if ev.TargetAmount, err = f64(m, "target_amount"); err != nil {
		return fmt.Errorf("parse target_amount: %w", err)
	}
	if ev.TsUnix, err = i64(m, "ts_unix"); err != nil {
		return fmt.Errorf("parse ts_unix: %w", err)
	}

	// Tratando dedup, ou seja, duplicações
	if ok, _ := rdb.SetNX(ctx, "mm:dedup:"+ev.EventID, "1", 26*time.Hour).Result(); !ok {
		return nil // Duplicado, então ignoro, mas mantenho no cache pra análise
	}

	// Converte o amount base da moeda
	amtBase, err := convertToBase(ctx, ev.TargetCurrency, ev.TargetAmount)
	if err != nil {
		// Fallback falhou e sem cache:
		// Aqui podemos ter duas opções: Mandar para DLQ ou um NACK (não ack)
		return err
	}

	t := time.Unix(ev.TsUnix, 0).UTC()
	minKey := minuteKey(base, t)
	// Soma o minuto
	if err := rdb.IncrByFloat(ctx, minKey, amtBase).Err(); err != nil {
		return err
	}
	_ = rdb.Expire(ctx, minKey, 26*time.Hour).Err()

	// Indexa o minuto no ZSET
	epochMinute := t.Unix() / 60
	_ = rdb.ZAdd(ctx, "mm:minutes:"+base,
		redis.Z{Score: float64(epochMinute), Member: keyMinuteMember(t)}).Err()

	return nil
}

// Função para ajudar na conversão do amount base
func convertToBase(ctx context.Context, from string, amount float64) (float64, error) {
	if from == base {
		return amount, nil
	}

	// Faço a busca no Rate
	r, _, err := rates.Rate(ctx, from, base)
	if err != nil {
		return 0, err
	}
	return amount * r, nil
}

func s(m map[string]interface{}, k string) string {
	if v, ok := m[k]; ok && v != nil {
		return fmt.Sprint(v)
	}
	return ""
}

func f64(m map[string]interface{}, k string) (float64, error) {
	sv := s(m, k)
	if sv == "" {
		return 0, fmt.Errorf("missing %s", k)
	}
	x, err := strconv.ParseFloat(sv, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s=%q: %w", k, sv, err)
	}
	return x, nil
}

func i64(m map[string]interface{}, k string) (int64, error) {
	sv := s(m, k)
	if sv == "" {
		return 0, fmt.Errorf("missing %s", k)
	}
	x, err := strconv.ParseInt(sv, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s=%q: %w", k, sv, err)
	}
	return x, nil
}

// Algumas funções para ajudar na formatação do tempo e key
func minuteKey(base string, t time.Time) string {
	return "mm:minute:" + base + ":" + t.Format("200601021504")
}
func keyMinuteMember(t time.Time) string {
	return t.Format("200601021504")
}

// Pra ajudar na busca de variáveis de ambiente
func getEnv(k, d string) string {
	v := os.Getenv(k)
	if v == "" {
		return d
	}
	return v
}
