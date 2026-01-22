# Remoose 🦌

Remote mouse and keyboard control over WebSockets. Control multiple computers across WAN using a relay server.

## Architecture

```
┌─────────────────┐         WSS/TLS         ┌─────────────────┐         WSS/TLS         ┌─────────────────┐
│  Primary PC     │ ──────────────────────▶ │  Relay Server   │ ◀────────────────────── │  Work PC        │
│  (Controller)   │                         │  (Digital Ocean)│                         │  (Controlled)   │
│                 │                         │                 │                         │                 │
│  Captures input │                         │  Forwards msgs  │                         │  Injects input  │
│  Edge detection │                         │  Room-based     │                         │                 │
└─────────────────┘                         └─────────────────┘                         └─────────────────┘
```

## Features

- **Edge Detection**: Move mouse to screen edge to start controlling remote machine
- **Escape to Exit**: Press Escape to stop controlling and return to local machine
- **WebSocket Relay**: Works through NAT, firewalls, and Zero Trust (Cloudflare)
- **Cross-Platform**: Windows, macOS, and Linux clients
- **Low Latency**: Minimal protocol overhead, direct event forwarding

## Quick Start

### 1. Deploy Server (Digital Ocean)

```bash
# On your Digital Ocean droplet
./remoose-server-linux-amd64 -port 8080

# With TLS (recommended for production)
./remoose-server-linux-amd64 -port 443 -cert /path/to/cert.pem -key /path/to/key.pem
```

Or use a reverse proxy (nginx/caddy) for TLS termination.

### 2. Run Controller (Your Primary PC)

```bash
# Windows
remoose-client-windows-amd64.exe -server wss://your-server.com/ws -room YOUR_SECRET_CODE -role controller -name "Home-PC" -edge right

# macOS
./remoose-client-darwin-arm64 -server wss://your-server.com/ws -room YOUR_SECRET_CODE -role controller -name "Home-Mac" -edge right
```

### 3. Run Controlled (Work PC)

```bash
# Windows
remoose-client-windows-amd64.exe -server wss://your-server.com/ws -room YOUR_SECRET_CODE -role controlled -name "Work-PC"
```

## Usage

1. Start both clients with the same `-room` code
2. On your primary machine, move your mouse to the configured edge (default: right)
3. Your mouse and keyboard input will now control the remote machine
4. Press **Escape** to return control to your local machine

## Command Line Options

```
-server string    WebSocket server URL (default "ws://localhost:8080/ws")
-room string      Room code / shared secret (required)
-name string      Machine name (default: hostname)
-role string      Role: "controller" or "controlled" (default "controlled")
-edge string      Edge for triggering control: "left" or "right" (default "right")
-threshold int    Edge detection threshold in pixels (default 5)
```

## Building from Source

### Prerequisites

- Go 1.21+
- For macOS: Xcode command line tools
- For Linux: gcc and X11 development headers

### Build

```bash
# Install dependencies
go mod download

# Build for current platform
make client
make server

# Build for all platforms
make build-all
```

### Platform Notes

**Windows:**
- Requires running as Administrator for input injection
- Uses Windows Hooks API for input capture

**macOS:**
- Requires Accessibility permissions (System Preferences → Security & Privacy → Privacy → Accessibility)
- Uses CGEvent APIs

**Linux:**
- Requires `/dev/uinput` access (run as root or add user to `input` group)
- Controller mode works best with X11

## Server Deployment

### Docker

```dockerfile
FROM golang:1.21-alpine AS builder
WORKDIR /app
COPY . .
RUN go build -o remoose-server ./server

FROM alpine:latest
COPY --from=builder /app/remoose-server /usr/local/bin/
EXPOSE 8080
CMD ["remoose-server", "-port", "8080"]
```

### Systemd Service

```ini
[Unit]
Description=Remoose Relay Server
After=network.target

[Service]
Type=simple
User=remoose
ExecStart=/usr/local/bin/remoose-server -port 8080
Restart=always

[Install]
WantedBy=multi-user.target
```

### Nginx Reverse Proxy (with TLS)

```nginx
server {
    listen 443 ssl;
    server_name remoose.yourdomain.com;

    ssl_certificate /etc/letsencrypt/live/remoose.yourdomain.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/remoose.yourdomain.com/privkey.pem;

    location /ws {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_set_header Host $host;
        proxy_read_timeout 86400;
    }

    location /health {
        proxy_pass http://127.0.0.1:8080;
    }
}
```

## Security Considerations

1. **Always use TLS (wss://)** in production
2. **Use a strong room code** - it acts as a shared secret
3. **Firewall your server** - only expose the WebSocket port
4. The server does not store any data - it's a pure relay

## Troubleshooting

### "Failed to set mouse hook" (Windows)
- Run as Administrator

### "Failed to start event tap" (macOS)
- Grant Accessibility permissions in System Preferences

### "Failed to open /dev/uinput" (Linux)
- Run with sudo, or:
  ```bash
  sudo usermod -a -G input $USER
  sudo chmod 666 /dev/uinput
  ```

### Connection issues through corporate firewall
- Ensure you're using `wss://` (port 443)
- The server must have a valid TLS certificate
- Try using a domain name instead of IP

## Protocol

Messages are JSON over WebSocket:

```json
{"type": "mouse_move", "data": {"dx": 10, "dy": -5}}
{"type": "mouse_btn", "data": {"button": 1, "down": true}}
{"type": "keyboard", "data": {"key_code": 65, "scan_code": 30, "down": true}}
```

## License

MIT
