package services

import (
	"context"
	"testing"
)

type fakeAVConfigStore struct {
	config AVScraperSiteConfig
	err    error
}

func (f fakeAVConfigStore) GetAVScraperConfig(context.Context) (AVScraperSiteConfig, error) {
	return f.config, f.err
}

func TestResolveAVSearchPlanUsesDefaultFC2Sites(t *testing.T) {
	t.Parallel()

	svc := NewScraperService(nil, "", "", "", "", 0)

	plan, err := svc.resolveAVSearchPlan(context.Background(), "FC2-PPV-123456", AVPreviewOptions{})
	if err != nil {
		t.Fatalf("resolveAVSearchPlan returned error: %v", err)
	}

	if plan.SiteCategory != avSiteCategoryFC2 {
		t.Fatalf("expected fc2 category, got=%s", plan.SiteCategory)
	}
	if plan.RecommendedSource != "fc2cmadb" {
		t.Fatalf("expected recommended source fc2cmadb, got=%s", plan.RecommendedSource)
	}
	if len(plan.Sources) < 4 {
		t.Fatalf("expected fc2 fallback sources, got=%v", plan.Sources)
	}
	if plan.Sources[0] != "fc2cmadb" || plan.Sources[1] != "fc2" {
		t.Fatalf("unexpected fc2 source order: %v", plan.Sources)
	}
}

func TestDefaultAVScraperSiteConfigIncludesMDCxMigratedSites(t *testing.T) {
	t.Parallel()

	cfg := defaultAVScraperSiteConfig()
	for _, site := range []string{"theporndb", "javdb", "jav321", "mgstage", "fc2cmadb", "fc2", "fc2ppvdb", "fc2hub"} {
		if !stringSliceContains(cfg.EnabledSites, site) {
			t.Fatalf("expected default enabled sites to include %s, got=%v", site, cfg.EnabledSites)
		}
	}

	wantJapanesePrefix := []string{"javdb", "jav321", "r18dev", "mgstage", "javbus"}
	if got := cfg.CategorySiteOrder[avSiteCategoryJapanese]; len(got) < len(wantJapanesePrefix) {
		t.Fatalf("expected japanese order to include MDCx prefix %v, got=%v", wantJapanesePrefix, got)
	} else {
		for i, want := range wantJapanesePrefix {
			if got[i] != want {
				t.Fatalf("expected japanese source %d to be %s, got order=%v", i, want, got)
			}
		}
	}

	wantFC2Prefix := []string{"fc2cmadb", "fc2", "javdb", "fc2ppvdb", "fc2hub"}
	if got := cfg.CategorySiteOrder[avSiteCategoryFC2]; len(got) < len(wantFC2Prefix) {
		t.Fatalf("expected fc2 order to include MDCx prefix %v, got=%v", wantFC2Prefix, got)
	} else {
		for i, want := range wantFC2Prefix {
			if got[i] != want {
				t.Fatalf("expected fc2 source %d to be %s, got order=%v", i, want, got)
			}
		}
	}
}

func TestResolveAVSearchPlanUsesStoredWesternConfigOrder(t *testing.T) {
	t.Parallel()

	svc := NewScraperService(nil, "", "", "", "", 0)
	svc.avConfigStore = fakeAVConfigStore{
		config: AVScraperSiteConfig{
			EnabledSites: []string{"javdb", "theporndb", "javlibrary"},
			CategorySiteOrder: map[string][]string{
				avSiteCategoryWestern: {"theporndb", "javdb"},
			},
		},
	}

	plan, err := svc.resolveAVSearchPlan(context.Background(), "Brazzers office affair", AVPreviewOptions{})
	if err != nil {
		t.Fatalf("resolveAVSearchPlan returned error: %v", err)
	}

	if plan.SiteCategory != avSiteCategoryWestern {
		t.Fatalf("expected western category, got=%s", plan.SiteCategory)
	}
	if plan.RecommendedSource != "theporndb" {
		t.Fatalf("expected recommended source theporndb, got=%s", plan.RecommendedSource)
	}
	if len(plan.Sources) != 2 || plan.Sources[0] != "theporndb" || plan.Sources[1] != "javdb" {
		t.Fatalf("unexpected stored config order: %v", plan.Sources)
	}
}

func TestResolveAVSearchPlanAllowsExplicitSiteSourceOverride(t *testing.T) {
	t.Parallel()

	svc := NewScraperService(nil, "", "", "", "", 0)
	svc.avConfigStore = fakeAVConfigStore{
		config: AVScraperSiteConfig{
			EnabledSites: []string{"javdb", "javlibrary"},
		},
	}

	plan, err := svc.resolveAVSearchPlan(context.Background(), "SSIS-123", AVPreviewOptions{
		SiteCategory: avSiteCategoryJapanese,
		SiteSource:   "javlibrary",
	})
	if err != nil {
		t.Fatalf("resolveAVSearchPlan returned error: %v", err)
	}

	if plan.SiteCategory != avSiteCategoryJapanese {
		t.Fatalf("expected japanese category, got=%s", plan.SiteCategory)
	}
	if plan.RecommendedSource != "javlibrary" {
		t.Fatalf("expected explicit recommended source javlibrary, got=%s", plan.RecommendedSource)
	}
	if len(plan.Sources) != 1 || plan.Sources[0] != "javlibrary" {
		t.Fatalf("expected explicit single source list, got=%v", plan.Sources)
	}
}

func stringSliceContains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestUpgradeFC2SitesRespectsAdminSelection(t *testing.T) {
	old := AVScraperSiteConfig{EnabledSites: []string{"theporndb", "javdb", "jav321", "mgstage", "javbus", "javlibrary", "airav_cc", "avsex", "getchu", "mywife", "fc2ppvdb", "fc2club", "fc2", "fc2hub"}, CategorySiteOrder: map[string][]string{"fc2": {"fc2ppvdb", "fc2club", "fc2", "fc2hub", "javdb"}}}
	cfg := old
	FilterAVSites(&cfg)
	if cfg.CategorySiteOrder["fc2"][0] != "fc2cmadb" || stringSliceContains(cfg.EnabledSites, "fc2club") {
		t.Fatal(cfg)
	}
	svc := NewScraperService(nil, "", "", "", "", 0)
	svc.avConfigStore = fakeAVConfigStore{config: old}
	if svc.loadAVScraperSiteConfig(context.Background()).CategorySiteOrder["fc2"][0] != "fc2cmadb" {
		t.Fatal("服务端未同步旧默认列表")
	}
	old.CategorySiteOrder["fc2"] = []string{"fc2club", "fc2"}
	FilterAVSites(&old)
	if old.CategorySiteOrder["fc2"][0] != "fc2club" || stringSliceContains(old.EnabledSites, "fc2cmadb") {
		t.Fatal("覆盖自定义站点", old)
	}
}
