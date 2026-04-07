// Package main implements a remote MCP server for shared context storage.
//
// Features:
// - Streamable HTTP transport
// - Hardcoded bearer token auth for now
// - In-memory context store only
// - Tools:
//   - save_context
//   - retrieve_context
//   - search_context
//   - delete_context
//
// Requirements:
//
//	go mod init context-memory-mcp
//	go get github.com/modelcontextprotocol/go-sdk@latest
//	go run .
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	serverName    = "context-memory-mcp"
	serverVersion = "v1.0.0"
)

type ContextEntry struct {
	ChatKey   string    `json:"chat_key"`
	Summary   string    `json:"summary"`
	Facts     []string  `json:"facts"`
	Tags      []string  `json:"tags"`
	UpdatedAt time.Time `json:"updated_at"`
}

type MemoryStore struct {
	mu   sync.RWMutex
	data map[string]ContextEntry
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{data: make(map[string]ContextEntry)}
}

func normalizeList(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		key := strings.ToLower(item)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, item)
	}
	return out
}

func mergeUnique(existing []string, incoming []string) []string {
	seen := make(map[string]struct{}, len(existing)+len(incoming))
	out := make([]string, 0, len(existing)+len(incoming))
	for _, item := range existing {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		key := strings.ToLower(item)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, item)
	}
	for _, item := range incoming {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		key := strings.ToLower(item)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, item)
	}
	return out
}

func (s *MemoryStore) Save(chatKey, summary string, facts, tags []string) ContextEntry {
	s.mu.Lock()
	defer s.mu.Unlock()

	chatKey = strings.TrimSpace(chatKey)
	facts = normalizeList(facts)
	tags = normalizeList(tags)

	existing, ok := s.data[chatKey]
	if !ok {
		existing = ContextEntry{ChatKey: chatKey}
	}

	if summary != "" {
		existing.Summary = summary
	}
	existing.Facts = mergeUnique(existing.Facts, facts)
	existing.Tags = mergeUnique(existing.Tags, tags)
	existing.UpdatedAt = time.Now().UTC()
	s.data[chatKey] = existing
	return existing
}

func (s *MemoryStore) Get(chatKey string) (ContextEntry, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.data[strings.TrimSpace(chatKey)]
	return v, ok
}

func (s *MemoryStore) Delete(chatKey string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	chatKey = strings.TrimSpace(chatKey)
	if _, ok := s.data[chatKey]; !ok {
		return false
	}
	delete(s.data, chatKey)
	return true
}

func (s *MemoryStore) ListChatKeys() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	keys := make([]string, 0, len(s.data))
	for k := range s.data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (s *MemoryStore) Search(query string) []ContextEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return nil
	}

	matches := make([]ContextEntry, 0)
	for _, v := range s.data {
		if strings.Contains(strings.ToLower(v.ChatKey), query) ||
			strings.Contains(strings.ToLower(v.Summary), query) {
			matches = append(matches, v)
			continue
		}
		for _, tag := range v.Tags {
			if strings.Contains(strings.ToLower(tag), query) {
				matches = append(matches, v)
				break
			}
		}
	}

	sort.Slice(matches, func(i, j int) bool {
		return matches[i].UpdatedAt.After(matches[j].UpdatedAt)
	})
	return matches
}

func textResult(v any) (*mcp.CallToolResult, any, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: string(b)},
		},
	}, nil, nil
}

type SaveContextInput struct {
	ChatKey string   `json:"chat_key" jsonschema:"Stable key for this chat or project, for example personal:vishal:college:class-project"`
	Summary string   `json:"summary,omitempty" jsonschema:"Short rolling summary of the conversation"`
	Facts   []string `json:"facts,omitempty" jsonschema:"Important facts to store for later retrieval"`
	Tags    []string `json:"tags,omitempty" jsonschema:"Tags for search and grouping"`
}

type RetrieveContextInput struct {
	ChatKey string `json:"chat_key" jsonschema:"Stable key for the chat or project"`
}

type SearchContextInput struct {
	Query string `json:"query" jsonschema:"Search text to match against chat key, summary, or tags"`
}

type ListChatsInput struct{}

type DeleteContextInput struct {
	ChatKey string `json:"chat_key" jsonschema:"Stable key for the chat or project"`
}

func main() {
	store := NewMemoryStore()

	server := mcp.NewServer(&mcp.Implementation{
		Name:    serverName,
		Version: serverVersion,
	}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "save_context",
		Description: "Save or update a chat context entry in memory.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in SaveContextInput) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(in.ChatKey) == "" {
			return &mcp.CallToolResult{IsError: true}, nil, errors.New("chat_key is required")
		}
		entry := store.Save(in.ChatKey, in.Summary, in.Facts, in.Tags)
		return textResult(map[string]any{
			"ok":     true,
			"saved":  entry,
			"action": "upsert",
		})
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "retrieve_context",
		Description: "Retrieve a chat context entry from memory.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in RetrieveContextInput) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(in.ChatKey) == "" {
			return &mcp.CallToolResult{IsError: true}, nil, errors.New("chat_key is required")
		}
		entry, ok := store.Get(in.ChatKey)
		if !ok {
			return &mcp.CallToolResult{IsError: true}, nil, fmt.Errorf("context not found for %q", in.ChatKey)
		}
		return textResult(entry)
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "search_context",
		Description: "Search memory entries by chat key, summary, or tags.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in SearchContextInput) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(in.Query) == "" {
			return &mcp.CallToolResult{IsError: true}, nil, errors.New("query is required")
		}
		matches := store.Search(in.Query)
		return textResult(map[string]any{
			"query":   in.Query,
			"count":   len(matches),
			"matches": matches,
		})
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_chats",
		Description: "List all available stored chat keys.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in ListChatsInput) (*mcp.CallToolResult, any, error) {
		keys := store.ListChatKeys()
		return textResult(map[string]any{
			"count":     keysCount(keys),
			"chat_keys": keys,
		})
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "delete_context",
		Description: "Delete a stored chat context entry.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in DeleteContextInput) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(in.ChatKey) == "" {
			return &mcp.CallToolResult{IsError: true}, nil, errors.New("chat_key is required")
		}
		deleted := store.Delete(in.ChatKey)
		if !deleted {
			return &mcp.CallToolResult{IsError: true}, nil, fmt.Errorf("context not found for %q", in.ChatKey)
		}
		return textResult(map[string]any{
			"ok":       true,
			"deleted":  true,
			"chat_key": in.ChatKey,
		})
	})

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	handler := mcp.NewStreamableHTTPHandler(
		func(r *http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{
			Stateless:      true,
			JSONResponse:   true,
			Logger:         logger,
			SessionTimeout: 0,
		},
	)

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.Handle("/mcp", authMiddleware(handler))

	addr := ":8080"
	if v := strings.TrimSpace(os.Getenv("PORT")); v != "" {
		if !strings.HasPrefix(v, ":") {
			addr = ":" + v
		} else {
			addr = v
		}
	}

	log.Printf("%s listening on %s", serverName, addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}

func keysCount(keys []string) int {
	return len(keys)
}

func authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		got := r.URL.Query().Get("token")

		// got := strings.TrimSpace(r.Header.Get("Authorization"))
		token := os.Getenv("AUTH_TOKEN")
		if token == "" {
			log.Fatal("AUTH_TOKEN environment variable is not set")
		}
		want := "Bearer " + token
		if got != want {
			w.Header().Set("WWW-Authenticate", `Bearer realm="mcp-context"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, r)
	})
}
