package whatsapp

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waCommon"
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

func TestPopulatedMessageFieldsListsPresentFields(t *testing.T) {
	got := populatedMessageFields(&waE2E.Message{
		AlbumMessage: &waE2E.AlbumMessage{},
	})
	if strings.Join(got, ",") != "albumMessage" {
		t.Fatalf("populated fields = %v, want [albumMessage]", got)
	}
	if got := populatedMessageFields(nil); len(got) != 0 {
		t.Fatalf("fields for nil message = %v, want none", got)
	}
}

func TestEventHandlerRecognizesImageWithDirectPathOnly(t *testing.T) {
	sender := types.NewJID("233324282937506", types.HiddenUserServer)
	client := &WhatsAppClient{
		updatesBufferSize:   10,
		forwardableMessages: make(map[string]*forwardableMessage),
	}
	client.EventHandler(&events.Message{
		Info: types.MessageInfo{
			ID: "direct-path-image",
			MessageSource: types.MessageSource{
				Sender: sender,
				Chat:   sender,
			},
		},
		Message: &waE2E.Message{
			ImageMessage: &waE2E.ImageMessage{
				DirectPath: proto.String("/media/image"),
				MediaKey:   []byte("media-key"),
			},
		},
	})

	received := client.GetReceivedMessages()
	if len(received) != 1 {
		t.Fatalf("received %d messages, want one image", len(received))
	}
	if received[0].MultimediaType != MultimediaImage {
		t.Fatalf("MultimediaType = %q, want image", received[0].MultimediaType)
	}
	content := client.GetMessageContent("direct-path-image")
	if content == nil || content.Type != "image" {
		t.Fatalf("message content = %+v, want image", content)
	}
}

func TestForwardableMessageBuildsImageWithDirectPathOnly(t *testing.T) {
	fm := &forwardableMessage{
		imageDirectPath: "/media/image",
		imageMediaKey:   []byte("media-key"),
	}

	for name, message := range map[string]*waE2E.Message{
		"chat":       fm.buildMessage(),
		"newsletter": fm.buildNewsletterMessage(),
	} {
		if message == nil || message.GetImageMessage() == nil {
			t.Errorf("%s message = %v, want image message", name, message)
			continue
		}
		if message.GetImageMessage().GetDirectPath() != "/media/image" {
			t.Errorf("%s direct path = %q, want /media/image",
				name, message.GetImageMessage().GetDirectPath())
		}
	}
}

func TestEventHandlerIncludesAlbumMetadata(t *testing.T) {
	sender := types.NewJID("233324282937506", types.HiddenUserServer)
	client := &WhatsAppClient{
		updatesBufferSize:   10,
		forwardableMessages: make(map[string]*forwardableMessage),
	}

	client.EventHandler(&events.Message{
		Info: types.MessageInfo{
			ID: "album-root",
			MessageSource: types.MessageSource{
				Sender: sender,
				Chat:   sender,
			},
		},
		Message: &waE2E.Message{
			AlbumMessage: &waE2E.AlbumMessage{
				ExpectedImageCount: proto.Uint32(3),
			},
		},
	})

	received := client.GetReceivedMessages()
	if len(received) != 1 {
		t.Fatalf("received %d album markers, want 1", len(received))
	}
	if received[0].AlbumID != "album-root" {
		t.Errorf("AlbumID = %q, want album-root", received[0].AlbumID)
	}
	if received[0].AlbumExpectedImages != 3 {
		t.Errorf("AlbumExpectedImages = %d, want 3", received[0].AlbumExpectedImages)
	}

	payload, err := json.Marshal(received[0])
	if err != nil {
		t.Fatalf("marshal inbox message: %v", err)
	}
	if !strings.Contains(string(payload), `"album_id":"album-root"`) {
		t.Errorf("inbox JSON %s does not contain album_id", payload)
	}
	if !strings.Contains(string(payload), `"album_expected_images":3`) {
		t.Errorf("inbox JSON %s does not contain album_expected_images", payload)
	}
}

func TestEventHandlerAssociatesAlbumChildImage(t *testing.T) {
	sender := types.NewJID("233324282937506", types.HiddenUserServer)
	for _, associationOnChild := range []bool{false, true} {
		client := &WhatsAppClient{
			updatesBufferSize:   10,
			forwardableMessages: make(map[string]*forwardableMessage),
		}
		child := &waE2E.Message{
			ImageMessage: &waE2E.ImageMessage{
				URL: proto.String("https://example.com/album-photo.jpg"),
			},
		}
		association := &waE2E.MessageContextInfo{
			MessageAssociation: &waE2E.MessageAssociation{
				AssociationType: waE2E.MessageAssociation_MEDIA_ALBUM.Enum(),
				ParentMessageKey: &waCommon.MessageKey{
					ID: proto.String("album-root"),
				},
			},
		}
		eventMessage := &waE2E.Message{
			AssociatedChildMessage: &waE2E.FutureProofMessage{Message: child},
		}
		if associationOnChild {
			child.MessageContextInfo = association
		} else {
			eventMessage.MessageContextInfo = association
		}

		client.EventHandler(&events.Message{
			Info: types.MessageInfo{
				ID: "album-photo-1",
				MessageSource: types.MessageSource{
					Sender: sender,
					Chat:   sender,
				},
			},
			Message: eventMessage,
		})

		received := client.GetReceivedMessages()
		if len(received) != 1 {
			t.Fatalf("associationOnChild=%t: received %d messages, want 1", associationOnChild, len(received))
		}
		if received[0].ID != "album-photo-1" || received[0].AlbumID != "album-root" {
			t.Errorf("associationOnChild=%t: received ID/AlbumID = %q/%q, want album-photo-1/album-root",
				associationOnChild, received[0].ID, received[0].AlbumID)
		}
		if received[0].MultimediaType != MultimediaImage {
			t.Errorf("associationOnChild=%t: MultimediaType = %q, want image",
				associationOnChild, received[0].MultimediaType)
		}
	}
}

func TestEventHandlerIgnoresNonAlbumAssociation(t *testing.T) {
	sender := types.NewJID("233324282937506", types.HiddenUserServer)
	client := &WhatsAppClient{
		updatesBufferSize:   10,
		forwardableMessages: make(map[string]*forwardableMessage),
	}

	client.EventHandler(&events.Message{
		Info: types.MessageInfo{
			ID: "unrelated-child",
			MessageSource: types.MessageSource{
				Sender: sender,
				Chat:   sender,
			},
		},
		Message: &waE2E.Message{
			MessageContextInfo: &waE2E.MessageContextInfo{
				MessageAssociation: &waE2E.MessageAssociation{
					AssociationType: waE2E.MessageAssociation_BOT_PLUGIN.Enum(),
					ParentMessageKey: &waCommon.MessageKey{
						ID: proto.String("not-an-album"),
					},
				},
			},
			ImageMessage: &waE2E.ImageMessage{
				URL: proto.String("https://example.com/unrelated.jpg"),
			},
		},
	})

	received := client.GetReceivedMessages()
	if len(received) != 1 {
		t.Fatalf("received %d associated messages, want 1", len(received))
	}
	if received[0].AlbumID != "" || received[0].AlbumExpectedImages != 0 {
		t.Errorf("non-album association yielded album metadata %q/%d, want empty/0",
			received[0].AlbumID, received[0].AlbumExpectedImages)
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

func TestEventHandlerKeepsDistinctSelfSentAlbumPhotosWithoutCaptions(t *testing.T) {
	sender := types.NewJID("233324282937506", types.HiddenUserServer)
	client := &WhatsAppClient{
		updatesBufferSize:   20,
		forwardableMessages: make(map[string]*forwardableMessage),
		recentSelf:          make(map[string]time.Time),
	}

	for i := 1; i <= 10; i++ {
		client.EventHandler(&events.Message{
			Info: types.MessageInfo{
				ID: fmt.Sprintf("album-photo-%d", i),
				MessageSource: types.MessageSource{
					Sender:   sender,
					Chat:     sender,
					IsFromMe: true,
				},
			},
			Message: &waE2E.Message{
				ImageMessage: &waE2E.ImageMessage{
					URL: proto.String(fmt.Sprintf("https://example.com/%d.jpg", i)),
				},
			},
		})
	}

	received := client.GetReceivedMessages()
	if len(received) != 10 {
		t.Fatalf("received %d self-sent album photos, want 10 distinct images", len(received))
	}
	for i, msg := range received {
		if msg.ID != fmt.Sprintf("album-photo-%d", i+1) {
			t.Errorf("received[%d].ID = %q, want album-photo-%d", i, msg.ID, i+1)
		}
		if msg.MultimediaType != MultimediaImage {
			t.Errorf("received[%d].MultimediaType = %q, want image", i, msg.MultimediaType)
		}
	}
}
