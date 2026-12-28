package startup

import (
	"context"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	dependencyName   = "database"
	failedAttempts   = 2
	cancelAfterWait  = 2 * firstPause
	errNotYetStarted = checkError("not yet started")
)

type checkError string

func (e checkError) Error() string {
	return string(e)
}

type recordingHandler struct {
	records []slog.Record
}

func (h *recordingHandler) Enabled(context.Context, slog.Level) bool {
	return true
}

func (h *recordingHandler) Handle(_ context.Context, record slog.Record) error {
	h.records = append(h.records, record)
	return nil
}

func (h *recordingHandler) WithAttrs([]slog.Attr) slog.Handler {
	return h
}

func (h *recordingHandler) WithGroup(string) slog.Handler {
	return h
}

func recordAttrs(t *testing.T, record slog.Record) map[string]slog.Value {
	t.Helper()

	attrs := make(map[string]slog.Value)
	record.Attrs(func(a slog.Attr) bool {
		attrs[a.Key] = a.Value
		return true
	})
	return attrs
}

func withRecordingHandler(t *testing.T) *recordingHandler {
	t.Helper()

	handler := &recordingHandler{}
	previous := slog.Default()
	slog.SetDefault(slog.New(handler))
	t.Cleanup(func() {
		slog.SetDefault(previous)
	})
	return handler
}

func TestWaitFor(t *testing.T) {
	t.Run("ready at once calls once and logs nothing", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			handler := withRecordingHandler(t)
			calls := 0

			err := WaitFor(t.Context(), dependencyName, func(context.Context) error {
				calls++
				return nil
			})

			require.NoError(t, err)
			assert.Equal(t, 1, calls)
			assert.Empty(t, handler.records)
		})
	})

	t.Run("ready after failures warns per failure then reports ready", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			handler := withRecordingHandler(t)
			calls := 0

			err := WaitFor(t.Context(), dependencyName, func(context.Context) error {
				calls++
				if calls <= failedAttempts {
					return errNotYetStarted
				}
				return nil
			})

			require.NoError(t, err)
			assert.Equal(t, failedAttempts+1, calls)
			require.Len(t, handler.records, failedAttempts+1)
			first, second, ready := handler.records[0], handler.records[1], handler.records[2]
			assert.Equal(t, slog.LevelWarn, first.Level)
			assert.Equal(t, "dependency not ready", first.Message)
			assert.Equal(t, dependencyName, recordAttrs(t, first)["dependency"].String())
			assert.Equal(t, slog.LevelWarn, second.Level)
			assert.Equal(t, "dependency not ready", second.Message)
			assert.Equal(t, slog.LevelInfo, ready.Level)
			assert.Equal(t, "dependency ready", ready.Message)
			assert.Equal(t, dependencyName, recordAttrs(t, ready)["dependency"].String())
		})
	})

	t.Run("never ready returns the last check error after the total wait", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			withRecordingHandler(t)
			start := time.Now()

			err := WaitFor(t.Context(), dependencyName, func(context.Context) error {
				return errNotYetStarted
			})

			require.ErrorIs(t, err, errNotYetStarted)
			assert.GreaterOrEqual(t, time.Since(start), totalWait)
			assert.LessOrEqual(t, time.Since(start), totalWait+attemptTimeout)
		})
	})

	t.Run("hanging check is cut off and tried again", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			withRecordingHandler(t)
			calls := 0
			var firstErr error
			start := time.Now()

			err := WaitFor(t.Context(), dependencyName, func(ctx context.Context) error {
				calls++
				if calls > 1 {
					return nil
				}
				<-ctx.Done()
				firstErr = ctx.Err()
				return firstErr
			})

			require.NoError(t, err)
			assert.Equal(t, 2, calls)
			require.ErrorIs(t, firstErr, context.DeadlineExceeded)
			assert.Equal(t, attemptTimeout+firstPause, time.Since(start))
		})
	})

	t.Run("cancelled parent context returns promptly", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			withRecordingHandler(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			time.AfterFunc(cancelAfterWait, cancel)
			start := time.Now()

			err := WaitFor(ctx, dependencyName, func(context.Context) error {
				return errNotYetStarted
			})

			require.ErrorIs(t, err, context.Canceled)
			assert.Equal(t, cancelAfterWait, time.Since(start))
		})
	})
}
