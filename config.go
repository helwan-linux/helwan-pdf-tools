package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type config struct {
	Lang int  `json:"lang"`
	Dark bool `json:"dark"`
}

func configPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "helwan-pdf-tools", "config.json")
}

func loadConfig() config {
	c := config{Lang: 0, Dark: true}
	if p := configPath(); p != "" {
		if data, err := os.ReadFile(p); err == nil {
			_ = json.Unmarshal(data, &c)
		}
	}
	if c.Lang != 0 && c.Lang != 1 {
		c.Lang = 0
	}
	return c
}

func saveConfig(c config) {
	p := configPath()
	if p == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	if data, err := json.MarshalIndent(c, "", "  "); err == nil {
		_ = os.WriteFile(p, data, 0o644)
	}
}
