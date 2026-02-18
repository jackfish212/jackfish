package channels

import (
	"bytes"
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTerminalClient_New(t *testing.T) {
	t.Run("default options", func(t *testing.T) {
		client := NewTerminalClient()
		if client == nil {
			t.Fatal("expected client to be created")
		}
		if client.prompt != "> " {
			t.Errorf("expected default prompt '> ', got %q", client.prompt)
		}
	})

	t.Run("custom prompt", func(t *testing.T) {
		client := NewTerminalClient(WithPrompt(">>> "))
		if client.prompt != ">>> " {
			t.Errorf("expected prompt '>>> ', got %q", client.prompt)
		}
	})
}

func TestTerminalClient_SendText(t *testing.T) {
	t.Run("output to writer", func(t *testing.T) {
		var output bytes.Buffer
		client := NewTerminalClient(WithIO(nil, &output))

		err := client.SendText(context.Background(), "local", "Hello, World!")
		if err != nil {
			t.Fatalf("SendText failed: %v", err)
		}

		if !strings.Contains(output.String(), "Hello, World!") {
			t.Errorf("expected output to contain 'Hello, World!', got %q", output.String())
		}
	})

	t.Run("nil output", func(t *testing.T) {
		client := NewTerminalClient(WithIO(nil, nil))

		err := client.SendText(context.Background(), "local", "test")
		if err == nil {
			t.Error("expected error for nil output")
		}
	})
}

func TestTerminalClient_StartStop(t *testing.T) {
	t.Run("start and stop", func(t *testing.T) {
		input := strings.NewReader("")
		var output bytes.Buffer
		client := NewTerminalClient(WithIO(input, &output))

		ctx := context.Background()
		err := client.Start(ctx)
		if err != nil {
			t.Fatalf("Start failed: %v", err)
		}

		if !client.IsRunning() {
			t.Error("expected client to be running")
		}

		// Stop should succeed
		err = client.Stop()
		if err != nil {
			t.Fatalf("Stop failed: %v", err)
		}

		if client.IsRunning() {
			t.Error("expected client to be stopped")
		}
	})

	t.Run("double start", func(t *testing.T) {
		input := strings.NewReader("")
		var output bytes.Buffer
		client := NewTerminalClient(WithIO(input, &output))

		ctx := context.Background()
		_ = client.Start(ctx)

		err := client.Start(ctx)
		if err == nil {
			t.Error("expected error for double start")
		}

		_ = client.Stop()
	})

	t.Run("double stop", func(t *testing.T) {
		input := strings.NewReader("")
		var output bytes.Buffer
		client := NewTerminalClient(WithIO(input, &output))

		ctx := context.Background()
		_ = client.Start(ctx)
		_ = client.Stop()

		// Second stop should not error
		err := client.Stop()
		if err != nil {
			t.Fatalf("second Stop should not error: %v", err)
		}
	})
}

func TestTerminalClient_InputTriggersHandler(t *testing.T) {
	t.Run("handler receives message", func(t *testing.T) {
		input := strings.NewReader("hello\n")
		var output bytes.Buffer
		client := NewTerminalClient(WithIO(input, &output))

		var receivedMsg *InboundMessage
		var mu sync.Mutex
		client.SetMessageHandler(func(msg *InboundMessage) {
			mu.Lock()
			defer mu.Unlock()
			receivedMsg = msg
		})

		ctx := context.Background()
		err := client.Start(ctx)
		if err != nil {
			t.Fatalf("Start failed: %v", err)
		}

		// Wait for message to be processed
		time.Sleep(100 * time.Millisecond)

		mu.Lock()
		msg := receivedMsg
		mu.Unlock()

		if msg == nil {
			t.Fatal("expected handler to receive message")
		}

		if msg.Content != "hello" {
			t.Errorf("expected content 'hello', got %q", msg.Content)
		}

		if msg.ChatID != "local" {
			t.Errorf("expected ChatID 'local', got %q", msg.ChatID)
		}

		if msg.ChatType != "p2p" {
			t.Errorf("expected ChatType 'p2p', got %q", msg.ChatType)
		}

		_ = client.Stop()
	})

	t.Run("empty lines are skipped", func(t *testing.T) {
		input := strings.NewReader("\n\nhello\n")
		var output bytes.Buffer
		client := NewTerminalClient(WithIO(input, &output))

		callCount := 0
		client.SetMessageHandler(func(msg *InboundMessage) {
			callCount++
		})

		ctx := context.Background()
		_ = client.Start(ctx)

		time.Sleep(100 * time.Millisecond)

		if callCount != 1 {
			t.Errorf("expected handler to be called once, got %d", callCount)
		}

		_ = client.Stop()
	})
}

func TestTerminalClient_ExitCommands(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"exit command", "exit\n"},
		{"quit command", "quit\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := strings.NewReader(tt.input)
			var output bytes.Buffer
			client := NewTerminalClient(WithIO(input, &output))

			handlerCalled := false
			client.SetMessageHandler(func(msg *InboundMessage) {
				handlerCalled = true
			})

			ctx := context.Background()
			_ = client.Start(ctx)

			// Wait for exit to be processed
			time.Sleep(100 * time.Millisecond)

			if handlerCalled {
				t.Error("handler should not be called for exit command")
			}

			if client.IsRunning() {
				t.Error("client should be stopped after exit command")
			}
		})
	}
}

func TestTerminalClient_EOF(t *testing.T) {
	t.Run("EOF stops client", func(t *testing.T) {
		// Empty reader will immediately return EOF
		input := strings.NewReader("")
		var output bytes.Buffer
		client := NewTerminalClient(WithIO(input, &output))

		client.SetMessageHandler(func(msg *InboundMessage) {})

		ctx := context.Background()
		_ = client.Start(ctx)

		// Wait for EOF to be processed
		time.Sleep(100 * time.Millisecond)

		if client.IsRunning() {
			t.Error("client should be stopped after EOF")
		}
	})
}

func TestTerminalClient_MessageID(t *testing.T) {
	t.Run("unique message IDs", func(t *testing.T) {
		input := strings.NewReader("first\nsecond\n")
		var output bytes.Buffer
		client := NewTerminalClient(WithIO(input, &output))

		var msgIDs []string
		var mu sync.Mutex
		client.SetMessageHandler(func(msg *InboundMessage) {
			mu.Lock()
			defer mu.Unlock()
			msgIDs = append(msgIDs, msg.MessageID)
		})

		ctx := context.Background()
		_ = client.Start(ctx)

		time.Sleep(100 * time.Millisecond)

		mu.Lock()
		ids := msgIDs
		mu.Unlock()

		if len(ids) != 2 {
			t.Fatalf("expected 2 messages, got %d", len(ids))
		}

		if ids[0] == ids[1] {
			t.Error("message IDs should be unique")
		}

		// Check ID format
		for _, id := range ids {
			if !strings.HasPrefix(id, "terminal:") {
				t.Errorf("message ID should start with 'terminal:', got %q", id)
			}
		}

		_ = client.Stop()
	})
}

func TestTerminalClient_ContextCancellation(t *testing.T) {
	t.Run("context cancel while reading", func(t *testing.T) {
		// Use a reader that has data but then blocks
		// Write data before starting, then close to trigger EOF
		pr, pw := io.Pipe()
		var output bytes.Buffer
		client := NewTerminalClient(WithIO(pr, &output))

		var receivedContent string
		var mu sync.Mutex
		client.SetMessageHandler(func(msg *InboundMessage) {
			mu.Lock()
			defer mu.Unlock()
			receivedContent = msg.Content
		})

		ctx, cancel := context.WithCancel(context.Background())
		_ = client.Start(ctx)

		// Write a message and close the pipe
		go func() {
			pw.Write([]byte("test message\n"))
			pw.Close()
		}()

		// Wait for message to be processed
		time.Sleep(100 * time.Millisecond)

		mu.Lock()
		content := receivedContent
		mu.Unlock()

		if content != "test message" {
			t.Errorf("expected content 'test message', got %q", content)
		}

		// Now cancel context
		cancel()

		// Wait for client to stop
		time.Sleep(100 * time.Millisecond)

		// Client should have stopped due to EOF (pipe closed)
		if client.IsRunning() {
			t.Error("client should be stopped")
		}
	})

	t.Run("Stop cancels internal context", func(t *testing.T) {
		input := strings.NewReader("")
		var output bytes.Buffer
		client := NewTerminalClient(WithIO(input, &output))

		client.SetMessageHandler(func(msg *InboundMessage) {})

		ctx := context.Background()
		_ = client.Start(ctx)

		// Stop should work even without canceling the parent context
		_ = client.Stop()

		if client.IsRunning() {
			t.Error("client should be stopped after Stop()")
		}
	})
}
