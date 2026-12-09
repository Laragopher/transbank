package transbank

import "encoding/json"

// APIRequest describes a call to Transbank: the service, the action and the
// JSON body. It travels in the events and in the [*Error] of a failed call.
type APIRequest struct {
	// Service is the Transbank product the call goes to.
	Service Service
	// Action is create, commit, status, refund or capture for Webpay, and
	// register, confirm, delete, commit, status, refund or capture for
	// Oneclick.
	Action string
	// Attributes is the JSON body. It is nil for reads.
	Attributes map[string]any
}

// Get returns the attribute with the given key, and whether it exists.
func (r APIRequest) Get(key string) (any, bool) {
	value, ok := r.Attributes[key]

	return value, ok
}

// JSON returns the attributes encoded as JSON, or nil and no error when there
// are no attributes.
func (r APIRequest) JSON() ([]byte, error) {
	if len(r.Attributes) == 0 {
		return nil, nil
	}

	return json.Marshal(r.Attributes)
}
