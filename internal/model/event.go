package model

type TransferEvent struct {
	EventID        string  `json:"event_id"`
	SourceCurrency string  `json:"source_currency"`
	TargetCurrency string  `json:"target_currency"`
	SourceAmount   float64 `json:"source_amount"`
	TargetAmount   float64 `json:"target_amount"`
	TsUnix         int64   `json:"ts_unix"` // seconds
}
