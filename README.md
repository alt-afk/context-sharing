# Context Memory MCP Server

A remote Model Context Protocol (MCP) server for shared context storage. This server provides tools to save, retrieve, search, and manage conversation contexts in a centralized location.

## Features

- **Streamable HTTP Transport** - Efficient streaming-based communication
- **Bearer Token Authentication** - Secure endpoint access via environment-based tokens
- **In-Memory Context Store** - Fast context storage and retrieval
- **Search Capabilities** - Search contexts by chat key, summary, or tags
- **Context Management** - Save, retrieve, list, and delete conversation contexts

## Tools

- **save_context** - Save or update a chat context entry
- **retrieve_context** - Retrieve a specific chat context by key
- **search_context** - Search memory entries by chat key, summary, or tags
- **list_chats** - List all available stored chat keys
- **delete_context** - Delete a stored chat context entry

## Quick Start

### Prerequisites

- Go 1.20 or later
- MCP SDK

### Installation

1. Clone or download this repository
2. Initialize Go modules:

```bash
go mod init context-memory-mcp
go get github.com/modelcontextprotocol/go-sdk@latest
```

### Local Development

Run the server locally:

```bash
go run .
```

The server will start on `http://localhost:8080` by default.

### Configuration

Set the following environment variable:

```bash
# Required: Bearer token for authentication
export AUTH_TOKEN="your-secure-token-here"
```

### Port Configuration

The server listens on port 8080 by default. To use a different port:

```bash
export PORT=3000
go run .
```

## Deployment to Railway

1. Push your code to a GitHub repository
2. Connect Railway to your GitHub account
3. Create a new Railway project and select this repository
4. Add environment variables in Railway dashboard:
   - `AUTH_TOKEN` - Your secure bearer token
   - `PORT` (optional) - Custom port (defaults to 8080)

5. Deploy!

The server will automatically start and listen on the configured port.

## API Usage

### Health Check

```bash
curl http://localhost:8080/healthz
```

Response:
```json
{"ok":true}
```

### MCP Endpoint

All MCP requests go to `/mcp` with bearer token authentication:

```bash
curl -X POST http://localhost:8080/mcp \
  -H "Authorization: Bearer your-secure-token-here" \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","method":"tools/call",...}'
```

## Example Context Entry

```json
{
  "chat_key": "personal:vishal:college:class-project",
  "summary": "Discussion about Q-learning algorithms and implementation",
  "facts": [
    "User is learning reinforcement learning",
    "Focusing on Q-learning algorithm",
    "Uses Python with numpy"
  ],
  "tags": ["ml", "reinforcement-learning", "python"],
  "updated_at": "2026-04-07T10:30:00Z"
}
```

## Security Notes

- Always use a strong, unique `AUTH_TOKEN` for production
- Change the token regularly
- Never commit the token to version control
- Use Railway's secure environment variable storage
- Only expose this server over HTTPS in production

## Project Structure

```
├── main.go          # Main server implementation
├── go.mod          # Go module definition
├── go.sum          # Go module checksums (generated)
└── README.md       # This file
```

## Building for Production

```bash
go build -o context-mcp .
```

Then run with environment variables:

```bash
AUTH_TOKEN="your-token" PORT="8080" ./context-mcp
```

## License

MIT
