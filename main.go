package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"minishell/internal"
	"os"
	"os/signal"
	"strings"
	"syscall"
)

func main() {
	r := bufio.NewReader(os.Stdin)

	sigCh := make(chan os.Signal, 1) // receives OS signals
	lineCh := make(chan string)      // receives input lines
	cancelCh := make(chan struct{})  // signals command cancellation

	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		for sig := range sigCh {
			if sig == syscall.SIGTERM {
				close(lineCh)
			}
			select {
			case cancelCh <- struct{}{}:
			default:
				fmt.Println()
			}
		}
	}()

	go func() {
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				if err == io.EOF {
					close(lineCh)
					return
				}
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
			lineCh <- line
		}
	}()

	pm := internal.NewProcessManager()
	for line := range lineCh {
		ctx, cancel := context.WithCancel(context.Background())
		doneCh := make(chan struct{})
		go func() {
			pm.ParseLine(ctx, strings.TrimSuffix(line, "\n"), os.Stdout, os.Stderr)
			close(doneCh)
		}()
		select {
		case <-doneCh:
		case <-cancelCh:
		}
		cancel()
		<-doneCh
	}
}
