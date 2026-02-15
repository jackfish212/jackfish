package vos

import "context"

type envKey struct{}

// WithEnv returns a context carrying the given environment variables.
// Commands can read them via Env(ctx, key), e.g. CWD for current working directory.
func WithEnv(ctx context.Context, env map[string]string) context.Context {
	return context.WithValue(ctx, envKey{}, env)
}

// Env reads a single environment variable from the context.
// Returns empty string if the key is not set or context has no env.
func Env(ctx context.Context, key string) string {
	if env, ok := ctx.Value(envKey{}).(map[string]string); ok {
		return env[key]
	}
	return ""
}
