package config

import "testing"

func TestLoad(t *testing.T) {
	env := map[string]string{}
	get := func(k string) string { return env[k] }
	want := Config{Data: "data", Addr: ":8830", ScopeFirmware: defaultScopeFirmware, LogicFirmware: defaultLogicFirmware, FFmpeg: "ffmpeg"}
	if c, err := Load(get); err != nil || c != want {
		t.Errorf("defaults: %+v %v", c, err)
	}
	env["MESSWERK_DEMO"] = "true"
	env["MESSWERK_DATA"] = "/srv/messwerk"
	if c, err := Load(get); err != nil || !c.Demo || c.Data != "/srv/messwerk" {
		t.Errorf("settings: %+v %v", c, err)
	}
	env["MESSWERK_TRUST_PROXY"] = "maybe"
	if _, err := Load(get); err == nil {
		t.Error("a wrong value must be refused, not ignored")
	}
}
