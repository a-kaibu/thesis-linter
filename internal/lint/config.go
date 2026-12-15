package lint

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

//go:embed default_config.json
var defaultConfigJSON []byte

type General struct {
	AbstractEnvs     []string `json:"abstract_envs"`
	ListEnvs         []string `json:"list_envs"`
	NonparaEnvsExtra []string `json:"nonpara_envs_extra"`
	TitleCommands    []string `json:"title_commands"`
	ExemptHeadings   []string `json:"exempt_headings"`
	CoverCommands    []string `json:"cover_commands"`
}

type Targets struct {
	BodyPages    float64 `json:"body_pages"`
	Citations    int     `json:"citations"`
	CharsPerPage float64 `json:"chars_per_page"`
	FloatPage    float64 `json:"float_page"`
}

type Config struct {
	General General                   `json:"general"`
	Targets Targets                   `json:"targets"`
	Rules   map[string]map[string]any `json:"rules"`
}

// JSON に // で始まるコメント行を書けるようにする。
func stripJSONComments(b []byte) []byte {
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "//") {
			continue
		}
		out = append(out, l)
	}
	return []byte(strings.Join(out, "\n"))
}

func DefaultConfig() *Config {
	var c Config
	if err := json.Unmarshal(stripJSONComments(defaultConfigJSON), &c); err != nil {
		panic("default_config.json: " + err.Error())
	}
	if c.Rules == nil {
		c.Rules = map[string]map[string]any{}
	}
	return &c
}

// LoadConfig は既定値に利用者の設定を重ねる。general と targets は項目ごと，
// rules はルールごとの項目単位で上書きする。
func LoadConfig(path string) (*Config, error) {
	c := DefaultConfig()
	if path == "" {
		return c, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(stripJSONComments(b), &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if g, ok := raw["general"]; ok {
		if err := json.Unmarshal(g, &c.General); err != nil {
			return nil, fmt.Errorf("%s general: %w", path, err)
		}
	}
	if t, ok := raw["targets"]; ok {
		if err := json.Unmarshal(t, &c.Targets); err != nil {
			return nil, fmt.Errorf("%s targets: %w", path, err)
		}
	}
	if r, ok := raw["rules"]; ok {
		var rules map[string]map[string]any
		if err := json.Unmarshal(r, &rules); err != nil {
			return nil, fmt.Errorf("%s rules: %w", path, err)
		}
		for id, m := range rules {
			if c.Rules[id] == nil {
				c.Rules[id] = map[string]any{}
			}
			for k, v := range m {
				c.Rules[id][k] = v
			}
		}
	}
	return c, nil
}

func (c *Config) param(id, key string) (any, bool) {
	if m, ok := c.Rules[id]; ok {
		if v, ok := m[key]; ok {
			return v, true
		}
	}
	return nil, false
}

func (c *Config) Int(id, key string, def int) int {
	if v, ok := c.param(id, key); ok {
		if f, ok := v.(float64); ok {
			return int(f)
		}
	}
	return def
}

func (c *Config) Float(id, key string, def float64) float64 {
	if v, ok := c.param(id, key); ok {
		if f, ok := v.(float64); ok {
			return f
		}
	}
	return def
}

func (c *Config) Strings(id, key string, def []string) []string {
	v, ok := c.param(id, key)
	if !ok {
		return def
	}
	if str, ok := v.(string); ok {
		return []string{str}
	}
	arr, ok := v.([]any)
	if !ok {
		return def
	}
	var out []string
	for _, x := range arr {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// Pairs は [["正", "誤1", ...], ...] 形式の配列を読む。
func (c *Config) Lists(id, key string) [][]string {
	v, ok := c.param(id, key)
	if !ok {
		return nil
	}
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	var out [][]string
	for _, x := range arr {
		inner, ok := x.([]any)
		if !ok {
			continue
		}
		var row []string
		for _, y := range inner {
			if s, ok := y.(string); ok {
				row = append(row, s)
			}
		}
		out = append(out, row)
	}
	return out
}

func (c *Config) Enabled(id string, def bool) bool {
	if v, ok := c.param(id, "enabled"); ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return def
}

func (c *Config) Severity(id string, def Severity) Severity {
	if v, ok := c.param(id, "severity"); ok {
		if s, ok := v.(string); ok {
			if sv, ok := ParseSeverity(s); ok {
				return sv
			}
		}
	}
	return def
}

func DefaultConfigBytes() []byte { return defaultConfigJSON }
