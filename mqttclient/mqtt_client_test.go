package mqttclient

import (
	"context"
	"testing"

	"api-devices/testutils"

	"github.com/google/uuid"
)

func TestSendValuesRejectsInvalidDeviceUUID(t *testing.T) {
	client := &Client{client: testutils.NewMockClient()}

	err := client.PublishCommand(context.Background(), "device/abc", []byte(`[]`))
	if err == nil {
		t.Fatal("expected invalid UUID error")
	}
}

func TestSendValuesAcceptsValidDeviceUUID(t *testing.T) {
	client := &Client{client: testutils.NewMockClient()}

	err := client.PublishCommand(context.Background(), uuid.NewString(), []byte(`[]`))
	if err != nil {
		t.Fatalf("expected valid UUID to publish: %v", err)
	}
}
