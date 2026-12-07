package nodeconfig

import (
	"flag"

	"k8s.io/klog/v2"
)

// The node setup DaemonSet passes the log level to the node setup daemon with --loglevel, which
// cmdutil.GetLoglevelOrDefaultOrDie reads from the klog "v" flag and panics when the flag isn't registered. Unit tests
// don't run the operator's command, so the klog flags are registered here. Logs also go to stderr, so they show up in
// the test output.
func init() {
	klog.InitFlags(flag.CommandLine)
	err := flag.Set("alsologtostderr", "true")
	if err != nil {
		panic(err)
	}
}
