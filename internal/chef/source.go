// Package chef is the Chef Source adapter. It queries the Chef Server's
// partial node search over HTTPS, signing each request itself (see Signer),
// and needs no third-party tool on PATH.
package chef

import "github.com/tspotts/helium-hellbender/internal/model"

type node struct {
	Name            string   `json:"name"`
	FQDN            string   `json:"fqdn"`
	IPAddress       string   `json:"ipaddress"`
	PlatformVersion string   `json:"platform_version"`
	PolicyName      string   `json:"policy_name"`
	PolicyGroup     string   `json:"policy_group"`
	Tags            []string `json:"tags"`
	Roles           []string `json:"roles"`
}

func observe(source string, n node) model.Observation {
	o := model.Observation{
		Source: source, Scope: source,
		Name:       n.Name,
		Attributes: map[string]model.Values{},
	}
	if n.FQDN != "" {
		o.Name = n.FQDN
	}
	if n.IPAddress != "" {
		o.Addresses = []model.Address{{Kind: model.KindInternal, Value: n.IPAddress}}
	}
	if n.FQDN == "" && n.IPAddress == "" {
		o.Attributes["unaddressed"] = model.Values{"true"}
	}
	if n.PlatformVersion != "" {
		o.Attributes["platform_version"] = model.Values{n.PlatformVersion}
	}
	if n.PolicyName != "" {
		o.Attributes["policy_name"] = model.Values{n.PolicyName}
	}
	if n.PolicyGroup != "" {
		o.Attributes["policy_group"] = model.Values{n.PolicyGroup}
	}
	if len(n.Tags) > 0 {
		o.Attributes["tag"] = n.Tags
	}
	if len(n.Roles) > 0 {
		o.Attributes["role"] = n.Roles
	}
	return o
}
