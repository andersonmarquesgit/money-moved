# Money Moved 24h: Vitrine de Confiança com Go, Redis (Streams/ZSET) e Circuit Breaker

[![Go](https://img.shields.io/badge/Go-1.20%2B-blue)](https://golang.org)
[![Redis](https://img.shields.io/badge/Redis-Streams%20%2B%20ZSET-red)](https://redis.io)
[![Docker](https://img.shields.io/badge/Docker-Compose-2496ED)](https://www.docker.com/)
[![License](https://img.shields.io/badge/license-MIT-green)](LICENSE)

Projeto *event-driven* que totaliza, em **quase tempo real**, o dinheiro movimentado nas **últimas 24h**.  
Agrega tudo em **moeda base (EUR)**, **converte na leitura** para a moeda do visitante e permanece útil sob falhas do serviço de câmbio (FX) via **Circuit Breaker + cache**. Inclui um **widget** público e estilizado.

---

## Tecnologias Utilizadas

- **Golang**: serviços leves e rápidos.
- **Redis**:
    - **Streams**: ingestão de eventos desacoplada.
    - **Strings + TTL**: buckets por **minuto**.
    - **Sorted Set (ZSET)**: índice de minutos (janela de 24h).
- **Docker Compose**: suba tudo localmente.
- **gobreaker**: Circuit Breaker no cliente de FX.
- **HTML/CSS/JS**: widget público com trend mockado.

---

## Arquitetura

- **transfer-simulator**: gera eventos de transferências e faz `XADD` no Stream `transfers`.
- **money-moved-service**: consome via **Consumer Group `mm`**, deduplica, converte `target→EUR` (FX), agrega por minuto (`INCRBYFLOAT`) e indexa minuto no ZSET.
- **api-service**: soma os últimos **1440** minutos e, se necessário, converte `EUR→{currency}` (FX). Serve também o **/widget**.
- **rate-service**: serviço de FX **mockado** (tabela fixa) + falhas randômicas (para demonstrar o breaker).
- **redis**: único datastore da demo.

---

## Exemplo da Estrutura de Diretórios

```bash
money-moved/
├── cmd/
│   ├── api-service/
│   │   ├── main.go
│   │   └── public/
│   │       └── widget.html          # servido com go:embed
│   ├── money-moved-service/
│   │   └── main.go
│   ├── rate-service/
│   │   └── main.go                  # FX mock + falhas aleatórias
│   └── transfer-simulator/
│       └── main.go                  # POST /simulate
├── internal/
│   ├── fx/
│   │   └── client.go                # gobreaker + cache em memória
│   └── model/
│       └── event.go                 # TransferEvent
├── docker-compose.yml
├── Dockerfile.*                     # um por serviço
├── go.mod / go.sum
└── README.md
```

## Execução do Projeto
### Subir (build + run)
```bash
docker compose up --build
```
### Subir sem rebuild
```bash
docker compose up --build
```
### Parar tudo
```bash
docker compose down
```

## URLs Importantes
| Serviço        | URL                                                             |
|----------------|-----------------------------------------------------------------|
| Widget público | http://localhost:8080/widget                                    |
| Widget (BRL)   | http://localhost:8080/widget?currency=BRL                       |
| API total      | GET http://localhost:8080/total?currency=BRL&include_trend=1    |
| FX mock	GET    | GET http://localhost:8082/rate?from=EUR&to=BRL                  |
| Simulation     | POST http://localhost:8081/simulate?count=100&spread_minutes=60 |



## Como Funciona (resumo)

### Ingestão:
- transfer-simulator: Adiciona transfers
- money-moved-service: Consumer Group "mm"

### Leitura:
- api-service: Lista membros mm:minutes:EUR, usa pipeline GET dos minutos, soma todos amounts
e calcula total com base no rate
	



