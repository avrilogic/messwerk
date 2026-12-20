// Package rpc serves AccessService and asks for the password before every
// call that changes something.
package rpc

import (
	"context"
	"net"
	"net/http"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"

	pb "messwerk/gen/messwerk/v1"
	"messwerk/gen/messwerk/v1/messwerkv1connect"
	"messwerk/internal/access"
)

const cookieName = "messwerk_session"

// signing are the calls that change something and still work for everybody.
var signing = []string{messwerkv1connect.AccessServiceSignInProcedure, messwerkv1connect.AccessServiceSignOutProcedure}

// Handler implements messwerkv1connect.AccessServiceHandler.
type Handler struct {
	Service *access.Service
	// TrustProxy believes X-Forwarded-For and X-Forwarded-Proto; only behind
	// a proxy that sets them.
	TrustProxy bool
	// Demo says that the devices are simulated.
	Demo bool
}

var _ messwerkv1connect.AccessServiceHandler = Handler{}

// onlyReads says whether a call changes nothing. Its name promises it, so a
// new call is closed until it is named like this.
func onlyReads(procedure string) bool {
	name := procedure[strings.LastIndexByte(procedure, '/')+1:]
	return strings.HasPrefix(name, "Get") || strings.HasPrefix(name, "List") || strings.HasPrefix(name, "Watch")
}

// Guard lets a call that changes something through only for somebody who may
// operate the bench.
func (h Handler) Guard(next connect.ServerFunc) connect.ServerFunc {
	return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
		if !onlyReads(spec.Procedure) && !slices.Contains(signing, spec.Procedure) {
			if err := h.Service.Check(token(ctx)); err != nil {
				return err
			}
		}
		return next(ctx, spec, stream)
	}
}

func token(ctx context.Context) string {
	if info, ok := connect.CallInfoForServerContext(ctx); ok {
		r := http.Request{Header: http.Header{"Cookie": info.RequestHeader().Values("Cookie")}}
		if c, err := r.Cookie(cookieName); err == nil {
			return c.Value
		}
	}
	return ""
}

// headers of a Connect call or of a plain request.
type headers interface{ Values(string) []string }

// forwarded is the proxy's own entry of a header; earlier ones come from the
// client.
func (h Handler) forwarded(from headers, header string) string {
	v := from.Values(header)
	if !h.TrustProxy || len(v) == 0 {
		return ""
	}
	hops := strings.Split(v[len(v)-1], ",")
	return strings.TrimSpace(hops[len(hops)-1])
}

// setCookie hands the token to the browser; an empty one takes it away.
func (h Handler) setCookie(ctx context.Context, token string) {
	info, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return
	}
	c := http.Cookie{
		Name: cookieName, Value: token, Path: "/", MaxAge: int(access.SessionLength.Seconds()),
		HttpOnly: true, Secure: h.forwarded(info.RequestHeader(), "X-Forwarded-Proto") == "https", SameSite: http.SameSiteLaxMode,
	}
	if token == "" {
		c.MaxAge = -1
	}
	info.ResponseHeader().Add("Set-Cookie", c.String())
}

// client is the caller's network address, for the throttle.
func (h Handler) client(ctx context.Context) string {
	info, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return ""
	}
	return h.address(info.RequestHeader(), info.PeerAddr)
}

func (h Handler) address(header headers, peer string) string {
	if a := h.forwarded(header, "X-Forwarded-For"); a != "" {
		return a
	}
	if host, _, err := net.SplitHostPort(peer); err == nil {
		return host
	}
	return peer
}

// CheckRequest says whether a program may operate the bench with this
// request. It has the password itself as a bearer token, not a session.
func (h Handler) CheckRequest(r *http.Request) error {
	scheme, password, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		password = ""
	}
	return h.Service.CheckPassword(strings.TrimSpace(password), h.address(r.Header, r.RemoteAddr))
}

func (h Handler) GetAccess(ctx context.Context, _ *pb.GetAccessRequest) (*pb.GetAccessResponse, error) {
	a, err := h.Service.Of(token(ctx))
	if err != nil {
		return nil, err
	}
	return &pb.GetAccessResponse{PasswordSet: a.PasswordSet, MayOperate: a.MayOperate, Demo: h.Demo}, nil
}

func (h Handler) SignIn(ctx context.Context, r *pb.SignInRequest) (*pb.SignInResponse, error) {
	t, err := h.Service.SignIn(r.Password, h.client(ctx))
	if err != nil {
		return nil, err
	}
	h.setCookie(ctx, t)
	return &pb.SignInResponse{}, nil
}

func (h Handler) SignOut(ctx context.Context, _ *pb.SignOutRequest) (*pb.SignOutResponse, error) {
	if err := h.Service.SignOut(token(ctx)); err != nil {
		return nil, err
	}
	h.setCookie(ctx, "")
	return &pb.SignOutResponse{}, nil
}

func (h Handler) SetPassword(ctx context.Context, r *pb.SetPasswordRequest) (*pb.SetPasswordResponse, error) {
	t, err := h.Service.SetPassword(r.Password)
	if err != nil {
		return nil, err
	}
	h.setCookie(ctx, t)
	return &pb.SetPasswordResponse{}, nil
}
