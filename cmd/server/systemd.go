package main

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"text/template"

	"github.com/scotthaleen/issues/internal/config"

	"github.com/spf13/cobra"
)

const unitName = "issue-server.service"

var unitTemplate = template.Must(template.New("unit").Parse(`[Unit]
Description=Issue Tracker Server
After=network.target

[Service]
Type=simple
ExecStart={{.ExecStart}} start
Restart=on-failure
RestartSec=5
{{- if .IssuesHome}}
Environment=ISSUES_HOME={{.IssuesHome}}
{{- end}}

[Install]
WantedBy=default.target
`))

type unitData struct {
	ExecStart  string
	IssuesHome string
}

func systemdCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "systemd",
		Short: "Manage systemd user service",
	}

	var issuesHome string

	installCmd := &cobra.Command{
		Use:   "install",
		Short: "Install and enable systemd user service",
		RunE: func(_ *cobra.Command, _ []string) error {
			return systemdInstall(issuesHome)
		},
	}
	installCmd.Flags().StringVar(&issuesHome, "issues-home", "", "override ISSUES_HOME in the unit (default: use standard config dir)")

	cmd.AddCommand(installCmd)

	cmd.AddCommand(&cobra.Command{
		Use:   "uninstall",
		Short: "Stop, disable, and remove systemd user service",
		RunE: func(_ *cobra.Command, _ []string) error {
			return systemdUninstall()
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "status",
		Short: "Show systemd service status",
		RunE: func(_ *cobra.Command, _ []string) error {
			return systemdStatus()
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "logs",
		Short: "Show recent service logs",
		RunE: func(_ *cobra.Command, _ []string) error {
			return systemdLogs()
		},
	})

	return cmd
}

func systemdInstall(issuesHome string) error {
	// Find our own binary path.
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("finding executable path: %w", err)
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return fmt.Errorf("resolving executable path: %w", err)
	}

	// Determine unit directory.
	unitDir, err := userUnitDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(unitDir, 0o755); err != nil {
		return fmt.Errorf("creating unit directory: %w", err)
	}

	// If no explicit ISSUES_HOME, use the default only if it differs from
	// the standard XDG path (meaning the user probably wants it explicit).
	data := unitData{ExecStart: exe}
	if issuesHome != "" {
		abs, err := filepath.Abs(issuesHome)
		if err != nil {
			return fmt.Errorf("resolving issues-home: %w", err)
		}
		data.IssuesHome = abs
	}

	// Write unit file.
	unitPath := filepath.Join(unitDir, unitName)
	f, err := os.Create(unitPath)
	if err != nil {
		return fmt.Errorf("creating unit file: %w", err)
	}
	if err := unitTemplate.Execute(f, data); err != nil {
		f.Close() //nolint:errcheck
		return fmt.Errorf("writing unit file: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("closing unit file: %w", err)
	}
	fmt.Printf("Wrote %s\n", unitPath)

	// Reload and enable.
	if err := systemctl("daemon-reload"); err != nil {
		return err
	}
	if err := systemctl("enable", unitName); err != nil {
		return err
	}
	if err := systemctl("start", unitName); err != nil {
		return err
	}

	fmt.Println("Service installed and started.")
	fmt.Printf("  Config: %s/config.yaml\n", config.HomeDir())
	fmt.Printf("  Logs:   journalctl --user -u %s -f\n", unitName)
	return nil
}

func systemdUninstall() error {
	_ = systemctl("stop", unitName)
	_ = systemctl("disable", unitName)

	unitDir, err := userUnitDir()
	if err != nil {
		return err
	}
	unitPath := filepath.Join(unitDir, unitName)
	if err := os.Remove(unitPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("removing unit file: %w", err)
	}

	_ = systemctl("daemon-reload")
	fmt.Println("Service uninstalled.")
	return nil
}

func systemdStatus() error {
	cmd := exec.Command("systemctl", "--user", "status", unitName)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	_ = cmd.Run() // status returns non-zero for inactive services
	return nil
}

func systemdLogs() error {
	cmd := exec.Command("journalctl", "--user", "-u", unitName, "-n", "50", "--no-pager")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func systemctl(args ...string) error {
	fullArgs := append([]string{"--user"}, args...)
	cmd := exec.Command("systemctl", fullArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("systemctl %v: %w", args, err)
	}
	return nil
}

func userUnitDir() (string, error) {
	u, err := user.Current()
	if err != nil {
		return "", fmt.Errorf("getting current user: %w", err)
	}
	// XDG standard: ~/.config/systemd/user/
	configDir := os.Getenv("XDG_CONFIG_HOME")
	if configDir == "" {
		configDir = filepath.Join(u.HomeDir, ".config")
	}
	return filepath.Join(configDir, "systemd", "user"), nil
}
