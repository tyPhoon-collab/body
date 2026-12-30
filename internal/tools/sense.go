package tools

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"body/internal/termux"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	minSenseSamples = 1
	maxSenseSamples = 5
)

type SenseInput struct {
	Sensor  string `json:"sensor" jsonschema:"Sensor name or substring (e.g. LIGHT, ACCELEROMETER, PROXIMITY, STEP_COUNTER)"`
	Samples int    `json:"samples,omitempty" jsonschema:"Number of samples to read, between 1 and 5 (default 1)"`
}

type SenseOutput struct {
	Sensor string `json:"sensor"`
	Data   any    `json:"data"`
}

func registerSense(s *mcp.Server, deps Deps) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "sense",
		Description: "Read physical sensor values from the Android device via termux-sensor. Common sensors include LIGHT, ACCELEROMETER, PROXIMITY, and STEP_COUNTER.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in SenseInput) (*mcp.CallToolResult, SenseOutput, error) {
		sensor := strings.TrimSpace(in.Sensor)
		if sensor == "" {
			return nil, SenseOutput{}, fmt.Errorf("sensor is required")
		}
		if strings.HasPrefix(sensor, "-") {
			return nil, SenseOutput{}, fmt.Errorf("invalid sensor name %q", sensor)
		}

		samples := in.Samples
		if samples == 0 {
			samples = minSenseSamples
		}
		if samples < minSenseSamples || samples > maxSenseSamples {
			return nil, SenseOutput{}, fmt.Errorf("samples must be between %d and %d, got %d", minSenseSamples, maxSenseSamples, samples)
		}

		if err := deps.Locks.Sensor.Lock(ctx); err != nil {
			return nil, SenseOutput{}, err
		}
		defer deps.Locks.Sensor.Unlock()

		items, err := termux.RunJSONStream(ctx, deps.Runner, "termux-sensor", "-s", sensor, "-n", strconv.Itoa(samples))
		if err != nil {
			return nil, SenseOutput{}, err
		}

		var data any = items
		if len(items) == 1 {
			data = items[0]
		}

		return nil, SenseOutput{
			Sensor: sensor,
			Data:   data,
		}, nil
	})
}
