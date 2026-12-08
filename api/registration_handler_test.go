package api

import (
	"api-devices/api/register"
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestRegisterRejectsInvalidIdentityBeforeDatabase(t *testing.T) {
	client := &RegistrationHandler{logger: zap.NewNop().Sugar()}
	for _, tt := range []struct{ name, mac, model, manufacturer string }{
		{"invalid MAC", "AA-BB-CC-DD-EE-FF", "model", "maker"},
		{"short model", "AA:BB:CC:DD:EE:FF", "a", "maker"},
		{"long model", "AA:BB:CC:DD:EE:FF", strings.Repeat("a", 51), "maker"},
		{"short manufacturer", "AA:BB:CC:DD:EE:FF", "model", "ab"},
		{"long manufacturer", "AA:BB:CC:DD:EE:FF", "model", strings.Repeat("a", 51)},
		{"non ASCII", "AA:BB:CC:DD:EE:FF", "Modèle", "maker"},
		{"control character", "AA:BB:CC:DD:EE:FF", "model", "maker\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			response, err := client.Register(context.Background(), &register.RegisterRequest{
				DeviceUuid: uuid.NewString(), ProfileOwnerId: bson.NewObjectID().Hex(),
				Mac: tt.mac, Model: tt.model, Manufacturer: tt.manufacturer,
				Feature: &register.RegisterFeature{},
			})
			if response != nil || status.Code(err) != codes.InvalidArgument {
				t.Fatalf("expected InvalidArgument, got %v, %v", response, err)
			}
		})
	}
}

func TestRegisterRejectsMissingFeature(t *testing.T) {
	client := &RegistrationHandler{logger: zap.NewNop().Sugar()}

	response, err := client.Register(context.Background(), &register.RegisterRequest{})

	if response != nil {
		t.Fatal("expected nil response")
	}
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %v, want %v", status.Code(err), codes.InvalidArgument)
	}
}

func TestRegisterRejectsInvalidDeviceUUID(t *testing.T) {
	client := &RegistrationHandler{logger: zap.NewNop().Sugar()}

	response, err := client.Register(context.Background(), &register.RegisterRequest{
		DeviceUuid: "bad-device-uuid",
		Feature:    &register.RegisterFeature{},
	})

	if response != nil {
		t.Fatal("expected nil response")
	}
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %v, want %v", status.Code(err), codes.InvalidArgument)
	}
}

func TestRegisterRejectsInvalidProfileOwnerID(t *testing.T) {
	client := &RegistrationHandler{logger: zap.NewNop().Sugar()}

	response, err := client.Register(context.Background(), &register.RegisterRequest{
		DeviceUuid:     uuid.NewString(),
		ProfileOwnerId: "bad-profile-owner-id",
		Feature:        &register.RegisterFeature{},
	})

	if response != nil {
		t.Fatal("expected nil response")
	}
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %v, want %v", status.Code(err), codes.InvalidArgument)
	}
}

func TestRegisterReturnsInternalWhenEncryptionKeyIsMissing(t *testing.T) {
	t.Setenv("API_TOKEN_ENCRYPTION_KEY", "")
	client := &RegistrationHandler{logger: zap.NewNop().Sugar()}

	response, err := client.Register(context.Background(), &register.RegisterRequest{
		DeviceUuid:     uuid.NewString(),
		ProfileOwnerId: bson.NewObjectID().Hex(),
		Mac:            "aA:bb:CC:dd:EE:ff", Model: "model", Manufacturer: "maker",
		Feature: &register.RegisterFeature{},
	})

	if response != nil {
		t.Fatal("expected nil response")
	}
	if status.Code(err) != codes.Internal {
		t.Fatalf("code = %v, want %v", status.Code(err), codes.Internal)
	}
}

func TestRegisterReturnsInternalWhenHashSecretIsMissing(t *testing.T) {
	t.Setenv("API_TOKEN_ENCRYPTION_KEY", "12345678901234567890123456789012")
	t.Setenv("API_TOKEN_HASH_SECRET", "")
	client := &RegistrationHandler{logger: zap.NewNop().Sugar()}

	response, err := client.Register(context.Background(), &register.RegisterRequest{
		DeviceUuid:     uuid.NewString(),
		ProfileOwnerId: bson.NewObjectID().Hex(),
		Mac:            "aA:bb:CC:dd:EE:ff", Model: "model", Manufacturer: "maker",
		Feature: &register.RegisterFeature{},
	})

	if response != nil {
		t.Fatal("expected nil response")
	}
	if status.Code(err) != codes.Internal {
		t.Fatalf("code = %v, want %v", status.Code(err), codes.Internal)
	}
}
