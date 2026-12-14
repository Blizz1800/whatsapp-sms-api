package whatsapp

import (
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func TestGetMessageFieldsExtractsAlbumChildImage(t *testing.T) {
	event := &events.Message{
		Message: &waE2E.Message{
			AssociatedChildMessage: &waE2E.FutureProofMessage{
				Message: &waE2E.Message{
					ImageMessage: &waE2E.ImageMessage{
						URL:     proto.String("https://example.com/photo.jpg"),
						Caption: proto.String("album caption"),
					},
				},
			},
		},
	}

	text, fm := getMessageFields(event)
	if fm == nil {
		t.Fatal("expected album child image to be forwardable")
	}
	if fm.imageURL != "https://example.com/photo.jpg" {
		t.Fatalf("image URL = %q, want album child image URL", fm.imageURL)
	}
	if text != "album caption" {
		t.Fatalf("text = %q, want image caption", text)
	}
	if fm.imageCaption != "album caption" {
		t.Fatalf("image caption = %q, want album caption", fm.imageCaption)
	}
}

func TestEventHandlerStoresEachAlbumChildImageSeparately(t *testing.T) {
	sender := types.NewJID("233324282937506", types.HiddenUserServer)
	client := &WhatsAppClient{
		updatesBufferSize:   10,
		forwardableMessages: make(map[string]*forwardableMessage),
	}

	for _, image := range []struct {
		id      string
		url     string
		caption string
	}{
		{id: "album-photo-1", url: "https://example.com/1.jpg", caption: "album caption"},
		{id: "album-photo-2", url: "https://example.com/2.jpg"},
	} {
		client.EventHandler(&events.Message{
			Info: types.MessageInfo{
				ID: image.id,
				MessageSource: types.MessageSource{
					Sender: sender,
					Chat:   sender,
				},
			},
			Message: &waE2E.Message{
				AssociatedChildMessage: &waE2E.FutureProofMessage{
					Message: &waE2E.Message{
						ImageMessage: &waE2E.ImageMessage{
							URL:     proto.String(image.url),
							Caption: proto.String(image.caption),
						},
					},
				},
			},
		})
	}

	received := client.GetReceivedMessages()
	if len(received) != 2 {
		t.Fatalf("received %d album messages, want 2", len(received))
	}
	for i, want := range []struct {
		id      string
		url     string
		caption string
	}{
		{id: "album-photo-1", url: "https://example.com/1.jpg", caption: "album caption"},
		{id: "album-photo-2", url: "https://example.com/2.jpg"},
	} {
		if received[i].ID != want.id {
			t.Errorf("received[%d].ID = %q, want %q", i, received[i].ID, want.id)
		}
		if received[i].MultimediaType != MultimediaImage {
			t.Errorf("received[%d].MultimediaType = %q, want image", i, received[i].MultimediaType)
		}
		if received[i].Text != want.caption {
			t.Errorf("received[%d].Text = %q, want %q", i, received[i].Text, want.caption)
		}
		if fm := client.forwardableMessages[want.id]; fm == nil || fm.imageURL != want.url {
			t.Errorf("forwardable message %q has image URL %v, want %q", want.id, fm, want.url)
		}
	}
}
