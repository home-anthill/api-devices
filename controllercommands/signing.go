package controllercommands

import (
	"api-devices/models"
	"api-devices/utils"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

const commandNonceBytes = 16

// signedFeature represents the MQTT payload for a device feature value update.
type signedFeature struct {
	// device info
	DeviceUUID string `json:"deviceUuid"`
	Mac        string `json:"mac"`
	Model      string `json:"model"`
	// feature info
	FeatureUUID string         `json:"featureUuid"`
	FeatureName string         `json:"featureName"`
	Timestamp   int64          `json:"timestamp"`
	Nonce       string         `json:"nonce"`
	Signature   string         `json:"signature"`
	Payload     featurePayload `json:"payload"`
}

// featurePayload carries the value inside a signed feature.
type featurePayload struct {
	Value float32 `json:"value"`
}

// randomHex returns cryptographically random bytes encoded as hexadecimal.
func randomHex(byteLen int) (string, error) {
	bytes := make([]byte, byteLen)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}
	return hex.EncodeToString(bytes), nil
}

// hmacSha256Hex computes a hexadecimal HMAC-SHA256 signature.
func hmacSha256Hex(key, message string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(message))
	return hex.EncodeToString(mac.Sum(nil))
}

// signCommand signs one requested value using the registered controller token.
func signCommand(controller models.Controller, value float32, timestamp int64, nonce string) (signedFeature, error) {
	apiToken, err := controllerAPIToken(controller)
	if err != nil {
		return signedFeature{}, err
	}
	payload := featurePayload{Value: value}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return signedFeature{}, fmt.Errorf("marshal command payload: %w", err)
	}
	signedPayload := fmt.Sprintf("%s\n%s\n%s\n%s\n%s\n%d\n%s\n%s",
		controller.DeviceUUID,
		controller.Mac,
		controller.Model,
		controller.FeatureUUID,
		controller.FeatureName,
		timestamp,
		nonce,
		string(payloadJSON),
	)

	return signedFeature{
		DeviceUUID:  controller.DeviceUUID,
		Mac:         controller.Mac,
		Model:       controller.Model,
		FeatureUUID: controller.FeatureUUID,
		FeatureName: controller.FeatureName,
		Timestamp:   timestamp,
		Nonce:       nonce,
		Signature:   hmacSha256Hex(apiToken, signedPayload),
		Payload:     payload,
	}, nil
}

// controllerAPIToken decrypts the token stored for a controller.
func controllerAPIToken(controller models.Controller) (string, error) {
	if controller.APITokenEncrypted != "" {
		return utils.DecryptAPIToken(controller.APITokenEncrypted)
	}
	return "", fmt.Errorf("controller has no usable api token")
}

// encodeCommand signs and encodes the MQTT envelope for a command batch.
func encodeCommand(record models.ControllerCommand, apiToken string, batch []byte) ([]byte, error) {
	signingInput := fmt.Sprintf("controller-command\n%s\n%s\n%d\n%s",
		record.DeviceUUID, record.ID, record.ExpiresAt.Unix(), batch)
	return json.Marshal(struct {
		CommandID string `json:"commandId"`
		ExpiresAt int64  `json:"expiresAt"`
		Batch     string `json:"batch"`
		Signature string `json:"signature"`
	}{
		record.ID, record.ExpiresAt.Unix(), string(batch), hmacSha256Hex(apiToken, signingInput),
	})
}

// verify checks the reply signature without altering the signed result bytes.
func (reply acknowledgment) verify(key string) bool {
	signed := fmt.Sprintf("controller-ack\n%s\n%s\n%d\n%s",
		reply.DeviceUUID, reply.CommandID, reply.Timestamp, reply.Result)
	return hmac.Equal([]byte(reply.Signature), []byte(hmacSha256Hex(key, signed)))
}
