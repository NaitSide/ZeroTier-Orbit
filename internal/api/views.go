package api

// Only return fields needed for viewing the network and device status.
// Controller-specific fields can contain join tokens, identities and physical
// endpoints. Project nested objects too, including each path in a peer.
func fieldsOf(src map[string]any, keys ...string) map[string]any {
	dst := make(map[string]any, len(keys))
	for _, key := range keys {
		if v, ok := src[key]; ok {
			dst[key] = v
		}
	}
	return dst
}

func projectRecords(value any, keys ...string) []map[string]any {
	rows, _ := value.([]any)
	out := make([]map[string]any, 0, len(rows))
	for _, item := range rows {
		if row, ok := item.(map[string]any); ok {
			out = append(out, fieldsOf(row, keys...))
		}
	}
	return out
}

func (u caller) networkView(net map[string]any) map[string]any {
	if !u.readOnly {
		return net
	}
	out := fieldsOf(net, "nwid", "id", "name", "private", "memberCount", "engine")
	out["routes"] = projectRecords(net["routes"], "target", "via")
	return out
}

func (u caller) memberView(member map[string]any) map[string]any {
	if !u.readOnly {
		return member
	}
	if member["engine"] == "amneziawg" {
		return fieldsOf(member, "address", "name", "ipAssignments", "monitor", "handshake", "recentHandshake", "peerUnavailable")
	}
	out := fieldsOf(member, "address", "name", "authorized", "ipAssignments", "peerUnavailable")
	if peer, ok := member["peer"].(map[string]any); ok {
		summary := fieldsOf(peer, "versionMajor", "latency", "tunneled")
		if paths, exists := peer["paths"]; exists {
			// Preserve the difference between no direct paths ([]) and invalid data.
			rows, valid := paths.([]any)
			safe := projectRecords(paths, "active", "expired", "preferred")
			if valid && len(rows) == len(safe) {
				summary["paths"] = safe
			} else {
				summary["paths"] = nil
			}
		}
		out["peer"] = summary
	}
	return out
}

func (u caller) membersView(rows []map[string]any) []map[string]any {
	if u.readOnly {
		for i, row := range rows {
			rows[i] = u.memberView(row)
		}
	}
	return rows
}
