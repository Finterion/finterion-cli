package cli

import "context"

type ctxKey int

const (
	keyBuildInfo ctxKey = iota + 1
)

func withBuildInfo(ctx context.Context, bi BuildInfo) context.Context {
	return context.WithValue(ctx, keyBuildInfo, bi)
}

// MustBuildInfo returns the build info attached to the context.
func MustBuildInfo(ctx context.Context) BuildInfo {
	if v, ok := ctx.Value(keyBuildInfo).(BuildInfo); ok {
		return v
	}
	return BuildInfo{Version: "dev"}
}
