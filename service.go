package forge

import (
	"context"
	"fmt"
	"time"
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
	timeContextKey
	userNameContextKey
)

func ContextWithContextID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, contextIDContextKey, id)
}

func ContextWithTime(ctx context.Context, creation time.Time) context.Context {
	return context.WithValue(ctx, timeContextKey, creation)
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

func TimeFromContext(ctx context.Context) time.Time {
	return ctx.Value(timeContextKey).(time.Time)
}

func UserNameFromContext(ctx context.Context) string {
	email := ctx.Value(userNameContextKey)
	if email == nil {
		return ""
	}
	return email.(string)
}
