package homeassistant

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"router-agent/internal/core"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

// MQTTClient handles MQTT communication with Home Assistant
type MQTTClient struct {
	client   mqtt.Client
	broker   string
	topics   []string
	handlers map[string]func(string, []byte)
}

// NewMQTTClient creates a new MQTT client
func NewMQTTClient(cfg core.Config) *MQTTClient {
	opts := mqtt.NewClientOptions()
	opts.AddBroker(cfg.HomeAssistant.MQTTBroker)
	opts.SetClientID("router-agent")
	opts.SetKeepAlive(60 * time.Second)
	opts.SetPingTimeout(1 * time.Second)
	opts.SetAutoReconnect(true)

	client := mqtt.NewClient(opts)

	return &MQTTClient{
		client:   client,
		broker:   cfg.HomeAssistant.MQTTBroker,
		topics:   []string{},
		handlers: make(map[string]func(string, []byte)),
	}
}

// Connect connects to the MQTT broker
func (mc *MQTTClient) Connect(ctx context.Context) error {
	if token := mc.client.Connect(); token.Wait() && token.Error() != nil {
		return fmt.Errorf("failed to connect to MQTT broker: %v", token.Error())
	}

	log.Printf("Connected to MQTT broker: %s", mc.broker)
	return nil
}

// Disconnect disconnects from the MQTT broker
func (mc *MQTTClient) Disconnect() {
	mc.client.Disconnect(250)
	log.Printf("Disconnected from MQTT broker")
}

// Subscribe subscribes to MQTT topics
func (mc *MQTTClient) Subscribe(topics []string) error {
	for _, topic := range topics {
		if token := mc.client.Subscribe(topic, 0, mc.messageHandler); token.Wait() && token.Error() != nil {
			return fmt.Errorf("failed to subscribe to topic %s: %v", topic, token.Error())
		}
		mc.topics = append(mc.topics, topic)
		log.Printf("Subscribed to MQTT topic: %s", topic)
	}
	return nil
}

// SubscribeToHomeAssistant subscribes to common Home Assistant topics
func (mc *MQTTClient) SubscribeToHomeAssistant() error {
	topics := []string{
		"homeassistant/sensor/+/state",
		"homeassistant/light/+/state",
		"homeassistant/person/+/state",
		"homeassistant/device_tracker/+/state",
		"homeassistant/climate/+/state",
		"homeassistant/binary_sensor/+/state",
	}

	return mc.Subscribe(topics)
}

// Publish publishes a message to an MQTT topic
func (mc *MQTTClient) Publish(topic string, payload string) error {
	token := mc.client.Publish(topic, 0, false, payload)
	if token.Wait() && token.Error() != nil {
		return fmt.Errorf("failed to publish to topic %s: %v", topic, token.Error())
	}
	return nil
}

// PublishCommand publishes a command to Home Assistant
func (mc *MQTTClient) PublishCommand(entityID, service, data string) error {
	topic := fmt.Sprintf("homeassistant/%s/%s/set", entityID, service)
	return mc.Publish(topic, data)
}

// SetMessageHandler sets a handler for incoming messages
func (mc *MQTTClient) SetMessageHandler(topic string, handler func(string, []byte)) {
	mc.handlers[topic] = handler
}

// messageHandler handles incoming MQTT messages
func (mc *MQTTClient) messageHandler(client mqtt.Client, msg mqtt.Message) {
	topic := msg.Topic()
	payload := msg.Payload()

	log.Printf("Received MQTT message on topic %s: %s", topic, string(payload))

	// Call specific handler if registered
	if handler, exists := mc.handlers[topic]; exists {
		handler(topic, payload)
	}

	// Handle Home Assistant state messages
	if strings.Contains(topic, "/state") {
		mc.handleStateMessage(topic, payload)
	}
}

// handleStateMessage processes Home Assistant state messages
func (mc *MQTTClient) handleStateMessage(topic string, payload []byte) {
	// Extract entity ID from topic
	parts := strings.Split(topic, "/")
	if len(parts) < 3 {
		return
	}

	entityID := fmt.Sprintf("%s.%s", parts[1], parts[2])
	state := string(payload)

	log.Printf("Entity %s state changed to: %s", entityID, state)

	// Handle specific entity types
	if strings.HasPrefix(entityID, "person.") || strings.HasPrefix(entityID, "device_tracker.") {
		mc.handlePresenceChange(entityID, state)
	} else if strings.HasPrefix(entityID, "sensor.") {
		mc.handleSensorChange(entityID, state)
	} else if strings.HasPrefix(entityID, "light.") {
		mc.handleLightChange(entityID, state)
	}
}

// handlePresenceChange handles presence detection changes
func (mc *MQTTClient) handlePresenceChange(entityID, state string) {
	log.Printf("Presence change: %s is %s", entityID, state)

	// Store presence data in local memory/database
	// This could trigger events or notifications
}

// handleSensorChange handles sensor value changes
func (mc *MQTTClient) handleSensorChange(entityID, state string) {
	log.Printf("Sensor change: %s = %s", entityID, state)

	// Store sensor data for context in AI responses
	// Could trigger alerts based on thresholds
}

// handleLightChange handles light state changes
func (mc *MQTTClient) handleLightChange(entityID, state string) {
	log.Printf("Light change: %s is %s", entityID, state)

	// Track light usage patterns
	// Could be used for energy monitoring
}

// MQTTIntegration provides high-level MQTT integration
type MQTTIntegration struct {
	client *MQTTClient
}

// NewMQTTIntegration creates a new MQTT integration
func NewMQTTIntegration(cfg core.Config) *MQTTIntegration {
	return &MQTTIntegration{
		client: NewMQTTClient(cfg),
	}
}

// Start starts the MQTT integration
func (mi *MQTTIntegration) Start(ctx context.Context) error {
	if err := mi.client.Connect(ctx); err != nil {
		return err
	}

	if err := mi.client.SubscribeToHomeAssistant(); err != nil {
		return err
	}

	// Set up default handlers
	mi.setupDefaultHandlers()

	return nil
}

// Stop stops the MQTT integration
func (mi *MQTTIntegration) Stop() {
	mi.client.Disconnect()
}

// setupDefaultHandlers sets up default message handlers
func (mi *MQTTIntegration) setupDefaultHandlers() {
	// Example: Handle temperature sensor changes
	mi.client.SetMessageHandler("homeassistant/sensor/temperature/state", func(topic string, payload []byte) {
		log.Printf("Temperature sensor reading: %s", string(payload))
		// Could store in database or trigger alerts
	})

	// Example: Handle motion sensor changes
	mi.client.SetMessageHandler("homeassistant/binary_sensor/motion/state", func(topic string, payload []byte) {
		log.Printf("Motion detected: %s", string(payload))
		// Could trigger security alerts or lighting
	})
}

// SendNotification sends a notification via MQTT
func (mi *MQTTIntegration) SendNotification(title, message string) error {
	data := fmt.Sprintf(`{"title":"%s","message":"%s"}`, title, message)
	return mi.client.Publish("homeassistant/notify/router_agent", data)
}

// ControlLight controls a light via MQTT
func (mi *MQTTIntegration) ControlLight(entityID string, on bool, brightness *int) error {
	var data string
	if on {
		if brightness != nil {
			data = fmt.Sprintf(`{"brightness":%d}`, *brightness)
		} else {
			data = "{}"
		}
		return mi.client.PublishCommand(entityID, "turn_on", data)
	} else {
		return mi.client.PublishCommand(entityID, "turn_off", "{}")
	}
}

// SetThermostat sets thermostat temperature via MQTT
func (mi *MQTTIntegration) SetThermostat(entityID string, temperature float64) error {
	data := fmt.Sprintf(`{"temperature":%.1f}`, temperature)
	return mi.client.PublishCommand(entityID, "set_temperature", data)
}
