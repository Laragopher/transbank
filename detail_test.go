package transbank_test

import (
	"testing"

	"github.com/laragopher/transbank"
)

func TestDetailMapOmitsInstallmentsWhenZero(t *testing.T) {
	got := transbank.Detail{CommerceCode: "c", BuyOrder: "o", Amount: 1000}.Map()

	if _, ok := got["installments_number"]; ok || len(got) != 3 {
		t.Fatalf("got %v", got)
	}
	if got["commerce_code"] != "c" || got["buy_order"] != "o" || got["amount"] != int64(1000) {
		t.Fatalf("got %v", got)
	}
}

func TestDetailMapUsesTheSettledInstallmentsKey(t *testing.T) {
	got := transbank.Detail{CommerceCode: "c", BuyOrder: "o", Amount: 1000, Installments: 3}.Map()

	if got["installments_number"] != 3 {
		t.Fatalf("got %v", got)
	}
	if _, ok := got["installments"]; ok {
		t.Fatal("the PHP key installments must not be sent")
	}
}
