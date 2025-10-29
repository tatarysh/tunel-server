
package main

import (
	"crypto/rsa"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
)

// Configuration variables, set in main.go from environment or defaults.
var (
	ServerHost       = "my-host.com" // Default value
	RelaySubdomain   = "relay"       // Default value
	APISubdomain     = "api"         // Default value
)

// --- Configuration Constants ---
const (
	JWTLeaseDuration = 10 * time.Minute
	TunnelGracePeriod = 5 * time.Minute
)

// --- API Structures ---

// RegisterRequest is the body for POST /register
type RegisterRequest struct {
	PublicKey          string `json:"public_key"`
	RequestedSubdomain string `json:"requested_subdomain,omitempty"`
}

// RegisterResponse is the server's response for /register
type RegisterResponse struct {
	AssignedSubdomain string `json:"assigned_subdomain"`
	LeaseJWT          string `json:"lease_jwt"`
	RelayURL          string `json:"relay_url"`
}

// TunnelHandshake is the first message sent by the client after establishing a WebSocket connection
type TunnelHandshake struct {
	JWTLease    string `json:"jwt_lease"`
	Fingerprint string `json:"fingerprint"`
}

// --- Internal Structures ---

// Client stores information about a registered client
type Client struct {
	PublicKey          *rsa.PublicKey
	PublicKeyPEM       string
	Fingerprint        string
	Subdomain          string
	RegistrationTime time.Time
}

// ProxyRequest is a structure passed via channel to the goroutine handling the tunnel
type ProxyRequest struct {
	Request        *http.Request
	ResponseWriter http.ResponseWriter
	Done           chan struct{}
}

// Store is a thread-safe in-memory store for clients and active tunnels
type Store struct {
	sync.RWMutex
	clients       map[string]*Client       // Key: subdomain
	tunnels       map[string]*websocket.Conn // Key: subdomain
	proxyChannels map[string]chan *ProxyRequest // Key: subdomain
}
