package devenv

import (
	"strings"
	"testing"
)

func TestFastRuntimes(t *testing.T) {
	runtimes := DefaultManager.GetFastRuntimes()
	t.Logf("Found %d runtimes", len(runtimes))
	for _, r := range runtimes {
		t.Logf("Runtime: %s (version: %s, bin: %s)", r.Name, r.MainVersion, r.BinPath)
	}
}

func TestOverview(t *testing.T) {
	overview, err := DefaultManager.GetOverview()
	if err != nil {
		t.Fatalf("GetOverview failed: %v", err)
	}
	t.Logf("Detected count: %d, Total cache: %d bytes, Reclaimable: %d bytes",
		overview.DetectedCount, overview.TotalCacheSize, overview.TotalReclaimable)
	for _, env := range overview.Environments {
		t.Logf("Env: %s, Version: %s, Cache: %d", env.Name, env.MainVersion, env.CacheSize)
	}
}

func TestEcosystemDetail(t *testing.T) {
	for _, id := range []string{"nodejs", "python", "golang", "rust", "system"} {
		detail, err := DefaultManager.GetEcosystemDetail(id)
		if err != nil {
			t.Fatalf("GetEcosystemDetail(%s) failed: %v", id, err)
		}
		t.Logf("[%s] Installed: %v, Cache count: %d, Global pkgs: %d, Versions: %d",
			id, detail.Environment.Installed, len(detail.Caches), len(detail.Environment.GlobalPkgs), len(detail.Environment.Versions))
		for _, c := range detail.Caches {
			t.Logf("  Cache: %s (%s, size: %d, canInspect: %v)", c.Name, c.ID, c.Size, c.CanInspect)
		}
	}
}

func TestInspectCachePackages(t *testing.T) {
	// Test go mod inspect or npm cache
	res, err := DefaultManager.InspectCachePackages("go_mod_cache")
	if err != nil {
		t.Logf("go_mod_cache inspect: %v", err)
	} else {
		t.Logf("go_mod_cache packages found: %d (total: %d bytes)", res.TotalCount, res.TotalSize)
	}

	// Test pnpm_store inspect
	pnpmRes, err := DefaultManager.InspectCachePackages("pnpm_store")
	if err != nil {
		t.Logf("pnpm_store inspect: %v", err)
	} else {
		t.Logf("pnpm_store packages found: %d (total: %d bytes)", pnpmRes.TotalCount, pnpmRes.TotalSize)
		for i, p := range pnpmRes.Packages {
			if i >= 5 {
				break
			}
			t.Logf("  [%d] %s (ver: %s, size: %d, removable: %v)", i+1, p.Name, p.Version, p.Size, p.Removable)
		}
	}

	// Test yarn cache and conda pkgs (should not error out with unknown ID)
	_, _ = DefaultManager.InspectCachePackages("yarn_cache")
	_, _ = DefaultManager.InspectCachePackages("conda_pkgs")
	_, _ = DefaultManager.InspectCachePackages("cargo_src_cache")
}

func TestRegistries(t *testing.T) {
	regs := DefaultManager.GetAllRegistries()
	if len(regs) != 5 {
		t.Fatalf("Expected 5 registries, got %d", len(regs))
	}

	for cat, r := range regs {
		t.Logf("[%s] Name: %s, Current: %s, Installed: %v, Presets: %d, Custom: %v",
			cat, r.Name, r.CurrentRegistry, r.Installed, len(r.Presets), r.IsCustom)
	}

	// Test latency check
	lat, ok, err := TestRegistryLatency("https://registry.npmmirror.com/")
	if err != nil {
		t.Logf("Latency test error: %v", err)
	} else {
		t.Logf("npmmirror latency: %d ms, reachable: %v", lat, ok)
	}
}

func TestSetRegistry(t *testing.T) {
	// Test Go GOPROXY switch
	origGo := DefaultManager.GetGoRegistry().CurrentRegistry

	err := DefaultManager.SetRegistry("golang", "https://goproxy.cn,direct")
	if err != nil {
		t.Fatalf("SetRegistry golang failed: %v", err)
	}

	newGo := DefaultManager.GetGoRegistry()
	if !strings.Contains(newGo.CurrentRegistry, "goproxy.cn") {
		t.Fatalf("Expected goproxy.cn in current registry, got: %s", newGo.CurrentRegistry)
	}
	t.Logf("Successfully switched Go registry to: %s", newGo.CurrentRegistry)

	// Restore original
	_ = DefaultManager.SetRegistry("golang", origGo)
	t.Logf("Restored Go registry to: %s", origGo)
}
