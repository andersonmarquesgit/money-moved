// cmd/rate-service/main.go
package main

import (
	"encoding/json"
	"math/rand"
	"net/http"
	"os"
	"time"
)

func main() {
	rand.Seed(time.Now().UnixNano())
	http.HandleFunc("/rate", func(w http.ResponseWriter, r *http.Request) {
		from := r.URL.Query().Get("from")
		to := r.URL.Query().Get("to")

		// Gerei 30% de falha para demonstrar o breaker, podemos aumentar ou zerar para simular
		if rand.Float64() < 0.3 {
			http.Error(w, "random fail", 500)
			return
		}

		rate := mockRate(from, to)
		_ = json.NewEncoder(w).Encode(map[string]any{"rate": rate})
	})
	port := ":" + get("PORT", "8082")
	http.ListenAndServe(port, nil)
}

func mockRate(from, to string) float64 {
	// Criei algumas taxas simples e fixas só para demonstrar
	table := map[string]float64{
		"EUR:BRL": 6.0, "BRL:EUR": 1.0 / 6.0,
		"EUR:USD": 1.1, "USD:EUR": 1 / 1.1,
		"USD:BRL": 5.4, "BRL:USD": 1 / 5.4,
		"EUR:EUR": 1.0, "USD:USD": 1.0, "BRL:BRL": 1.0,
	}
	if v, ok := table[from+":"+to]; ok {
		return v
	}
	return 1.0
}

func get(k, d string) string {
	v := os.Getenv(k)
	if v == "" {
		return d
	}
	return v
}
