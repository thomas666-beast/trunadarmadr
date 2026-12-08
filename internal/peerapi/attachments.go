package peerapi

import (
	"trunadarmadr/internal/envelope"
	"trunadarmadr/internal/store"
)

func toEnvelopeAttachments(in []store.Attachment) []envelope.Attachment {
	if len(in) == 0 {
		return nil
	}
	out := make([]envelope.Attachment, len(in))
	for i, a := range in {
		out[i] = envelope.Attachment{Name: a.Filename, Type: a.ContentType, Data: a.Data}
	}
	return out
}

func fromEnvelopeAttachments(in []envelope.Attachment) []store.Attachment {
	if len(in) == 0 {
		return nil
	}
	out := make([]store.Attachment, len(in))
	for i, a := range in {
		out[i] = store.Attachment{Filename: a.Name, ContentType: a.Type, Data: a.Data}
	}
	return out
}
