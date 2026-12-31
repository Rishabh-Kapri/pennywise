package otelSDK

// RecordsText reports whether traces may hold what models were sent and
// answered, whatever it is (LANGFUSE_RECORD_TEXT).
func RecordsText(tel TelemetryProvider) bool {
	t, ok := tel.(interface{ RecordsText() bool })
	return ok && t.RecordsText()
}

func (t *Telemetry) RecordsText() bool { return t.cfg.RecordText }
