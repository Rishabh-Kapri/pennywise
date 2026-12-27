package utils

// FillCarryForward gives month the value of the latest month at or before
// it, when month has none: a balance carries forward, never back. With no
// earlier month it is left unset.
func FillCarryForward(values map[string]float64, month string) map[string]float64 {
	if _, exists := values[month]; exists {
		return values
	}
	latest := ""
	for k := range values {
		if k <= month && k > latest {
			latest = k
		}
	}
	if latest != "" {
		values[month] = values[latest]
	}
	return values
}
