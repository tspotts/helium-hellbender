package gcp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

// The Software inventory (#413, ADR 0016): an instance's operating system and
// installed packages as the OS Config agent reports them. The GCP Source reads
// it from OS Config's inventories.list, one call per zone that holds
// instances (a wildcard location is UNIMPLEMENTED), and hands each instance's
// to the Templates as .inventory.

// withJoinFields adds the two Request fields the inventory joins on: the
// instance id, and the zone the call is made for.
func withJoinFields(fields []string) []string {
	if len(fields) == 0 {
		return fields // whole instances already carry both
	}
	out := append([]string{}, fields...)
	for _, need := range []string{"id", "zone"} {
		have := false
		for _, f := range out {
			have = have || f == need
		}
		if !have {
			out = append(out, need)
		}
	}
	return out
}

// denied reports whether OS Config refused the project: the API is off, or the
// role is missing (403, 404). A rate limit is not a denial.
func denied(err error) bool {
	var se *statusError
	if !errors.As(err, &se) || se.RateLimited {
		return false
	}
	return se.Status == http.StatusForbidden || se.Status == http.StatusNotFound
}

// KeepInventory gives a projected instance of a Sample the .inventory a Sync
// with these package globs would have attached: the Sample holds every package,
// and the Request fields never cut .inventory off because it is not an API
// field. With no globs the instance is returned as it is.
func KeepInventory(projected, original any, globs []string) any {
	if len(globs) == 0 {
		return projected
	}
	orig, ok := original.(map[string]any)
	if !ok {
		return projected
	}
	inv, ok := orig["inventory"].(map[string]any)
	if !ok {
		return projected
	}
	view, ok := projected.(map[string]any)
	if !ok {
		return projected
	}
	kept := map[string]any{}
	if pkgs, ok := inv["packages"].(map[string]any); ok {
		for name, ver := range pkgs {
			if matchesAny(globs, name) {
				kept[name] = ver
			}
		}
	}
	out := map[string]any{}
	for k, v := range view {
		out[k] = v
	}
	filtered := map[string]any{}
	for k, v := range inv {
		filtered[k] = v
	}
	filtered["packages"] = kept
	out["inventory"] = filtered
	return out
}

// inventoryList is one page of inventories.list.
type inventoryList struct {
	Inventories []struct {
		Name       string `json:"name"`
		UpdateTime string `json:"updateTime"`
		OSInfo     struct {
			LongName             string `json:"longName"`
			ShortName            string `json:"shortName"`
			Version              string `json:"version"`
			KernelRelease        string `json:"kernelRelease"`
			OSConfigAgentVersion string `json:"osconfigAgentVersion"`
		} `json:"osInfo"`
		Items map[string]struct {
			InstalledPackage map[string]map[string]any `json:"installedPackage"`
		} `json:"items"`
	} `json:"inventories"`
	NextPageToken string `json:"nextPageToken"`
}

// softwareInventories lists one zone's inventories as Template data keyed by
// Compute instance id: os, packages (only names matching opts.InventoryPackages)
// and updated.
func (c *Client) softwareInventories(ctx context.Context, project, zone string, opts Options) (map[string]map[string]any, error) {
	base := c.osconfigBase() + "/v1/projects/" + url.PathEscape(project) +
		"/locations/" + url.PathEscape(zone) + "/instances/-/inventories"
	out := map[string]map[string]any{}
	token := ""
	for {
		q := url.Values{}
		q.Set("view", "FULL")
		q.Set("pageSize", "100")
		if token != "" {
			q.Set("pageToken", token)
		}
		var page inventoryList
		if err := c.get(ctx, base+"?"+q.Encode(), opts.QuotaProject, &page); err != nil {
			return nil, err
		}
		for _, inv := range page.Inventories {
			id := instanceID(inv.Name)
			if id == "" {
				continue
			}
			pkgs := map[string]any{}
			for _, item := range inv.Items {
				for _, pkg := range item.InstalledPackage {
					name, ver := packageNameVersion(pkg)
					if name != "" && matchesAny(opts.InventoryPackages, name) {
						pkgs[name] = ver
					}
				}
			}
			out[id] = map[string]any{
				"os": map[string]any{
					"long_name": inv.OSInfo.LongName, "short_name": inv.OSInfo.ShortName,
					"version": inv.OSInfo.Version, "kernel_release": inv.OSInfo.KernelRelease,
					"osconfig_agent_version": inv.OSInfo.OSConfigAgentVersion,
				},
				"packages": pkgs,
				"updated":  rfc3339(inv.UpdateTime),
			}
		}
		if page.NextPageToken == "" {
			return out, nil
		}
		token = page.NextPageToken
	}
}

// instanceID is the Compute instance id in an inventory name,
// projects/<number>/locations/<zone>/instances/<id>/inventory.
func instanceID(name string) string {
	_, rest, ok := strings.Cut(name, "/instances/")
	if !ok {
		return ""
	}
	id, _, _ := strings.Cut(rest, "/")
	return id
}

// packageNameVersion reads one installed package, whichever package manager
// reported it (apt, yum, zypper, googet and COS say packageName and version; a
// Windows application says displayName and displayVersion).
func packageNameVersion(pkg map[string]any) (name, version string) {
	str := func(keys ...string) string {
		for _, k := range keys {
			if s, ok := pkg[k].(string); ok && s != "" {
				return s
			}
		}
		return ""
	}
	return str("packageName", "displayName"), str("version", "displayVersion")
}

func matchesAny(globs []string, name string) bool {
	for _, g := range globs {
		if ok, _ := path.Match(g, name); ok {
			return true
		}
	}
	return false
}

// rfc3339 renders the agent's update time to the second; an unparsable time is
// passed through as written.
func rfc3339(s string) string {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return s
	}
	return t.UTC().Format(time.RFC3339)
}
