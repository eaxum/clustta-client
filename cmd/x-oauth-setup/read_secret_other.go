//go:build !windows

package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

func readSecret(prompt string) (string, error) {
	fmt.Print(prompt)
	value, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("read client secret: %w", err)
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("client secret is required")
	}
	return value, nil
}
