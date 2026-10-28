package chef

// layers are a node's attribute layers, lowest precedence first. A partial
// search path addresses the node with these merged, so a `fields` path never
// names a layer.
var layers = []string{"default", "normal", "override", "automatic"}

// NodeView is a whole node as a `fields` path sees it: the attribute layers
// merged by precedence, with the node's own top-level keys (name,
// chef_environment, run_list, policy_name...) on top. A node with no layer
// (what a partial search returns) is already a view and is returned as is.
//
// UNVERIFIED: the merge order and the top-level overlay follow how Chef
// indexes a node; no recording compares a whole node with a partial search of
// the same node.
func NodeView(node map[string]any) map[string]any {
	isLayer := map[string]bool{}
	for _, l := range layers {
		isLayer[l] = true
	}
	found := false
	view := map[string]any{}
	for _, l := range layers {
		if m, ok := node[l].(map[string]any); ok {
			found = true
			mergeInto(view, m)
		}
	}
	if !found {
		return node
	}
	for k, v := range node {
		if !isLayer[k] {
			view[k] = v
		}
	}
	return view
}

// mergeInto deep-merges src into dst: hashes merge, anything else replaces.
func mergeInto(dst, src map[string]any) {
	for k, v := range src {
		sm, srcMap := v.(map[string]any)
		dm, dstMap := dst[k].(map[string]any)
		if srcMap && dstMap {
			mergeInto(dm, sm)
			continue
		}
		if srcMap {
			c := map[string]any{}
			mergeInto(c, sm)
			v = c
		}
		dst[k] = v
	}
}

// ApplyFields is a partial search applied to a node view: each result name
// maps to what its path finds, or nil when the path is missing. A path goes
// through hashes only; through a string, number or list it finds nothing, as
// the server answers. The "ERROR - Attribute does not exist" answer counts as
// missing too, so the result is what Templates see.
func ApplyFields(view map[string]any, fields map[string][]string) map[string]any {
	out := make(map[string]any, len(fields))
	for name, path := range fields {
		var cur any = view
		for _, el := range path {
			m, ok := cur.(map[string]any)
			if !ok {
				cur = nil
				break
			}
			cur = m[el]
		}
		if s, ok := cur.(string); ok && s == missingAttribute {
			cur = nil
		}
		out[name] = cur
	}
	return out
}
