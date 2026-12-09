// Copyright (C) 2026 ScyllaDB

package nodetune

import (
	"net"
	"os"
	"path/filepath"

	"github.com/c9s/goprocinfo/linux"
	"github.com/scylladb/scylla-operator/pkg/util/cloud"
	"github.com/scylladb/scylla-operator/pkg/util/network"
)

// Host provides details of the node the controller tunes.
type Host interface {
	// NumCPU returns the number of CPUs of the node.
	NumCPU() (int, error)
	// OnGKE returns whether the node runs on GKE.
	OnGKE() bool
	// EvalSymlinks returns the path with all symbolic links resolved.
	EvalSymlinks(path string) (string, error)
	// FindEthernetInterfaces returns the ethernet interfaces of the node.
	FindEthernetInterfaces() ([]net.Interface, error)
	// HasIrqBalanceConfig returns whether the node has an irqbalance configuration.
	HasIrqBalanceConfig() bool
}

// localHost reads the details of the node from the system it runs on. The node setup daemon runs in the node's root
// filesystem and network namespace.
type localHost struct{}

var _ Host = localHost{}

// NewLocalHost returns a Host that reads the details of the node from the system it runs on.
func NewLocalHost() Host {
	return localHost{}
}

func (localHost) NumCPU() (int, error) {
	cpuInfo, err := linux.ReadCPUInfo("/proc/cpuinfo")
	if err != nil {
		return 0, err
	}

	return cpuInfo.NumCPU(), nil
}

func (localHost) OnGKE() bool {
	return cloud.OnGKE()
}

func (localHost) EvalSymlinks(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}

func (localHost) FindEthernetInterfaces() ([]net.Interface, error) {
	return network.FindEthernetInterfaces()
}

func (localHost) HasIrqBalanceConfig() bool {
	_, err := os.Stat("/etc/sysconfig/irqbalance")
	return err == nil
}
