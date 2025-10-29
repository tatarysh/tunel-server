package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true }, // In production, set more restrictive origins
}

// RelayServer handles the Relay server logic.
type RelayServer struct {
	store    *Store
	pubKey *rsa.PublicKey // Server's public key for verifying its own JWTs
}

func NewRelayServer(store *Store, pubKey *rsa.PublicKey) *RelayServer {
	return &RelayServer{store: store, pubKey: pubKey}
}

// tunnelHandler handles incoming WebSocket connections.
func (s *RelayServer) tunnelHandler(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		fmt.Printf("[Relay] Error upgrading to WebSocket: %v\n", err)
		return
	}
	// The authentication and tunnel establishment process happens in a separate function
	go s.establishTunnel(conn)
}

// establishTunnel performs the full handshake process and maintains the tunnel.
func (s *RelayServer) establishTunnel(conn *websocket.Conn) {
	// Set a timeout for the entire handshake process
	conn.SetReadDeadline(time.Now().Add(30 * time.Second))

	// 1. Receive JWT and fingerprint from the client
	var handshake TunnelHandshake
	if err := conn.ReadJSON(&handshake); err != nil {
		fmt.Printf("[Relay] Error reading handshake: %v\n", err)
		conn.Close()
		return
	}

	// 2. Verify JWT
	claims, err := s.verifyJWT(handshake.JWTLease)
	if err != nil {
		fmt.Printf("[Relay] JWT verification error: %v\n", err)
		conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(4001, "Invalid JWT"))
		conn.Close()
		return
	}
	subdomain := claims["sub"].(string)
	fingerprint := claims["fp"].(string)

	if fingerprint != handshake.Fingerprint {
		fmt.Printf("[Relay] Fingerprint from JWT does not match the one provided in handshake\n")
		conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(4002, "Fingerprint mismatch"))
		conn.Close()
		return
	}

	// 3. Challenge-Response (Nonce)
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		conn.Close()
		return
	}
	// Send nonce to the client
	if err := conn.WriteMessage(websocket.TextMessage, nonce); err != nil {
		conn.Close()
		return
	}

	// 4. Receive the signed nonce
	_, signatureB64, err := conn.ReadMessage()
	if err != nil {
		conn.Close()
		return
	}
	signature, _ := base64.StdEncoding.DecodeString(string(signatureB64))

	// 5. Verify the signature
	client, ok := s.store.GetClientBySubdomain(subdomain)
	if !ok {
		conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(4003, "Client not found"))
		conn.Close()
		return
	}

	hashedNonce := sha256.Sum256(nonce)
	err = rsa.VerifyPKCS1v15(client.PublicKey, crypto.SHA256, hashedNonce[:], signature)
	if err != nil {
		fmt.Printf("[Relay] Nonce signature verification error: %v\n", err)
		conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(4004, "Invalid signature"))
		conn.Close()
		return
	}

	// --- Successful authentication ---
	fmt.Printf("[Relay] Successfully verified client for subdomain: %s\n", subdomain)
	conn.SetReadDeadline(time.Time{})

	// 6. Register the tunnel as active
	proxyChan := s.store.AddTunnel(subdomain, conn)
	defer s.store.RemoveTunnel(subdomain)

	// Set connection close handler
	conn.SetCloseHandler(func(code int, text string) error {
		fmt.Printf("[Relay] Connection for '%s' closed: %d %s\n", subdomain, code, text)
		// Tunnel removal is already handled by defer
		return nil
	})

	// 7. Maintain connection and handle requests from the proxy
	// This loop listens for HTTP requests coming from the ProxyServer
	// and forwards them to the client via the tunnel.
	for proxyReq := range proxyChan {
		fmt.Printf("[Relay] Forwarding request to %s: %s %s\n", subdomain, proxyReq.Request.Method, proxyReq.Request.URL.Path)

		// We use the WebSocket connection as an io.ReadWriteCloser
		wsConnIO := &websocketReadWriter{conn: conn}

		// Write the HTTP request to the tunnel
		if err := proxyReq.Request.Write(wsConnIO); err != nil {
			fmt.Printf("[Relay] Error writing request to tunnel for %s: %v\n", subdomain, err)
			proxyReq.ResponseWriter.WriteHeader(http.StatusBadGateway)
			close(proxyReq.Done)
			continue
		}

		// Read the HTTP response from the tunnel and write it to the ResponseWriter
		// This operation is blocking until the client sends back the full response.
		resp, err := http.ReadResponse(wsConnIO.br, proxyReq.Request)
		if err != nil {
			fmt.Printf("[Relay] Error reading response from tunnel for %s: %v\n", subdomain, err)
			proxyReq.ResponseWriter.WriteHeader(http.StatusBadGateway)
			close(proxyReq.Done)
			continue
		}
		defer resp.Body.Close()

		// Copy headers and status
		for k, vv := range resp.Header {
			for _, v := range vv {
				proxyReq.ResponseWriter.Header().Add(k, v)
			}
		}
		proxyReq.ResponseWriter.WriteHeader(resp.StatusCode)

		// Copy response body
		io.Copy(proxyReq.ResponseWriter, resp.Body)

		// Signal completion of request handling
		close(proxyReq.Done)
	}
}

func (s *RelayServer) verifyJWT(tokenString string) (jwt.MapClaims, error) {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return s.pubKey, nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(jwt.MapClaims); ok && token.Valid {
		return claims, nil
	}
	return nil, fmt.Errorf("invalid token")
}
