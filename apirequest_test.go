package transbank_test

import (
	"testing"

	"github.com/laragopher/transbank"
)

func TestAPIRequestSerializesToJSON(t *testing.T) {
	request := transbank.APIRequest{Service: transbank.ServiceWebpay, Action: "create", Attributes: map[string]any{"amount": 100, "buy_order": "a"}}

	body, err := request.JSON()
	if err != nil || string(body) != `{"amount":100,"buy_order":"a"}` {
		t.Fatalf("JSON() = %s, %v", body, err)
	}
}

func TestAPIRequestGetReadsAnAttribute(t *testing.T) {
	request := transbank.APIRequest{Attributes: map[string]any{"amount": 100}}

	if value, ok := request.Get("amount"); !ok || value != 100 {
		t.Fatalf("Get(amount) = %v, %v", value, ok)
	}
}

func TestAPIRequestGetReportsAMissingKey(t *testing.T) {
	if value, ok := (transbank.APIRequest{Attributes: map[string]any{"a": 1}}).Get("b"); ok || value != nil {
		t.Fatalf("Get(b) = %v, %v", value, ok)
	}
	if _, ok := (transbank.APIRequest{}).Get("b"); ok {
		t.Fatal("Get on nil attributes found a key")
	}
}

func TestAPIRequestJSONIsNilWhenAttributesAreEmpty(t *testing.T) {
	for _, request := range []transbank.APIRequest{{}, {Attributes: map[string]any{}}} {
		if body, err := request.JSON(); body != nil || err != nil {
			t.Fatalf("JSON() = %s, %v", body, err)
		}
	}
}
