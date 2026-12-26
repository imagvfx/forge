package forge

import (
	"context"
	"fmt"
)

type NotFoundError struct {
	err error
}

func (e *NotFoundError) Error() string {
	if e.err == nil {
		return ""
	}
	return e.err.Error()
}

func NotFound(s string, is ...any) *NotFoundError {
	return &NotFoundError{fmt.Errorf(s, is...)}
}

type UnauthorizedError struct {
	err error
}

func (e *UnauthorizedError) Error() string {
	if e.err == nil {
		return ""
	}
	return e.err.Error()
}

func Unauthorized(s string, is ...any) *UnauthorizedError {
	return &UnauthorizedError{fmt.Errorf(s, is...)}
}

type contextKey int

const (
	contextIDContextKey = contextKey(iota + 1)
	userNameContextKey
)

func ContextWithContextID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, contextIDContextKey, id)
}

func ContextWithUserName(ctx context.Context, email string) context.Context {
	return context.WithValue(ctx, userNameContextKey, email)
}

func ContextIDFromContext(ctx context.Context) string {
	id := ctx.Value(contextIDContextKey)
	if id == nil {
		return ""
	}
	return id.(string)
}

func UserNameFromContext(ctx context.Context) string {
	email := ctx.Value(userNameContextKey)
	if email == nil {
		return ""
	}
	return email.(string)
}
