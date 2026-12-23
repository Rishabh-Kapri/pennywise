package model

// AssetValuation is what an asset was worth on a day. MoneyIn is the net amount
// moved in by then; Change is what the value did since the previous valuation,
// leaving money moved in or out aside.
type AssetValuation struct {
	AsOf    string  `json:"asOf"`
	Value   float64 `json:"value"`
	MoneyIn float64 `json:"moneyIn"`
	Change  float64 `json:"change"`
}
