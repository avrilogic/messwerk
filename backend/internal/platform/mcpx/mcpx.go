// Package mcpx is the frame around the tools that agents use. They speak MCP
// (Model Context Protocol) over HTTP; every request stands for itself.
package mcpx

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"messwerk/internal/kernel"
)

// refusal carries from the request to a tool why it may not operate. Handler
// sets it on every request, so nobody can send it.
const refusal = "X-Messwerk-Refusal"

// Server holds the tools.
type Server struct {
	mcp  *mcp.Server
	life context.Context
}

// New returns a server without tools. Calls end with life at the latest.
func New(life context.Context, version, instructions string) *Server {
	return &Server{life: life, mcp: mcp.NewServer(
		&mcp.Implementation{Name: "messwerk", Title: "messwerk", Version: version},
		&mcp.ServerOptions{Instructions: instructions},
	)}
}

// WithPicture is an answer with a picture.
type WithPicture struct {
	Data any
	// Type is "image/png" or "image/jpeg".
	Type  string
	Bytes []byte
}

// Read adds a tool that changes nothing; everybody may use it. The fields of
// In with their json and jsonschema tags describe what it takes.
func Read[In any](s *Server, name, description string, do func(context.Context, In) (any, error)) {
	add(s, &mcp.Tool{Name: name, Description: description, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: new(false)}}, do)
}

// Operate adds a tool that changes something and needs the password, if
// there is one.
func Operate[In any](s *Server, name, description string, do func(context.Context, In) (any, error)) {
	add(s, &mcp.Tool{Name: name, Description: description, Annotations: &mcp.ToolAnnotations{DestructiveHint: new(false), OpenWorldHint: new(false)}}, do)
}

func add[In any](s *Server, t *mcp.Tool, do func(context.Context, In) (any, error)) {
	mcp.AddTool(s.mcp, t, func(ctx context.Context, r *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		if !t.Annotations.ReadOnlyHint {
			if r.Extra == nil {
				return nil, nil, errors.New("this connection may only read")
			}
			if why := r.Extra.Header.Get(refusal); why != "" {
				return nil, nil, errors.New(why)
			}
		}
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		defer context.AfterFunc(s.life, cancel)()
		out, err := do(ctx, in)
		if err != nil {
			return nil, nil, plain(t.Name, err)
		}
		res := &mcp.CallToolResult{}
		if p, ok := out.(WithPicture); ok {
			out = p.Data
			res.Content = append(res.Content, &mcp.ImageContent{Data: p.Bytes, MIMEType: p.Type})
		}
		b, err := json.Marshal(out)
		if err != nil {
			return nil, nil, plain(t.Name, err)
		}
		res.Content = append([]mcp.Content{&mcp.TextContent{Text: string(b)}}, res.Content...)
		return res, nil, nil
	})
}

// plain lets through what is meant for the caller and logs the rest.
func plain(tool string, err error) error {
	var k *kernel.Error
	switch {
	case errors.As(err, &k):
		return errors.New(k.Msg)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return errors.New("it was cancelled")
	}
	slog.Error("a tool failed", "tool", tool, "err", err)
	return errors.New("internal error; the server's log says more")
}

// Handler serves the tools. check says whether a request may operate; an
// Authorization header that is wrong is refused at once.
func (s *Server) Handler(check func(*http.Request) error) http.Handler {
	next := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s.mcp }, &mcp.StreamableHTTPOptions{
		Stateless: true, PropagateRequestCancellation: true, MaxRequestBodyBytes: 1 << 20,
		// A proxy on the same computer asks under the bench's own name.
		DisableLocalhostProtection: true,
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.Clone(r.Context())
		r.Header.Del(refusal)
		if err := check(r); err != nil {
			why := plain("access", err).Error()
			if r.Header.Get("Authorization") != "" {
				http.Error(w, why, http.StatusUnauthorized)
				return
			}
			r.Header.Set(refusal, why)
		}
		w.Header().Set("X-Accel-Buffering", "no") // nginx must not collect it
		next.ServeHTTP(w, r)
	})
}
