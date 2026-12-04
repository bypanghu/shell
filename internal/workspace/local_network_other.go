//go:build !darwin || ios

package workspace

import "context"

func probeLocalNetwork(context.Context) localNetworkStatus { return localNetworkAllowed }
