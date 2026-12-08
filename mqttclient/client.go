package mqttclient

import (
	"context"
	"fmt"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type Client struct {
	client       mqtt.Client
	repliesReady <-chan struct{}
}

// New creates a client that subscribes to acknowledgments on connection.
func New(log *zap.SugaredLogger, onReply func(string, []byte)) (*Client, error) {
	opts, err := getMqttConfig(log)
	if err != nil {
		return nil, err
	}
	opts.SetClientID(opts.ClientID + "-" + uuid.NewString())
	opts.SetOrderMatters(false)
	ready := make(chan struct{})
	var markReady sync.Once
	opts.SetOnConnectHandler(func(client mqtt.Client) {
		token := client.Subscribe("devices/+/acks/+", 1, func(_ mqtt.Client, msg mqtt.Message) {
			if !msg.Retained() && onReply != nil {
				onReply(msg.Topic(), msg.Payload())
			}
		})
		if token.WaitTimeout(5*time.Second) && token.Error() == nil {
			markReady.Do(func() { close(ready) })
			return
		}
		log.Error("Could not subscribe to controller acknowledgments")
	})
	return &Client{client: mqtt.NewClient(opts), repliesReady: ready}, nil
}

// WaitForCommandReplies waits for the initial broker subscription.
func (c *Client) WaitForCommandReplies(timeout time.Duration) bool {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-c.repliesReady:
		return true
	case <-timer.C:
		return false
	}
}

func (c *Client) Connect() mqtt.Token { return c.client.Connect() }

func (c *Client) Disconnect() { c.client.Disconnect(250) }

func (c *Client) PublishCommand(ctx context.Context, deviceUUID string, payload []byte) error {
	if _, err := uuid.Parse(deviceUUID); err != nil {
		return fmt.Errorf("invalid device UUID: %w", err)
	}
	token := c.client.Publish(fmt.Sprintf("devices/%s/values", deviceUUID), 0, false, payload)
	select {
	case <-ctx.Done():
		// The message may already be on the wire. Leave the command pending.
		return nil
	case <-token.Done():
		return token.Error()
	}
}
