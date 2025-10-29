
package main

import (
	"fmt"

	"github.com/gorilla/websocket"
)

// NewStore creates a new in-memory store instance.
func NewStore() *Store {
	return &Store{
		clients:       make(map[string]*Client),
		tunnels:       make(map[string]*websocket.Conn),
		proxyChannels: make(map[string]chan *ProxyRequest),
	}
}

// --- Client Methods ---

func (s *Store) AddClient(client *Client) {
	s.Lock()
	defer s.Unlock()
	s.clients[client.Subdomain] = client
}

func (s *Store) GetClientBySubdomain(subdomain string) (*Client, bool) {
	s.RLock()
	defer s.RUnlock()
	client, ok := s.clients[subdomain]
	return client, ok
}

func (s *Store) GetClientByFingerprint(fingerprint string) (*Client, bool) {
	s.RLock()
	defer s.RUnlock()
	for _, client := range s.clients {
		if client.Fingerprint == fingerprint {
			return client, true
		}
	}
	return nil, false
}

// --- Tunnel Methods ---

func (s *Store) AddTunnel(subdomain string, conn *websocket.Conn) chan *ProxyRequest {
	s.Lock()
	defer s.Unlock()
	s.tunnels[subdomain] = conn
	// Create a channel for proxy requests and store it
	proxyChan := make(chan *ProxyRequest, 10) // Buffered channel
	s.proxyChannels[subdomain] = proxyChan
	fmt.Printf("[Store] Tunnel for subdomain '%s' has been added and is active.\n", subdomain)
	return proxyChan
}

func (s *Store) RemoveTunnel(subdomain string) {
	s.Lock()
	defer s.Unlock()
	// Close the connection if it still exists
	if conn, ok := s.tunnels[subdomain]; ok {
		conn.Close()
		delete(s.tunnels, subdomain)
	}
	// Close and remove the proxy channel
	if ch, ok := s.proxyChannels[subdomain]; ok {
		close(ch)
		delete(s.proxyChannels, subdomain)
	}
	fmt.Printf("[Store] Tunnel for subdomain '%s' has been removed.\n", subdomain)
}

func (s *Store) GetProxyChannel(subdomain string) (chan *ProxyRequest, bool) {
	s.RLock()
	defer s.RUnlock()
	ch, ok := s.proxyChannels[subdomain]
	return ch, ok
}
