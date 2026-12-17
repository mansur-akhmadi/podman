//go:build !remote

package libpod

import (
	"io"
	"net"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// timeWaitPort returns a TCP port on 127.0.0.1 that has a connection in
// TIME_WAIT and no other socket bound to it.
func timeWaitPort(t *testing.T) uint16 {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer l.Close()
	client, err := net.Dial("tcp4", l.Addr().String())
	require.NoError(t, err)
	server, err := l.Accept()
	require.NoError(t, err)
	// The side that closes first ends up in TIME_WAIT.
	require.NoError(t, server.Close())
	_, err = client.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF)
	require.NoError(t, client.Close())
	port := uint16(l.Addr().(*net.TCPAddr).Port)

	// A plain bind must fail, otherwise the test does not cover anything.
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	require.NoError(t, err)
	defer unix.Close(fd)
	require.ErrorIs(t, unix.Bind(fd, &unix.SockaddrInet4{Port: int(port), Addr: [4]byte{127, 0, 0, 1}}), unix.EADDRINUSE)
	return port
}

func TestBindPortTimeWait(t *testing.T) {
	for _, tt := range []struct {
		name        string
		hostIP      string
		forceListen bool
	}{
		{name: "ipv4", hostIP: "127.0.0.1"},
		{name: "dual-stack", hostIP: ""},
		{name: "ipv4 listen", hostIP: "127.0.0.1", forceListen: true},
		{name: "dual-stack listen", hostIP: "", forceListen: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			port := timeWaitPort(t)
			sctpWarning := true

			f, err := bindPort("tcp", tt.hostIP, port, false, &sctpWarning, tt.forceListen)
			require.NoError(t, err)
			defer f.Close()

			// The reservation must still conflict with other sockets.
			_, err = bindPort("tcp", tt.hostIP, port, false, &sctpWarning, false)
			require.ErrorIs(t, err, unix.EADDRINUSE)
			_, err = net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port))))
			require.ErrorIs(t, err, unix.EADDRINUSE)
		})
	}
}
