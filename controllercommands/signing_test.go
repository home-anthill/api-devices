package controllercommands

import (
	"api-devices/models"
	"api-devices/utils"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"
)

// TestRandomHexReturnsRequestedByteLength checks the encoded length of a random nonce.
func TestRandomHexReturnsRequestedByteLength(t *testing.T) {
	got, err := randomHex(16)
	if err != nil {
		t.Fatalf("random hex: %v", err)
	}
	if len(got) != 32 {
		t.Fatalf("hex length = %d, want 32", len(got))
	}
}

// TestControllerAPITokenRejectsMissingToken checks the error for an empty stored token.
func TestControllerAPITokenRejectsMissingToken(t *testing.T) {
	_, err := controllerAPIToken(models.Controller{})
	if err == nil {
		t.Fatal("expected missing token error")
	}
}

// TestSignCommandBuildsSignedPayload checks the signature and value in a signed command.
func TestSignCommandBuildsSignedPayload(t *testing.T) {
	t.Setenv("API_TOKEN_ENCRYPTION_KEY", "12345678901234567890123456789012")

	encryptedToken, err := utils.EncryptAPIToken("api-token")
	if err != nil {
		t.Fatalf("encrypt api token: %v", err)
	}
	controller := models.Controller{
		APITokenEncrypted: encryptedToken,
		DeviceUUID:        uuid.NewString(),
		Mac:               "11:22:33:44:55:66",
		Model:             "thermostat",
		FeatureUUID:       uuid.NewString(),
		FeatureName:       "setpoint",
	}

	command, err := signCommand(controller, 21.5, 123, "nonce")
	if err != nil {
		t.Fatalf("sign command: %v", err)
	}

	payloadJSON, err := json.Marshal(featurePayload{Value: 21.5})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	signedPayload := fmt.Sprintf("%s\n%s\n%s\n%s\n%s\n%d\n%s\n%s",
		controller.DeviceUUID,
		controller.Mac,
		controller.Model,
		controller.FeatureUUID,
		controller.FeatureName,
		int64(123),
		"nonce",
		string(payloadJSON),
	)
	wantSignature := hmacSha256Hex("api-token", signedPayload)

	if command.Signature != wantSignature {
		t.Fatalf("signature = %q, want %q", command.Signature, wantSignature)
	}
	if command.Payload.Value != 21.5 {
		t.Fatalf("payload value = %v, want 21.5", command.Payload.Value)
	}
}

// TestSignCommandRejectsControllerWithoutToken checks that signing fails without a stored token.
func TestSignCommandRejectsControllerWithoutToken(t *testing.T) {
	_, err := signCommand(models.Controller{}, 1, 123, "nonce")
	if err == nil {
		t.Fatal("expected missing token error")
	}
}

// TestSignCommandRejectsInvalidEncryptedToken checks that signing fails when decryption fails.
func TestSignCommandRejectsInvalidEncryptedToken(t *testing.T) {
	t.Setenv("API_TOKEN_ENCRYPTION_KEY", "12345678901234567890123456789012")

	_, err := signCommand(models.Controller{APITokenEncrypted: "%"}, 1, 123, "nonce")
	if err == nil {
		t.Fatal("expected decrypt token error")
	}
}
