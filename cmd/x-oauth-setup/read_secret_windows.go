//go:build windows

package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

func readSecret(prompt string) (string, error) {
	handle, err := windows.GetStdHandle(windows.STD_INPUT_HANDLE)
	if err != nil {
		return "", fmt.Errorf("get console input handle: %w", err)
	}

	var originalMode uint32
	if err := windows.GetConsoleMode(handle, &originalMode); err != nil {
		return "", fmt.Errorf("read console mode: %w", err)
	}
	if err := windows.SetConsoleMode(handle, originalMode&^windows.ENABLE_ECHO_INPUT); err != nil {
		return "", fmt.Errorf("disable console echo: %w", err)
	}
	defer windows.SetConsoleMode(handle, originalMode)

	fmt.Print(prompt)
	value, readErr := bufio.NewReader(os.Stdin).ReadString('\n')
	fmt.Println()
	if readErr != nil {
		return "", fmt.Errorf("read client secret: %w", readErr)
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("client secret is required")
	}
	return value, nil
}
