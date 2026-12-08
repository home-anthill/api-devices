package api

import (
	devicepb "api-devices/api/device"
	"api-devices/controllercommands"
	"context"
	"math"
	"testing"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func newValidationHandler() *DeviceHandler {
	logger := zap.NewNop().Sugar()
	commands := controllercommands.New(logger, nil, nil, nil, 0)
	return NewDeviceHandler(logger, nil, commands)
}

func TestSetValuesRejectsNonFiniteValues(t *testing.T) {
	for _, feature := range []string{"mode", "setpoint"} {
		for _, value := range []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
			client := newValidationHandler()
			response, err := client.SetValues(context.Background(), &devicepb.SetValuesRequest{
				DeviceUuid:    uuid.NewString(),
				FeatureValues: []*devicepb.SetValueRequest{{FeatureName: feature, Value: value}},
			})
			if response != nil || status.Code(err) != codes.InvalidArgument {
				t.Fatalf("%s=%v: response=%v, err=%v; want InvalidArgument", feature, value, response, err)
			}
		}
	}
}

func TestSetValuesDoesNotApplyGlobalModeEnumeration(t *testing.T) {
	// A finite mode must reach identity/authentication checks, regardless of its
	// numeric value. Only the registered feature specification defines its range.
	t.Setenv("API_TOKEN_HASH_SECRET", "")
	for _, value := range []float32{0, 1, 2, 3, 4} {
		client := newValidationHandler()
		response, err := client.SetValues(context.Background(), &devicepb.SetValuesRequest{
			DeviceUuid: uuid.NewString(), Mac: "AA:BB:CC:DD:EE:FF",
			FeatureValues: []*devicepb.SetValueRequest{{FeatureName: "mode", Value: value}},
		})
		if response != nil || status.Code(err) != codes.Internal {
			t.Fatalf("mode=%v: response=%v, err=%v; want authentication configuration error", value, response, err)
		}
	}
}

func TestGetValueRejectsInvalidDeviceUUID(t *testing.T) {
	client := newValidationHandler()

	response, err := client.GetValue(context.Background(), &devicepb.GetValueRequest{
		DeviceUuid: "bad-device-uuid",
	})

	if response != nil {
		t.Fatal("expected nil response")
	}
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %v, want %v", status.Code(err), codes.InvalidArgument)
	}
}

func TestGetValueReturnsInternalWhenHashSecretIsMissing(t *testing.T) {
	t.Setenv("API_TOKEN_HASH_SECRET", "")
	client := newValidationHandler()

	response, err := client.GetValue(context.Background(), &devicepb.GetValueRequest{
		DeviceUuid: uuid.NewString(),
		Mac:        "aA:bb:CC:dd:EE:ff",
	})

	if response != nil {
		t.Fatal("expected nil response")
	}
	if status.Code(err) != codes.Internal {
		t.Fatalf("code = %v, want %v", status.Code(err), codes.Internal)
	}
}

func TestSetValuesRejectsInvalidDeviceUUID(t *testing.T) {
	client := newValidationHandler()

	response, err := client.SetValues(context.Background(), &devicepb.SetValuesRequest{
		DeviceUuid: "bad-device-uuid",
	})

	if response != nil {
		t.Fatal("expected nil response")
	}
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %v, want %v", status.Code(err), codes.InvalidArgument)
	}
}

func TestDeleteValueRejectsInvalidDeviceUUID(t *testing.T) {
	client := newValidationHandler()

	response, err := client.DeleteValue(context.Background(), &devicepb.DeleteValueRequest{
		DeviceUuid: "bad-device-uuid",
	})

	if response != nil {
		t.Fatal("expected nil response")
	}
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %v, want %v", status.Code(err), codes.InvalidArgument)
	}
}

func TestDeleteValueRejectsInvalidFeatureUUID(t *testing.T) {
	client := newValidationHandler()

	response, err := client.DeleteValue(context.Background(), &devicepb.DeleteValueRequest{
		DeviceUuid:  uuid.NewString(),
		FeatureUuid: "bad-feature-uuid",
	})

	if response != nil {
		t.Fatal("expected nil response")
	}
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %v, want %v", status.Code(err), codes.InvalidArgument)
	}
}

func TestSetValuesRejectsTooManyFeatureValues(t *testing.T) {
	client := newValidationHandler()
	features := make([]*devicepb.SetValueRequest, 101)
	for i := range features {
		features[i] = &devicepb.SetValueRequest{FeatureUuid: bson.NewObjectID().Hex()}
	}

	response, err := client.SetValues(context.Background(), &devicepb.SetValuesRequest{
		FeatureValues: features,
	})

	if response != nil {
		t.Fatal("expected nil response")
	}
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %v, want %v", status.Code(err), codes.InvalidArgument)
	}
}

func TestSetValuesReturnsInternalWhenHashSecretIsMissing(t *testing.T) {
	t.Setenv("API_TOKEN_HASH_SECRET", "")
	client := newValidationHandler()

	response, err := client.SetValues(context.Background(), &devicepb.SetValuesRequest{
		FeatureValues: []*devicepb.SetValueRequest{{FeatureUuid: "feature", FeatureName: "on", Value: 1}},
		DeviceUuid:    uuid.NewString(),
		Mac:           "aA:bb:CC:dd:EE:ff",
	})

	if response != nil {
		t.Fatal("expected nil response")
	}
	if status.Code(err) != codes.Internal {
		t.Fatalf("code = %v, want %v", status.Code(err), codes.Internal)
	}
}
