// Package config handles configuration loading from files and environment
// variables using Viper. It supports per-repo (.issues/config.yaml),
// user-level ($ISSUES_HOME/config.yaml or ~/.config/issues/config.yaml),
// and env var overrides.
package config

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"
)

// HomeDir returns the issues home directory. Checks ISSUES_HOME env var
// first, falls back to ~/.config/issues. This is the base directory for
// the server database, config file, and any other runtime state.
func HomeDir() string {
	if h := os.Getenv("ISSUES_HOME"); h != "" {
		return h
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return filepath.Join(os.Getenv("HOME"), ".config", "issues")
	}
	return filepath.Join(configDir, "issues")
}

// ServerConfig holds configuration for the issue-server daemon.
type ServerConfig struct {
	Port  int    `mapstructure:"port"`
	DB    string `mapstructure:"db"`
	Token string `mapstructure:"token"`
}

// ClientConfig holds configuration for the CLI client.
type ClientConfig struct {
	Server      string `mapstructure:"server"`
	Project     string `mapstructure:"project"`
	Token       string `mapstructure:"token"`
	BaseBranch  string `mapstructure:"base_branch"`
	WorktreeDir string `mapstructure:"worktree_dir"`
	Owner       string `mapstructure:"owner"`
}

// LoadServer loads server configuration from $ISSUES_HOME/config.yaml
// (or ~/.config/issues/config.yaml) and environment variables.
func LoadServer() (*ServerConfig, error) {
	home := HomeDir()

	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(home)

	v.SetEnvPrefix("ISSUE")
	v.AutomaticEnv()

	v.SetDefault("port", 4747)
	v.SetDefault("db", filepath.Join(home, "issues.db"))

	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, fmt.Errorf("reading config: %w", err)
		}
		// Config file not found is fine — use defaults + env.
	}

	cfg := &ServerConfig{}
	if err := v.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("unmarshaling config: %w", err)
	}
	return cfg, nil
}

// LoadClient loads client configuration by merging (in order of priority):
//  1. Environment variables (ISSUE_SERVER, ISSUE_PROJECT, ISSUE_TOKEN)
//  2. Per-repo .issues/config.yaml (walked up from cwd)
//  3. User-level $ISSUES_HOME/config.yaml (or ~/.config/issues/config.yaml)
func LoadClient() (*ClientConfig, error) {
	cfg := &ClientConfig{
		BaseBranch: "master",
	}

	// User-level config.
	home := HomeDir()
	v := viper.New()
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(home)
	if err := v.ReadInConfig(); err == nil {
		cfg.Server = v.GetString("server")
		cfg.Owner = v.GetString("owner")
		cfg.Token = v.GetString("token")
	}

	// Per-repo config (walk up from cwd to find .issues/config.yaml).
	if repoConfig, err := findRepoConfig(); err == nil {
		rv := viper.New()
		rv.SetConfigFile(repoConfig)
		if err := rv.ReadInConfig(); err == nil {
			if s := rv.GetString("server"); s != "" {
				cfg.Server = s
			}
			if p := rv.GetString("project"); p != "" {
				cfg.Project = p
			}
			if t := rv.GetString("token"); t != "" {
				cfg.Token = t
			}
			if b := rv.GetString("base_branch"); b != "" {
				cfg.BaseBranch = b
			}
			if w := rv.GetString("worktree_dir"); w != "" {
				cfg.WorktreeDir = w
			}
		}
	}

	// Environment variable overrides.
	if s := os.Getenv("ISSUE_SERVER"); s != "" {
		cfg.Server = s
	}
	if p := os.Getenv("ISSUE_PROJECT"); p != "" {
		cfg.Project = p
	}
	if t := os.Getenv("ISSUE_TOKEN"); t != "" {
		cfg.Token = t
	}

	return cfg, nil
}

// findRepoConfig walks up from the current directory looking for
// .issues/config.yaml. If not found and we're in a git worktree,
// also checks the main repository root.
func findRepoConfig() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		candidate := filepath.Join(dir, ".issues", "config.yaml")
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	// Fallback: if in a git worktree, check the main repo root.
	// git rev-parse --git-common-dir returns the shared .git dir.
	out, err := exec.Command("git", "rev-parse", "--git-common-dir").Output()
	if err == nil {
		commonDir := strings.TrimSpace(string(out))
		mainRoot := filepath.Dir(commonDir)
		candidate := filepath.Join(mainRoot, ".issues", "config.yaml")
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("no .issues/config.yaml found")
}
