package envelope

// Attachment travels inside the encrypted payload, base64-encoded by JSON.
type Attachment struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Data []byte `json:"data"`
}
