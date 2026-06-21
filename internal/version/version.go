package version

// VERSION is the current version of yara. The release build overrides it via
// ldflags (-X .../internal/version.VERSION=<tag>); the default is the dev value.
var VERSION = "0.1.0-dev"
