package logger

import (
	"fmt"
	"log"
	"os"
	"sync/atomic"
	"time"
)

const (
	eventsChanSize = 100
	writeDelay     = 1500 * time.Millisecond
)

type EventLogger struct {
	eventsChan chan string
	done       chan struct{}
	file       *os.File
	draining   atomic.Bool
}

func NewEventLogger(filePath string) (*EventLogger, error) {
	file, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open event log file %s: %w", filePath, err)
	}
	return &EventLogger{
		eventsChan: make(chan string, eventsChanSize),
		done:       make(chan struct{}),
		file:       file,
	}, nil
}

func (el *EventLogger) LogEvent(event string) {
	select {
	case el.eventsChan <- event:
	default:
		log.Printf("[event-logger] WARNING: channel is full, event dropped: %q", event)
	}
}

func (el *EventLogger) Start() {
	go el.worker()
}

func (el *EventLogger) worker() {
	defer close(el.done)

	for event := range el.eventsChan {
		if !el.draining.Load() {
			time.Sleep(writeDelay)
		}
		el.write(event)
	}
	if err := el.file.Close(); err != nil {
		log.Printf("[event-logger] close file: %v", err)
	}
}

func (el *EventLogger) write(event string) {
	if _, err := fmt.Fprintf(el.file, "[%s] %s\n", time.Now().Format(time.RFC3339), event); err != nil {
		log.Printf("[event-logger] write: %v", err)
	}
}

func (el *EventLogger) Stop() {
	el.draining.Store(true)
	close(el.eventsChan)
	<-el.done
	log.Println("[event-logger] stopped")
}
