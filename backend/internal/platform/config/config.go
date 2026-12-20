// Package config reads the settings from the environment.
package config

import (
	"cmp"
	"fmt"
	"os"
	"strconv"
)

// Config holds every setting; docu/configuration.md describes them.
type Config struct {
	// Data is the folder with everything that is kept.
	Data string
	Addr string
	// TrustProxy believes what a proxy says about the client.
	TrustProxy bool
	// Demo simulates the devices.
	Demo bool
	// ScopeFirmware is the file with the oscilloscope's firmware.
	ScopeFirmware string
	// LogicFirmware is the file with the logic analyzer's firmware.
	LogicFirmware string
	// FFmpeg is the program that writes videos.
	FFmpeg string
}

// Debian and Ubuntu put the package sigrok-firmware-fx2lafw here.
const (
	defaultScopeFirmware = "/usr/share/sigrok-firmware/fx2lafw-hantek-6022bl.fw"
	defaultLogicFirmware = "/usr/share/sigrok-firmware/fx2lafw-sigrok-fx2-16ch.fw"
)

// Load reads MESSWERK_* variables through get, usually os.Getenv.
func Load(get func(string) string) (Config, error) {
	c := Config{
		Data:          cmp.Or(get("MESSWERK_DATA"), "data"),
		Addr:          cmp.Or(get("MESSWERK_ADDR"), ":8830"),
		ScopeFirmware: cmp.Or(get("MESSWERK_SCOPE_FIRMWARE"), defaultScopeFirmware),
		LogicFirmware: cmp.Or(get("MESSWERK_LOGIC_FIRMWARE"), defaultLogicFirmware),
		FFmpeg:        cmp.Or(get("MESSWERK_FFMPEG"), "ffmpeg"),
	}
	var err error
	if c.TrustProxy, err = boolean(get, "MESSWERK_TRUST_PROXY"); err != nil {
		return c, err
	}
	c.Demo, err = boolean(get, "MESSWERK_DEMO")
	return c, err
}

// FromEnv reads the process environment.
func FromEnv() (Config, error) { return Load(os.Getenv) }

// boolean is false if nothing is set.
func boolean(get func(string) string, name string) (bool, error) {
	v := get(name)
	if v == "" {
		return false, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false, not %q", name, v)
	}
	return b, nil
}
