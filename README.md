# Stockfish REST API

A high-performance REST API and WebSocket service for Stockfish chess engine analysis.

## Features

- **REST API** - Analyze positions via HTTP POST
- **WebSocket** - Real-time analysis via WebSocket
- **MultiPV Support** - Get multiple best lines (up to 10)
- **Mate Detection** - Returns mate scores when found
- **Engine Pool** - Concurrent request handling with multiple Stockfish instances
- **Auto-recovery** - Automatically restarts crashed engines
- **Redis Caching** - Fast retrieval of previously analyzed positions
- **CORS Enabled** - Cross-origin requests supported
- **Nginx Reverse Proxy** - Production-ready with WebSocket support

## Quick Start

```bash
# Health check
curl http://localhost/health

# Analyze position
curl -X POST http://localhost/api/v1/analyze \
  -H "Content-Type: application/json" \
  -d '{"fen": "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", "depth": 15, "multipv": 3}'

# WebSocket (real-time)
# Connect to ws://localhost/ws and send JSON messages
```

## API Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/` | API documentation |
| GET | `/health` | Health check |
| POST | `/api/v1/analyze` | Analyze position |
| POST | `/api/v1/evaluate` | Alias for analyze |
| WS | `/ws` | WebSocket analysis |

## Request Format

```json
{
  "fen": "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
  "depth": 15,       // optional, default: 15
  "time": 1000,      // optional, milliseconds, default: 1000
  "multipv": 3       // optional, default: 1, max: 10
}
```

## Response Format

```json
{
  "fen": "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
  "best_move": "e2e4",
  "ponder": "c7c5",
  "evaluations": [
    {
      "depth": 15,
      "multipv": 1,
      "score_cp": 28,
      "score_type": "cp",
      "pv": "e2e4 c7c5 g1f3 b8c6 d2d4 c5d4 f3d4",
      "nodes": 13389,
      "nps": 582130,
      "time_ms": 23,
      "seldepth": 12,
      "tbhits": 0
    }
  ]
}
```

### Score Types

- `cp` - Centipawns (score_cp field)
- `mate` - Mate in N moves (score_mate field)

## WebSocket Usage

```python
import asyncio
import json
import websockets

async def analyze():
    async with websockets.connect("ws://localhost/ws") as ws:
        await ws.send(json.dumps({
            "fen": "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
            "depth": 15,
            "multipv": 3
        }))
        response = await ws.recv()
        print(json.loads(response))

asyncio.run(analyze())
```

## Configuration

Environment variables:
- `STOCKFISH_POOL_SIZE` - Number of Stockfish engines (default: 4)
- `PORT` - Server port (default: 57015)
- `REDIS_ADDR` - Redis server address (default: 10.1.2.100:6379)

## Architecture

```
Client → Nginx (port 80) → Go API (port 57015) → [Redis Cache] → Stockfish Engine Pool
```

- **Nginx** handles TLS, rate limiting, and WebSocket proxying
- **Go API** manages engine pool, request routing, UCI communication, and Redis caching
- **Stockfish** processes run as persistent UCI engines
- **Redis** stores evaluation results to reduce redundant engine computations

## Build and Deploy

```bash
# Build the application
cd src
go build -o stockfish-api main.go

# Copy binary to deployment directory
cp stockfish-api /usr/local/bin/

# Restart the service
systemctl restart stockfish-api
```

## Systemd Service

```bash
systemctl status stockfish-api
systemctl restart stockfish-api
systemctl logs -u stockfish-api -f
```

## Requirements

- Stockfish binary at `/opt/stockfish/stockfish`
- Redis server
- Go 1.26+
- Nginx
- Linux (systemd)

## Performance

- 4 concurrent engines by default
- ~500k-1M nodes/second per engine
- Sub-100ms latency for depth 10-15
- Automatic engine recovery on crash