package core

import (
	"testing"
	"time"
)

func TestConfigZeroValue(t *testing.T) {
	c := Config{}

	if err := c.validate(); err != nil {
		t.Error("validating the zero-value configuration failed:", err)
	}
}

func TestConfigInvalidInterval(t *testing.T) {
	c := Config{
		Interval: -1 * time.Second,
	}

	if err := c.validate(); err == nil {
		t.Error("no error returned when validating a malformed config")

	} else if e, ok := err.(ConfigError); !ok {
		t.Error("invalid error returned when checking a malformed config:", err)

	} else if e.Field != "Interval" || e.Value.(time.Duration) != (-1*time.Second) {
		t.Error("invalid field error reported:", e)
	}
}

func TestConfigInvalidBatchSize(t *testing.T) {
	c := Config{
		BatchSize: -1,
	}

	if err := c.validate(); err == nil {
		t.Error("no error returned when validating a malformed config")

	} else if e, ok := err.(ConfigError); !ok {
		t.Error("invalid error returned when checking a malformed config:", err)

	} else if e.Field != "BatchSize" || e.Value.(int) != -1 {
		t.Error("invalid field error reported:", e)
	}
}

func TestConfigBatchSizeIsClamped(t *testing.T) {
	for size, want := range map[int]int{0: DefaultBatchSize, 1: 1, 500: 500, 501: 500, 10000: 500} {
		if got := makeConfig(Config{BatchSize: size}).BatchSize; got != want {
			t.Errorf("batch size %d: got %d, want %d", size, got, want)
		}
	}
}

func TestDefaultRetryAfter(t *testing.T) {
	for attempt, limit := range map[int]time.Duration{
		0:    100 * time.Millisecond,
		1:    200 * time.Millisecond,
		6:    6400 * time.Millisecond,
		7:    10 * time.Second,
		1000: 10 * time.Second,
	} {
		for i := 0; i < 100; i++ {
			if got := defaultRetryAfter(attempt); got < limit/2 || got > limit {
				t.Fatalf("attempt %d: got %s, want between %s and %s", attempt, got, limit/2, limit)
			}
		}
	}
}
