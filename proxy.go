package main

import (
	"bufio"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// ProxyServer handles the proxy logic for routing traffic to tunnels.
type ProxyServer struct {
	store *Store
}

func NewProxyServer(store *Store) *ProxyServer {
	return &ProxyServer{store: store}
}

// proxyHandler is the main handler for incoming HTTP traffic.
func (p *ProxyServer) proxyHandler(w http.ResponseWriter, r *http.Request) {
	// Extract subdomain from Host header
	host := r.Host
	subdomain := ""
	if parts := strings.Split(host, "."); len(parts) > 2 {
		subdomain = parts[0]
	}

	if subdomain == "" || subdomain == APISubdomain || subdomain == RelaySubdomain {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Welcome to Tunel Server Control Plane."))
		return
	}

	// Find the active proxy channel for this subdomain
	proxyChan, ok := p.store.GetProxyChannel(subdomain)
	if !ok {
		http.Error(w, fmt.Sprintf("No active tunnel for subdomain: %s", subdomain), http.StatusBadGateway)
		return
	}

	// Create a proxy request and a channel for signaling completion
	proxyReq := &ProxyRequest{
		Request:        r,
		ResponseWriter: w,
		Done:           make(chan struct{}),
	}

	// Send the request to the goroutine handling the tunnel
	select {
	case proxyChan <- proxyReq:
		// Request sent, wait for it to be handled
	case <-time.After(5 * time.Second):
		http.Error(w, "Tunnel is not responding", http.StatusGatewayTimeout)
		return
	}

	// Wait until the request is fully handled (response sent)
	// or until timeout.
	select {
	case <-proxyReq.Done:
		// All OK, response has been sent.
	case <-time.After(60 * time.Second):		// Longer timeout for client response
		// This happens if the client does not respond within the given time.
		// We cannot send an error header anymore, as it has probably already been sent.
		fmt.Printf("[Proxy] Timeout while waiting for response from tunnel for %s\n", subdomain)
	}
}

// --- io.ReadWriter Adapter for WebSocket ---

// websocketReadWriter allows treating a WebSocket connection as an io.ReadWriteCloser.
type websocketReadWriter struct {
	conn *websocket.Conn
	br   *bufio.Reader
	rcv_buffer []byte
}

func (ws *websocketReadWriter) Read(p []byte) (n int, err error) {
	for len(ws.rcv_buffer) == 0 {
		msg_type, msg, err := ws.conn.ReadMessage()
		if err != nil {
			return 0, err
		}
		if msg_type != websocket.BinaryMessage {
			continue
		}
		ws.rcv_buffer = msg
		if ws.br == nil {
			ws.br = bufio.NewReader(ws)
		} else {
			ws.br.Reset(ws)
		}
	}

	n = copy(p, ws.rcv_buffer)
	ws.rcv_buffer = ws.rcv_buffer[n:]
	return n, nil
}

func (ws *websocketReadWriter) Write(p []byte) (n int, err error) {
	err = ws.conn.WriteMessage(websocket.BinaryMessage, p)
	if err != nil {
		return 0, err
	}
	return len(p), nil
}
