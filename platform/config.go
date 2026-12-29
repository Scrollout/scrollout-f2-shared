// Package platform gives a service its configuration, JSON log, trace context, health port and orderly stop.
package platform

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/Scrollout/scrollout-f2-shared/assert"
)

// Config reads settings from the environment. It collects all faults, so one start shows each of them.
type Config struct {
	lookup func(name string) (string, bool)
	faults []error
}

// NewConfig uses os.LookupEnv, or a replacement in a test.
func NewConfig(lookup func(name string) (string, bool)) *Config {
	if err := assert.Present("lookup", lookup); err != nil {
		return &Config{lookup: func(string) (string, bool) { return "", false }, faults: []error{err}}
	}
	return &Config{lookup: lookup}
}

// Required reads a setting that has no default.
func (c *Config) Required(name string) string {
	value := c.find(name)
	if strings.TrimSpace(value) == "" {
		c.fault(name, errors.New("set a value"))
	}
	return value
}

// Port reads a port of this service, and gives it as an address for all interfaces.
func (c *Config) Port(name string) string {
	number, err := strconv.ParseUint(c.find(name), 10, 16)
	if err != nil || number == 0 {
		c.fault(name, errors.New("use a port from 1 to 65535"))
		return ""
	}
	return ":" + strconv.FormatUint(number, 10)
}

// LogLevel reads F2_LOG_LEVEL: debug, info, warn or error. The default is info.
func (c *Config) LogLevel() slog.Level {
	var level slog.Level
	if err := level.UnmarshalText([]byte(cmp.Or(c.find("F2_LOG_LEVEL"), "info"))); err != nil {
		c.fault("F2_LOG_LEVEL", errors.New("use debug, info, warn or error"))
	}
	return level
}

// Err returns all faults together, or nil. The text never has the value of a setting, because it can be a secret.
func (c *Config) Err() error {
	return errors.Join(c.faults...)
}

// find gives an empty text for an absent setting.
func (c *Config) find(name string) string {
	if err := assert.Text("name", name); err != nil {
		c.faults = append(c.faults, err)
		return ""
	}
	value, _ := c.lookup(name)
	return value
}

func (c *Config) fault(name string, err error) {
	c.faults = append(c.faults, fmt.Errorf("setting %s: %w", name, err))
}
