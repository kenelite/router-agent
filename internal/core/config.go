package core

import (
	"bufio"
	"os"
	"strings"
)

type Config struct {
	Listen string
	DBPath string
	Token  string

	// LLM Configuration
	LLM struct {
		Provider string // "openai", "ollama", "local"
		Endpoint string // OpenAI API URL or Ollama server URL
		Model    string // Model name
		APIKey   string // OpenAI API key (if using OpenAI)
	}

	// Home Assistant Configuration
	HomeAssistant struct {
		MQTTBroker string // MQTT broker address (e.g., "192.168.1.100:1883")
		RESTURL    string // HA REST API URL (e.g., "http://192.168.1.100:8123/api")
		Token      string // HA long-lived access token
	}

	// Telegram Bot Configuration
	Telegram struct {
		BotToken string   // Bot token from @BotFather
		ChatIDs  []string // Allowed chat IDs for notifications
	}

	// Nutrition API Configuration
	Nutrition struct {
		USDAAPIKey       string // USDA FoodData Central API key
		OpenFoodFactsAPI string // OpenFoodFacts API key (optional)
	}

	// Voice I/O Configuration
	Voice struct {
		STTProvider string // "whisper", "ollama", "vosk"
		TTSProvider string // "openai", "piper", "espeak"
		AudioDevice string // Audio device path
		WakeWord    string // Wake word for activation
	}

	// Alerts Configuration
	Alerts struct {
		InventoryCheckTime string // Daily check time (e.g., "09:00")
	}
}

func Default() *Config {
	return &Config{
		Listen: "127.0.0.1:9101",
		DBPath: "/etc/router-agent/memory.db",
		Token:  "change-me",
		LLM: struct {
			Provider string
			Endpoint string
			Model    string
			APIKey   string
		}{
			Provider: "local",
			Endpoint: "",
			Model:    "llama2",
			APIKey:   "",
		},
		Alerts: struct {
			InventoryCheckTime string
		}{
			InventoryCheckTime: "09:00",
		},
	}
}

func LoadUCI(path string) (*Config, error) {
	c := Default()
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	sect := ""
	for s.Scan() {
		ln := strings.TrimSpace(s.Text())
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		if strings.HasPrefix(ln, "config ") {
			sect = strings.Fields(ln)[1]
			continue
		}
		if strings.HasPrefix(ln, "option ") {
			kv := strings.SplitN(strings.TrimPrefix(ln, "option "), " ", 2)
			if len(kv) != 2 {
				continue
			}
			key := strings.TrimSpace(kv[0])
			val := strings.Trim(strings.TrimSpace(kv[1]), "'\"")

			switch sect {
			case "core":
				switch key {
				case "listen":
					c.Listen = val
				case "db":
					c.DBPath = val
				case "token":
					c.Token = val
				}
			case "llm":
				switch key {
				case "provider":
					c.LLM.Provider = val
				case "endpoint":
					c.LLM.Endpoint = val
				case "model":
					c.LLM.Model = val
				case "api_key":
					c.LLM.APIKey = val
				}
			case "homeassistant":
				switch key {
				case "mqtt_broker":
					c.HomeAssistant.MQTTBroker = val
				case "rest_url":
					c.HomeAssistant.RESTURL = val
				case "token":
					c.HomeAssistant.Token = val
				}
			case "telegram":
				switch key {
				case "bot_token":
					c.Telegram.BotToken = val
				case "chat_ids":
					c.Telegram.ChatIDs = strings.Split(val, ",")
				}
			case "nutrition":
				switch key {
				case "usda_api_key":
					c.Nutrition.USDAAPIKey = val
				case "openfoodfacts_api":
					c.Nutrition.OpenFoodFactsAPI = val
				}
			case "voice":
				switch key {
				case "stt_provider":
					c.Voice.STTProvider = val
				case "tts_provider":
					c.Voice.TTSProvider = val
				case "audio_device":
					c.Voice.AudioDevice = val
				case "wake_word":
					c.Voice.WakeWord = val
				}
			case "alerts":
				switch key {
				case "inventory_check_time":
					c.Alerts.InventoryCheckTime = val
				}
			}
		}
	}
	return c, nil
}
