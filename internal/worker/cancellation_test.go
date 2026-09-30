package worker

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/AhsokaTano26/NikuCooker/pkg/protocol"
)

func TestUnresponsiveWorkerHelper(t *testing.T) {
	if os.Getenv("NIKU_WORKER_TEST_HELPER") != "1" {
		return
	}
	time.Sleep(time.Minute)
	os.Exit(0)
}

func TestControlRequestBlockedOnStdinIsBounded(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestUnresponsiveWorkerHelper$")
	cmd.Env = append(os.Environ(), "NIKU_WORKER_TEST_HELPER=1")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	w := &Worker{cfg: Config{StallTimeout: 100 * time.Millisecond, ShutdownTimeout: 50 * time.Millisecond, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}, cmd: cmd, stdin: stdin, writer: protocol.NewWriter(stdin), stderr: newRingBuffer(5), state: StateReady, pending: map[string]*call{}, exited: make(chan struct{})}
	go w.reap()
	t.Cleanup(func() { _ = w.Kill() })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := w.Call(ctx, protocol.MethodCancel, strings.Repeat("x", 2<<20), nil); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("unresponsive call succeeded")
		}
	case <-time.After(time.Second):
		_ = w.Kill()
		<-done
		t.Fatal("control request blocked on stdin ignored cancellation")
	}
}

func TestUnresponsiveWorkerCancellationIsBounded(t *testing.T) {
	for _, method := range []string{protocol.MethodCancel, protocol.MethodASRTranscribe} {
		t.Run(method, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestUnresponsiveWorkerHelper$")
			cmd.Env = append(os.Environ(), "NIKU_WORKER_TEST_HELPER=1")
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			w := &Worker{cfg: Config{StallTimeout: 100 * time.Millisecond, ShutdownTimeout: 50 * time.Millisecond, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}, cmd: cmd, writer: protocol.NewWriter(io.Discard), stderr: newRingBuffer(5), state: StateReady, pending: map[string]*call{}, exited: make(chan struct{})}
			go w.reap()
			t.Cleanup(func() { _ = w.Kill() })
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
			defer cancel()
			done := make(chan error, 1)
			go func() { _, err := w.Call(ctx, method, nil, nil); done <- err }()
			select {
			case err := <-done:
				if err == nil {
					t.Fatal("unresponsive call succeeded")
				}
			case <-time.After(time.Second):
				_ = w.Kill()
				<-done
				t.Fatal("cancellation recursively waited beyond its deadline")
			}
			select {
			case <-w.exited:
			case <-time.After(time.Second):
				t.Fatal("unresponsive worker was not killed")
			}
		})
	}
}

func TestAcknowledgedCancellationKeepsWorkerReusable(t *testing.T) {
	w := cancellationAcknowledgementWorker(t, true)
	if w.State() != StateReady {
		t.Fatalf("acknowledged cancellation left state %s", w.State())
	}
	select {
	case <-w.exited:
		t.Fatal("healthy worker killed after acknowledging cancel")
	default:
	}
}

func TestCancellationAcknowledgementWithoutTargetTerminalKillsWorker(t *testing.T) {
	w := cancellationAcknowledgementWorker(t, false)
	select {
	case <-w.exited:
	case <-time.After(time.Second):
		t.Fatal("cancel acknowledgement without a target terminal event left the worker running")
	}
	if w.State() == StateReady {
		t.Fatal("worker still processing an abandoned target was marked reusable")
	}
}

func cancellationAcknowledgementWorker(t *testing.T, targetSettled bool) *Worker {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestUnresponsiveWorkerHelper$")
	cmd.Env = append(os.Environ(), "NIKU_WORKER_TEST_HELPER=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	r, writer := io.Pipe()
	w := &Worker{cfg: Config{StallTimeout: time.Second, ShutdownTimeout: time.Second, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}, cmd: cmd, writer: protocol.NewWriter(writer), stderr: newRingBuffer(5), state: StateReady, pending: map[string]*call{}, exited: make(chan struct{})}
	go w.reap()
	t.Cleanup(func() { _ = writer.Close(); _ = r.Close(); _ = w.Kill() })
	go func() {
		reader := bufio.NewReader(r)
		for {
			line, err := reader.ReadBytes('\n')
			if err != nil {
				return
			}
			req, err := protocol.DecodeRequest(line)
			if err != nil {
				return
			}
			if req.Method == protocol.MethodCancel {
				params, ok := req.Params.(map[string]any)
				if !ok {
					return
				}
				target, _ := params["target_id"].(string)
				if targetSettled {
					w.deliver(target, &protocol.ResultEvent{ID: target, Result: []byte(`{}`)})
				}
				w.deliver(req.ID, &protocol.ResultEvent{ID: req.ID, Result: []byte(`{"cancelled":true}`)})
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := w.Call(ctx, protocol.MethodASRTranscribe, nil, nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancellation lost its cause: %v", err)
	}
	return w
}
