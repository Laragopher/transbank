package transbank

// Detail is one purchase of a Oneclick charge, made on a child commerce.
type Detail struct {
	// CommerceCode is the child commerce code.
	CommerceCode string
	// BuyOrder is the buy order of this purchase.
	BuyOrder string
	// Amount is the amount in Chilean pesos.
	Amount int64
	// Installments is the number of installments. It is left out of the body
	// when it is 0.
	Installments int
}

// Map returns the detail as the JSON object Transbank expects.
func (d Detail) Map() map[string]any {
	body := map[string]any{
		"commerce_code": d.CommerceCode,
		"buy_order":     d.BuyOrder,
		"amount":        d.Amount,
	}

	if d.Installments != 0 {
		body["installments_number"] = d.Installments
	}

	return body
}
