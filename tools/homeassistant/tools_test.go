package homeassistant_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/tools/homeassistant"
)

func TestGetStateTool(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(homeassistant.EntityState{
			EntityID:   "sensor.temperature",
			State:      "22.5",
			Attributes: map[string]any{"unit_of_measurement": "°C", "friendly_name": "Living Room Temperature"},
		})
	}))
	defer srv.Close()

	tool := homeassistant.NewGetStateTool(homeassistant.NewClient(srv.URL, "token"))

	t.Run("definition", func(t *testing.T) {
		def := tool.Definition()
		if def.Name != "get_state" {
			t.Errorf("name = %s", def.Name)
		}
	})

	t.Run("execute", func(t *testing.T) {
		result := tool.Execute(t.Context(), service.Arguments{"entity_id": "sensor.temperature"})
		if result.Error != nil {
			t.Fatalf("error: %v", result.Error)
		}
		if !strings.Contains(result.Content, "22.5") {
			t.Errorf("content = %q, should contain 22.5", result.Content)
		}
		if !strings.Contains(result.Content, "Living Room Temperature") {
			t.Errorf("content = %q, should contain friendly name", result.Content)
		}
	})

	t.Run("missing entity_id", func(t *testing.T) {
		result := tool.Execute(t.Context(), service.Arguments{})
		if result.Error == nil {
			t.Fatal("expected error for missing entity_id")
		}
	})
}

func TestCallServiceTool(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&gotBody)
		json.NewEncoder(w).Encode([]map[string]any{})
	}))
	defer srv.Close()

	tool := homeassistant.NewCallServiceTool(homeassistant.NewClient(srv.URL, "token"))

	t.Run("definition", func(t *testing.T) {
		def := tool.Definition()
		if def.Name != "call_service" {
			t.Errorf("name = %s", def.Name)
		}
	})

	t.Run("execute", func(t *testing.T) {
		result := tool.Execute(t.Context(), service.Arguments{
			"domain":    "light",
			"service":   "turn_on",
			"entity_id": "light.living_room",
			"data":      map[string]any{"brightness": float64(128)},
		})
		if result.Error != nil {
			t.Fatalf("error: %v", result.Error)
		}
		if !strings.Contains(result.Content, "light.turn_on") {
			t.Errorf("content = %q", result.Content)
		}
	})

	t.Run("missing required args", func(t *testing.T) {
		result := tool.Execute(t.Context(), service.Arguments{"domain": "light"})
		if result.Error == nil {
			t.Fatal("expected error for missing args")
		}
	})
}

func TestListEntitiesTool(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode([]homeassistant.EntityState{
			{EntityID: "light.living_room", State: "on", Attributes: map[string]any{"friendly_name": "Living Room"}},
			{EntityID: "sensor.temperature", State: "22", Attributes: map[string]any{"friendly_name": "Temperature"}},
			{EntityID: "light.bedroom", State: "off", Attributes: map[string]any{"friendly_name": "Bedroom"}},
		})
	}))
	defer srv.Close()

	tool := homeassistant.NewListEntitiesTool(homeassistant.NewClient(srv.URL, "token"))

	t.Run("all entities", func(t *testing.T) {
		result := tool.Execute(t.Context(), service.Arguments{})
		if result.Error != nil {
			t.Fatalf("error: %v", result.Error)
		}
		if !strings.Contains(result.Content, "light.living_room") {
			t.Errorf("missing light.living_room in %q", result.Content)
		}
		if !strings.Contains(result.Content, "sensor.temperature") {
			t.Errorf("missing sensor.temperature in %q", result.Content)
		}
	})

	t.Run("filtered by domain", func(t *testing.T) {
		result := tool.Execute(t.Context(), service.Arguments{"domain": "light"})
		if result.Error != nil {
			t.Fatalf("error: %v", result.Error)
		}
		if !strings.Contains(result.Content, "light.living_room") {
			t.Errorf("missing light.living_room")
		}
		if strings.Contains(result.Content, "sensor.temperature") {
			t.Errorf("should not contain sensor entities when filtering by light")
		}
	})
}
