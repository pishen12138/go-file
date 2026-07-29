package startup

import "context"

// Run parses configuration, constructs the complete application before
// listening, and owns runtime cleanup. Returned errors expose only a stable
// startup stage through Error while retaining their cause for local tests.
func Run(ctx context.Context, args, environ []string, dependencies Dependencies) error {
	config, err := ParseConfig(args, environ)
	if err != nil {
		return err
	}
	defer config.EraseSecrets()

	runtime, err := Build(ctx, config, dependencies)
	if err != nil {
		return err
	}
	defer runtime.Close()

	if err := runtime.Serve(ctx); err != nil {
		return startupFailure("serve", err)
	}
	return nil
}
