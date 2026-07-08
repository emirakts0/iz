package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"
)

func main() {
	rate := flag.Int("rate", 1000, "lines per second")
	duration := flag.Int("duration", 0, "duration in seconds (0 = infinite)")
	output := flag.String("output", "", "output file path (empty = stdout)")
	flag.Parse()

	var f *os.File
	var err error
	if *output != "" {
		f, err = os.OpenFile(*output, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
		if err != nil {
			fmt.Fprintf(os.Stderr, "cannot open output: %v\n", err)
			os.Exit(1)
		}
		defer f.Close()
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt)

	interval := time.Second / time.Duration(*rate)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	endTime := time.Time{}
	if *duration > 0 {
		endTime = time.Now().Add(time.Duration(*duration) * time.Second)
	}

	var count int64

	for {
		select {
		case <-ticker.C:
			line := fmt.Sprintf(
				"%s [INFO] loadgen line %d message=test duration=1ms status=ok\n",
				time.Now().Format("2006-01-02T15:04:05.000Z0700"),
				count+1,
			)
			if f != nil {
				f.WriteString(line)
			} else {
				os.Stdout.WriteString(line)
			}
			count++
		case <-sigCh:
			return
		default:
			if *duration > 0 && time.Now().After(endTime) {
				return
			}
		}
	}
}
