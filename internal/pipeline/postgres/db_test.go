package postgres

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"claude-memory-sync/internal/domain"
)

const (
	anyLoopbackPort    = "127.0.0.1:0"
	beforeFirstRetry   = 500 * time.Millisecond
	databaseStartDelay = 200 * time.Millisecond
	connectionDeadline = 5 * time.Second
)

func TestOpen(t *testing.T) {
	t.Run("invalid url fails at once without showing the password", func(t *testing.T) {
		password := "kr%zet"
		start := time.Now()

		db, err := Open(t.Context(), "postgres://pipeline:"+password+"@"+anyLoopbackPort+"/pipeline")

		require.ErrorIs(t, err, domain.ErrValidation)
		assert.Nil(t, db)
		var parseErr *pgconn.ParseConfigError
		assert.NotErrorAs(t, err, &parseErr)
		assert.NotContains(t, err.Error(), password)
		assert.Less(t, time.Since(start), beforeFirstRetry)
	})

	t.Run("database that accepts connections later is waited for", func(t *testing.T) {
		reserved, err := net.ListenTCP("tcp", net.TCPAddrFromAddrPort(netip.MustParseAddrPort(anyLoopbackPort)))
		require.NoError(t, err)
		address := reserved.Addr().String()
		require.NoError(t, reserved.Close())
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		opened := make(chan error, 1)

		go func() {
			_, err := Open(ctx, "postgres://pipeline@"+address+"/pipeline?sslmode=disable")
			opened <- err
		}()
		time.Sleep(databaseStartDelay)
		listener, err := net.ListenTCP("tcp", net.TCPAddrFromAddrPort(netip.MustParseAddrPort(address)))
		require.NoError(t, err)
		defer func() { require.NoError(t, listener.Close()) }()
		require.NoError(t, listener.SetDeadline(time.Now().Add(connectionDeadline)))
		connection, err := listener.Accept()
		require.NoError(t, err)
		cancel()

		require.ErrorIs(t, <-opened, context.Canceled)
		require.NoError(t, connection.Close())
	})
}
