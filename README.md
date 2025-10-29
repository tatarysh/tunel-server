# Tunel Server

Tunel Server is a Go-based Control Plane and Relay system designed to provide secure, persistent tunnel connections for clients, enabling HTTP routing to dynamic subdomains. It acts as a central hub for client registration, JWT-based authentication, and intelligent request forwarding.

## Features

*   **Control Plane (HTTP API):**
    *   Client registration via `POST /register`.
    *   Public key fingerprinting (SHA256).
    *   Dynamic subdomain allocation (requested or random).
    *   Short-lived JWT (RS256) generation for lease management.
*   **Relay Server (WebSocket/TCP):**
    *   Persistent tunnel connections with clients.
    *   Secure challenge-response authentication using client's private key.
    *   Graceful session expiration for disconnected clients.
*   **Frontend Proxy:**
    *   Routes incoming HTTP requests (`*.my-host.com`) to active client tunnels based on subdomain.
    *   Proxies HTTP traffic over established WebSocket tunnels.
*   **Security:**
    *   TLS on all connections (HTTPS, WSS) handled by Caddy.
    *   Unique public key requirement for registration.
    *   Subdomain reuse restricted to the same public key.
    *   Short-lived JWTs for enhanced security.
*   **Technology Stack:**
    *   Go 1.22+
    *   WebSockets for tunneling (`gorilla/websocket`).
    *   JWT for authentication (`golang-jwt/jwt/v5`).
    *   In-memory store for client and tunnel data (extensible to Redis).
*   **Containerized Deployment:**
    *   `Dockerfile` for building the Go application.
    *   `docker-compose.yml` for orchestrating the application and Caddy reverse proxy.

## Architecture Overview

The system consists of three main components:

1.  **Control API (Port 8080):** Handles client registration. Clients send their public key and an optional requested subdomain. The server assigns a subdomain, generates a short-lived JWT, and stores client information.
2.  **Relay Server (Port 9090):** Manages WebSocket tunnel connections. Clients authenticate using the JWT and a challenge-response mechanism with their private key. Once authenticated, a persistent tunnel is established.
3.  **Frontend Proxy (Port 8081 - internal):** This component receives HTTP requests from the public internet (via Caddy). It identifies the target subdomain from the `Host` header, finds the corresponding active tunnel, and forwards the HTTP request over the WebSocket tunnel to the client. The client processes the request and sends the HTTP response back through the tunnel, which the proxy then returns to the original caller.

Caddy acts as the external-facing reverse proxy, handling TLS termination and routing traffic to the appropriate internal services (Control API, Relay Server, or Frontend Proxy).

## Setup and Running

### Prerequisites

*   Docker and Docker Compose installed.
*   Go 1.22+ (for local development/testing outside Docker, otherwise Docker handles it).

### 1. Configure your `hosts` file

For local development, you need to map the `my-host.com` domain and its subdomains to your local machine's IP address (usually `127.0.0.1`). Add the following lines to your `/etc/hosts` file (or `C:\Windows\System32\drivers\etc\hosts` on Windows):

```
127.0.0.1 my-host.com
127.0.0.1 api.my-host.com
127.0.0.1 relay.my-host.com
127.0.0.1 test.my-host.com # Example subdomain for testing
```

### 2. Build and Run with Docker Compose

Navigate to the project root directory and execute:

```bash
docker-compose up --build
```

This command will:
*   Build the `app` Docker image from the `Dockerfile`.
*   Start the `app` service (your Go server).
*   Start the `caddy` service, which will act as a reverse proxy and handle TLS certificates for `*.my-host.com`. Caddy will automatically obtain Let's Encrypt certificates for `my-host.com` and its subdomains (this might take a moment on first run).

### 3. Environment Variables

The Go application's host and subdomain configurations can be overridden using environment variables in `docker-compose.yml` (or directly in your Docker environment):

*   `TUNEL_SERVER_HOST`: The base domain for the server (default: `my-host.com`).
*   `TUNEL_RELAY_SUBDOMAIN`: The subdomain for the Relay Server (default: `relay`).
*   `TUNEL_API_SUBDOMAIN`: The subdomain for the Control API (default: `api`).

Example in `docker-compose.yml`:
```yaml
services:
  app:
    environment:
      - TUNEL_SERVER_HOST=mycustomdomain.com
      - TUNEL_RELAY_SUBDOMAIN=tunnel
      - TUNEL_API_SUBDOMAIN=control
```

## Usage Example (Conceptual)

### 1. Client Registration

A client would send a POST request to the Control API:

```bash
curl -X POST https://api.my-host.com/register \
     -H "Content-Type: application/json" \
     -d '{
           "public_key": "-----BEGIN PUBLIC KEY-----\n...\n-----END PUBLIC KEY-----",
           "requested_subdomain": "my-app"
         }'
```

The server would respond with:

```json
{
  "assigned_subdomain": "my-app.my-host.com",
  "lease_jwt": "<generated_jwt_token>",
  "relay_url": "wss://relay.my-host.com/tunnel"
}
```

### 2. Establishing a Tunnel

The client then connects to the `relay_url` via WebSocket, sending the `lease_jwt` and its public key fingerprint for authentication. After a successful challenge-response, the tunnel is established.

### 3. Routing HTTP Traffic

Once the tunnel is active, any HTTP request to `https://my-app.my-host.com` will be routed by Caddy to the Frontend Proxy, which then forwards it through the established WebSocket tunnel to the client. The client's local service handles the request and sends the response back through the tunnel.

## Security Considerations

*   **TLS:** Caddy automatically handles TLS certificates, ensuring encrypted communication.
*   **Key Management:** In a production environment, the server's RSA private key (used for signing JWTs) should be securely managed (e.g., using a Hardware Security Module or a secrets management service), not generated on startup.
*   **Rate Limiting:** For production deployments, consider implementing rate limiting on the `/register` endpoint to prevent abuse.
*   **Client-side Security:** Clients must securely manage their private keys.

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.
