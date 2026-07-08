package main

import (
	"bufio"
	"fmt"
	"math/rand"
	"os"
	"time"
)

var levels = []string{"TRACE", "DEBUG", "INFO", "WARN", "ERROR", "FATAL"}
var components = []string{"http", "db", "auth", "cache", "scheduler", "gateway", "worker"}
var messages = []string{
	"request processed successfully",
	"connection established to %s:%d",
	"timeout waiting for response from %s",
	"query executed in %.2fms",
	"authentication failed for user %s",
	"retry attempt %d/%d for %s",
	"circuit breaker opened for %s",
	"cache miss for key %s",
	"batch job %s completed with %d records",
	"rate limit exceeded for %s",
	"TLS handshake error: %s",
	"memory usage at %.1f%%",
	"shutdown signal received, draining %d connections",
	"schema migration %d applied",
	"health check failed: %s",
	"panic: nil pointer dereference",
	"recovered from panic in goroutine %d",
	"deadlock detected in %s",
	"file not found: %s",
	"permission denied: %s",
}

var users = []string{"admin", "operator", "bot-svc", "monitor", "emir", "guest"}
var hosts = []string{"db-primary.local", "redis-01", "kafka-3", "elastic-02", "api-gateway"}
var files = []string{"/etc/config.yaml", "/var/log/app.log", "/tmp/socket.sock", "/data/backup.sql"}
var errs = []string{"connection reset by peer", "no route to host", "bad certificate", "EOF", "i/o timeout", "disk full", "out of memory"}

func genLine(r *rand.Rand) string {
	now := time.Now()
	level := levels[r.Intn(len(levels))]
	comp := components[r.Intn(len(components))]
	msg := messages[r.Intn(len(messages))]

	args := make([]any, 0, 4)
	switch {
	case msg == "connection established to %s:%d":
		args = append(args, hosts[r.Intn(len(hosts))], r.Intn(65535))
	case msg == "timeout waiting for response from %s":
		args = append(args, hosts[r.Intn(len(hosts))])
	case msg == "query executed in %.2fms":
		args = append(args, float64(r.Intn(5000))/10.0)
	case msg == "authentication failed for user %s":
		args = append(args, users[r.Intn(len(users))])
	case msg == "retry attempt %d/%d for %s":
		args = append(args, r.Intn(3)+1, 3, hosts[r.Intn(len(hosts))])
	case msg == "circuit breaker opened for %s":
		args = append(args, hosts[r.Intn(len(hosts))])
	case msg == "cache miss for key %s":
		args = append(args, fmt.Sprintf("user:%d:session", r.Intn(10000)))
	case msg == "batch job %s completed with %d records":
		args = append(args, comp, r.Intn(500000))
	case msg == "rate limit exceeded for %s":
		args = append(args, users[r.Intn(len(users))])
	case msg == "TLS handshake error: %s":
		args = append(args, errs[r.Intn(len(errs))])
	case msg == "memory usage at %.1f%%":
		args = append(args, 60.0+float64(r.Intn(35))+float64(r.Intn(10))/10.0)
	case msg == "shutdown signal received, draining %d connections":
		args = append(args, r.Intn(5000))
	case msg == "schema migration %d applied":
		args = append(args, r.Intn(100)+1)
	case msg == "health check failed: %s":
		args = append(args, errs[r.Intn(len(errs))])
	case msg == "panic: nil pointer dereference":
		// no args
	case msg == "recovered from panic in goroutine %d":
		args = append(args, r.Intn(1000))
	case msg == "deadlock detected in %s":
		args = append(args, comp)
	case msg == "file not found: %s":
		args = append(args, files[r.Intn(len(files))])
	case msg == "permission denied: %s":
		args = append(args, users[r.Intn(len(users))])
	}

	var line string
	if len(args) > 0 {
		line = fmt.Sprintf(msg, args...)
	} else {
		line = msg
	}

	ts := now.Format("2006-01-02T15:04:05.000")
	return fmt.Sprintf("%s [%s] [%s] %s", ts, level, comp, line)
}

func genHuge(path string, lines int) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriterSize(f, 256*1024)
	r := rand.New(rand.NewSource(42))
	for i := 0; i < lines; i++ {
		w.WriteString(genLine(r))
		w.WriteByte('\n')
		if i%100000 == 0 && i > 0 {
			fmt.Fprintf(os.Stderr, "  wrote %d lines...\n", i)
		}
	}
	return w.Flush()
}

func genLive(path string, interval time.Duration) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	w := bufio.NewWriterSize(f, 256*1024)
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	batch := 1 + r.Intn(20)
	for range ticker.C {
		for j := 0; j < batch; j++ {
			w.WriteString(genLine(r))
			w.WriteByte('\n')
		}
		w.Flush()
		batch = 1 + r.Intn(20)
	}
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: genlog huge <file> <line-count> | genlog live <file> [interval-ms]\n")
		os.Exit(1)
	}

	cmd := os.Args[1]
	switch cmd {
	case "huge":
		if len(os.Args) < 4 {
			fmt.Fprintf(os.Stderr, "usage: genlog huge <file> <line-count>\n")
			os.Exit(1)
		}
		file := os.Args[2]
		var lines int
		fmt.Sscanf(os.Args[3], "%d", &lines)
		fmt.Printf("Generating %d lines to %s...\n", lines, file)
		if err := genHuge(file, lines); err != nil {
			panic(err)
		}
		fmt.Println("Done.")

	case "live":
		if len(os.Args) < 3 {
			fmt.Fprintf(os.Stderr, "usage: genlog live <file> [interval-ms]\n")
			os.Exit(1)
		}
		file := os.Args[2]
		interval := 500 * time.Millisecond
		if len(os.Args) >= 4 {
			var ms int
			fmt.Sscanf(os.Args[3], "%d", &ms)
			interval = time.Duration(ms) * time.Millisecond
		}
		fmt.Printf("Writing to %s every %v (Ctrl+C to stop)\n", file, interval)
		genLive(file, interval)

	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", cmd)
		os.Exit(1)
	}
}
