package homeassistant

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"router-agent/internal/core"
	"time"
)

// Client provides Home Assistant integration
type Client struct {
	httpClient *http.Client
	restURL    string
	token      string
}

// NewClient creates a new Home Assistant client
func NewClient(cfg core.Config) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 10 * time.Second},
		restURL:    cfg.HomeAssistant.RESTURL,
		token:      cfg.HomeAssistant.Token,
	}
}

// EntityState represents the state of a Home Assistant entity
type EntityState struct {
	EntityID    string                 `json:"entity_id"`
	State       string                 `json:"state"`
	Attributes  map[string]interface{} `json:"attributes"`
	LastChanged time.Time              `json:"last_changed"`
	LastUpdated time.Time              `json:"last_updated"`
}

// ServiceCall represents a call to a Home Assistant service
type ServiceCall struct {
	Domain  string                 `json:"domain"`
	Service string                 `json:"service"`
	Data    map[string]interface{} `json:"data"`
}

// GetEntityState retrieves the state of a specific entity
func (c *Client) GetEntityState(ctx context.Context, entityID string) (*EntityState, error) {
	url := fmt.Sprintf("%s/states/%s", c.restURL, entityID)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("ha API error: %d", resp.StatusCode)
	}

	var state EntityState
	if err := json.NewDecoder(resp.Body).Decode(&state); err != nil {
		return nil, err
	}

	return &state, nil
}

// GetAllStates retrieves all entity states
func (c *Client) GetAllStates(ctx context.Context) ([]EntityState, error) {
	url := fmt.Sprintf("%s/states", c.restURL)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("ha API error: %d", resp.StatusCode)
	}

	var states []EntityState
	if err := json.NewDecoder(resp.Body).Decode(&states); err != nil {
		return nil, err
	}

	return states, nil
}

// CallService calls a Home Assistant service
func (c *Client) CallService(ctx context.Context, serviceCall ServiceCall) error {
	url := fmt.Sprintf("%s/services/%s/%s", c.restURL, serviceCall.Domain, serviceCall.Service)

	jsonData, err := json.Marshal(serviceCall.Data)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return err
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return fmt.Errorf("ha service call error: %d", resp.StatusCode)
	}

	return nil
}

// TurnOnLight turns on a light entity
func (c *Client) TurnOnLight(ctx context.Context, entityID string, brightness *int) error {
	data := map[string]interface{}{
		"entity_id": entityID,
	}

	if brightness != nil {
		data["brightness"] = *brightness
	}

	return c.CallService(ctx, ServiceCall{
		Domain:  "light",
		Service: "turn_on",
		Data:    data,
	})
}

// TurnOffLight turns off a light entity
func (c *Client) TurnOffLight(ctx context.Context, entityID string) error {
	return c.CallService(ctx, ServiceCall{
		Domain:  "light",
		Service: "turn_off",
		Data: map[string]interface{}{
			"entity_id": entityID,
		},
	})
}

// SetThermostatTemperature sets the temperature of a thermostat
func (c *Client) SetThermostatTemperature(ctx context.Context, entityID string, temperature float64) error {
	return c.CallService(ctx, ServiceCall{
		Domain:  "climate",
		Service: "set_temperature",
		Data: map[string]interface{}{
			"entity_id":   entityID,
			"temperature": temperature,
		},
	})
}

// SendNotification sends a notification via Home Assistant
func (c *Client) SendNotification(ctx context.Context, title, message string) error {
	return c.CallService(ctx, ServiceCall{
		Domain:  "notify",
		Service: "persistent_notification",
		Data: map[string]interface{}{
			"title":   title,
			"message": message,
		},
	})
}

// GetPresenceEntities returns all person/device_tracker entities
func (c *Client) GetPresenceEntities(ctx context.Context) ([]EntityState, error) {
	states, err := c.GetAllStates(ctx)
	if err != nil {
		return nil, err
	}

	var presenceEntities []EntityState
	for _, state := range states {
		if state.EntityID[:len("person.")] == "person." ||
			state.EntityID[:len("device_tracker.")] == "device_tracker." {
			presenceEntities = append(presenceEntities, state)
		}
	}

	return presenceEntities, nil
}

// GetLightEntities returns all light entities
func (c *Client) GetLightEntities(ctx context.Context) ([]EntityState, error) {
	states, err := c.GetAllStates(ctx)
	if err != nil {
		return nil, err
	}

	var lightEntities []EntityState
	for _, state := range states {
		if state.EntityID[:len("light.")] == "light." {
			lightEntities = append(lightEntities, state)
		}
	}

	return lightEntities, nil
}

// GetSensorEntities returns all sensor entities
func (c *Client) GetSensorEntities(ctx context.Context) ([]EntityState, error) {
	states, err := c.GetAllStates(ctx)
	if err != nil {
		return nil, err
	}

	var sensorEntities []EntityState
	for _, state := range states {
		if state.EntityID[:len("sensor.")] == "sensor." {
			sensorEntities = append(sensorEntities, state)
		}
	}

	return sensorEntities, nil
}

// IsEntityOn checks if an entity is in "on" state
func (c *Client) IsEntityOn(ctx context.Context, entityID string) (bool, error) {
	state, err := c.GetEntityState(ctx, entityID)
	if err != nil {
		return false, err
	}

	return state.State == "on", nil
}

// GetEntityAttribute gets a specific attribute from an entity
func (c *Client) GetEntityAttribute(ctx context.Context, entityID, attribute string) (interface{}, error) {
	state, err := c.GetEntityState(ctx, entityID)
	if err != nil {
		return nil, err
	}

	if value, exists := state.Attributes[attribute]; exists {
		return value, nil
	}

	return nil, fmt.Errorf("attribute %s not found", attribute)
}
