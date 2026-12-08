package envelope

import (
	"encoding/json"
	"strings"
	"testing"
)

// The largest allowed message (1 MB body, 5 files totalling 5 MB, longest
// names) must fit in MaxPayloadBytes, or Build would reject a legal message.
func TestMaxAttachmentsFitPayload(t *testing.T) {
	p := Payload{
		From: strings.Repeat("a", 320), To: strings.Repeat("b", 320),
		Subject: strings.Repeat("s", 998), Body: strings.Repeat("x", 1<<20),
	}
	for i := 0; i < 5; i++ {
		p.Attachments = append(p.Attachments, Attachment{
			Name: strings.Repeat("n", 255), Type: strings.Repeat("t", 100), Data: make([]byte, 1<<20),
		})
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) > MaxPayloadBytes {
		t.Fatalf("max message is %d bytes, MaxPayloadBytes is %d", len(raw), MaxPayloadBytes)
	}
}
