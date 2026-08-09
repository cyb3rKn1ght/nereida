package core

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
)

// kubeconfigCache memoizes the merged kubeconfig.
var kubeconfigCache struct {
	mu  sync.Mutex
	key string
	cfg *clientcmdapi.Config
}

func loadKubeconfigCached() (*clientcmdapi.Config, error) {
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	key := kubeconfigStatKey(rules.GetLoadingPrecedence())
	kubeconfigCache.mu.Lock()
	defer kubeconfigCache.mu.Unlock()
	if kubeconfigCache.cfg != nil && kubeconfigCache.key == key {
		return kubeconfigCache.cfg, nil
	}
	cfg, err := rules.Load()
	if err != nil {
		return nil, err
	}
	kubeconfigCache.key = key
	kubeconfigCache.cfg = cfg
	return cfg, nil
}

// kubeconfigStatKey fingerprints the kubeconfig source files by path, size and mtime.
func kubeconfigStatKey(paths []string) string {
	var b strings.Builder
	for _, p := range paths {
		fi, err := os.Stat(p)
		if err != nil {
			fmt.Fprintf(&b, "%s|absent;", p)
			continue
		}
		fmt.Fprintf(&b, "%s|%d|%d;", p, fi.Size(), fi.ModTime().UnixNano())
	}
	return b.String()
}
