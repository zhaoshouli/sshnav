package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	flag "github.com/spf13/pflag"
	"github.com/zhaoshouli/sshnav/internal/config"
	"github.com/zhaoshouli/sshnav/internal/ui"
)

func main() {
	configPath := flag.StringP("config", "c", "", "SSH config file (default: ~/.ssh/config)")
	flag.Parse()

	path := *configPath
	if path == "" {
		var err error
		path, err = config.DefaultConfigPath()
		if err != nil {
			fmt.Fprintf(os.Stderr, "sshnav: %v\n", err)
			os.Exit(1)
		}
	}

	m, err := ui.New(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sshnav: load config: %v\n", err)
		os.Exit(1)
	}

	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "sshnav: %v\n", err)
		os.Exit(1)
	}
}
