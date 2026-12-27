// MCP support: a single POST /mcp endpoint implementing the Model
// Context Protocol's Streamable HTTP transport (JSON-RPC 2.0, one
// request per response, no server-to-client streaming since every
// tool here is a quick, synchronous call). It is stateless -- no
// Mcp-Session-Id is issued -- and authenticated the same way as the
// rest of the API, via requireAuth (in practice, always an
// Authorization: Bearer <api token> header here, since MCP clients
// don't carry browser cookies).
//
// Only the owner with write access may change networks or devices.
// Organization changes and gateway operations are never MCP tools.
package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/antonio-damaso/ztpanel/internal/orgsvc"
)

const mcpProtocolVersion = "2025-06-18"

type jsonrpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonrpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	var msg jsonrpcMessage
	if err := decodeJSON(r, &msg); err != nil {
		writeJSONRPCError(w, http.StatusBadRequest, nil, -32700, "parse error")
		return
	}

	isNotification := len(msg.ID) == 0 || string(msg.ID) == "null"
	result, rpcErr := s.dispatchMCP(msg.Method, msg.Params, currentCaller(r))

	if isNotification {
		// JSON-RPC notifications get no response body at all.
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if rpcErr != nil {
		writeJSONRPCError(w, http.StatusOK, msg.ID, rpcErr.Code, rpcErr.Message)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"jsonrpc": "2.0",
		"id":      json.RawMessage(msg.ID),
		"result":  result,
	})
}

func writeJSONRPCError(w http.ResponseWriter, status int, id json.RawMessage, code int, message string) {
	body := map[string]any{"jsonrpc": "2.0", "error": jsonrpcError{Code: code, Message: message}}
	if id != nil {
		body["id"] = id
	} else {
		body["id"] = nil
	}
	writeJSON(w, status, body)
}

func (s *Server) dispatchMCP(method string, params json.RawMessage, u caller) (any, *jsonrpcError) {
	switch method {
	case "initialize":
		return map[string]any{
			"protocolVersion": mcpProtocolVersion,
			"serverInfo":      map[string]any{"name": "ztpanel", "version": orbitVersion},
			"capabilities":    map[string]any{"tools": map[string]any{}},
		}, nil

	case "notifications/initialized":
		return nil, nil

	case "ping":
		return map[string]any{}, nil

	case "tools/list":
		tools := make([]map[string]any, 0, len(mcpTools))
		for _, tool := range mcpTools {
			if name := toString(tool["name"]); u.mayUseTool(name) && (s.zt != nil || !mcpMutatingTools[name]) {
				tools = append(tools, tool)
			}
		}
		return map[string]any{"tools": tools}, nil

	case "tools/call":
		return s.handleToolCall(params, u)

	default:
		return nil, &jsonrpcError{Code: -32601, Message: "method not found: " + method}
	}
}

// mcpMutatingTools are the tools a read-only API token may not call.
// Everything else here (list_*, get_*) only reads data.
var mcpMutatingTools = map[string]bool{
	"create_network": true,
	"update_network": true,
	"delete_network": true,
	"update_member":  true,
	"delete_member":  true,
}

func (u caller) mayUseTool(name string) bool {
	switch name {
	case "list_networks", "get_network", "list_members", "get_member", "list_organizations", "get_organization", "list_organization_networks":
		return true
	case "get_activity":
		return u.owner
	default:
		return mcpMutatingTools[name] && u.owner && !u.readOnly
	}
}

type toolCallParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

func (s *Server) handleToolCall(params json.RawMessage, u caller) (any, *jsonrpcError) {
	var p toolCallParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, &jsonrpcError{Code: -32602, Message: "invalid params"}
	}

	tool, ok := mcpToolHandlers[p.Name]
	if !ok {
		return nil, &jsonrpcError{Code: -32602, Message: "unknown tool: " + p.Name}
	}
	if !u.mayUseTool(p.Name) || (s.zt == nil && mcpMutatingTools[p.Name]) {
		return toolFailure("access denied"), nil
	}
	if p.Arguments == nil {
		p.Arguments = map[string]any{}
	}

	if p.Name == "get_network" || p.Name == "get_member" || p.Name == "list_members" {
		if !s.canReadNetwork(u, argString(p.Arguments, "network_id")) ||
			(p.Name == "get_member" && (!networkIDPattern.MatchString(argString(p.Arguments, "network_id")) || !memberIDPattern.MatchString(argString(p.Arguments, "address")))) {
			return toolFailure("access denied"), nil
		}
	}
	if (p.Name == "update_member" || p.Name == "delete_member") && !memberIDPattern.MatchString(argString(p.Arguments, "address")) {
		return toolFailure("invalid member address"), nil
	}
	if mcpMutatingTools[p.Name] {
		s.networkMu.Lock()
		defer s.networkMu.Unlock()
		if p.Name != "create_network" {
			if err := s.mayWrite(argString(p.Arguments, "network_id"), argString(p.Arguments, "address"), false); err != nil {
				return toolFailure(err.Error()), nil
			}
		}
	}
	result, err := tool(s, u, p.Arguments)
	if err != nil {
		if !u.owner {
			return toolFailure("requested data unavailable"), nil
		}
		return toolFailure(err.Error()), nil
	}

	text, marshalErr := json.Marshal(result)
	if marshalErr != nil {
		return nil, &jsonrpcError{Code: -32603, Message: "internal error"}
	}
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": string(text)}},
	}, nil
}

func toolFailure(reason string) map[string]any {
	return map[string]any{"content": []map[string]any{{"type": "text", "text": reason}}, "isError": true}
}

// ---- argument helpers ----

func argString(args map[string]any, key string) string {
	s, _ := args[key].(string)
	return s
}

func argObject(args map[string]any, key string) map[string]any {
	if m, ok := args[key].(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func argLimit(args map[string]any, key string, def int) int {
	n, ok := args[key].(float64) // JSON numbers decode as float64
	if !ok || n <= 0 {
		return def
	}
	return int(n)
}

// ---- tool catalog ----

type mcpToolHandler func(s *Server, u caller, args map[string]any) (any, error)

var mcpToolHandlers = map[string]mcpToolHandler{
	"list_networks": func(s *Server, u caller, _ map[string]any) (any, error) { return s.personalNetworks(u) },
	"get_network": func(s *Server, u caller, a map[string]any) (any, error) {
		net, err := s.network(argString(a, "network_id"))
		return u.networkView(net), err
	},
	"create_network": mcpCreateNetwork,
	"update_network": mcpUpdateNetwork,
	"delete_network": mcpDeleteNetwork,
	"list_members": func(s *Server, u caller, a map[string]any) (any, error) {
		rows, err := s.networkMembers(argString(a, "network_id"))
		return u.membersView(rows), err
	},
	"get_member": func(s *Server, u caller, a map[string]any) (any, error) {
		member, err := s.zt.GetMember(argString(a, "network_id"), argString(a, "address"))
		return u.memberView(member), err
	},
	"update_member":              mcpUpdateMember,
	"delete_member":              mcpDeleteMember,
	"list_organizations":         func(s *Server, u caller, _ map[string]any) (any, error) { return s.organizationsFor(u) },
	"get_organization":           mcpGetOrganization,
	"list_organization_networks": mcpListOrganizationNetworks,
	"get_activity": func(s *Server, _ caller, a map[string]any) (any, error) {
		return s.audit.Recent(argLimit(a, "limit", 50))
	},
}

func mcpCreateNetwork(s *Server, u caller, args map[string]any) (any, error) {
	net, err := s.createNetwork(argString(args, "name"), argString(args, "subnet"))
	if err != nil {
		return nil, err
	}
	s.audit.Record(u.username, "created network", toString(net["name"])+" ("+toString(net["nwid"])+")", "via MCP")
	return net, nil
}

func mcpUpdateNetwork(s *Server, u caller, args map[string]any) (any, error) {
	id := argString(args, "network_id")
	fields := argObject(args, "fields")
	if err := s.checkNetworkUpdate(id, fields); err != nil {
		return nil, err
	}
	net, err := s.zt.UpsertNetwork(id, fields)
	if err != nil {
		return nil, err
	}
	s.audit.Record(u.username, "updated network", toString(net["name"])+" ("+id+")", changedFieldNames(fields)+" (via MCP)")
	return net, nil
}

func mcpDeleteNetwork(s *Server, u caller, args map[string]any) (any, error) {
	id := argString(args, "network_id")
	name := id
	if net, err := s.zt.GetNetwork(id); err == nil {
		name = toString(net["name"]) + " (" + id + ")"
	}
	if err := s.deleteNetwork(id); err != nil {
		return nil, err
	}
	s.audit.Record(u.username, "deleted network", name, "via MCP")
	return map[string]any{"deleted": true}, nil
}

func mcpUpdateMember(s *Server, u caller, args map[string]any) (any, error) {
	networkID, addr := argString(args, "network_id"), argString(args, "address")
	fields := argObject(args, "fields")
	member, err := s.zt.UpsertMember(networkID, addr, fields)
	if err != nil {
		return nil, err
	}
	s.audit.Record(u.username, "updated member", addr+" on "+networkID, changedFieldNames(fields)+" (via MCP)")
	return member, nil
}

func mcpDeleteMember(s *Server, u caller, args map[string]any) (any, error) {
	networkID, addr := argString(args, "network_id"), argString(args, "address")
	if err := s.zt.DeleteMember(networkID, addr); err != nil {
		return nil, err
	}
	s.audit.Record(u.username, "removed member", addr+" from "+networkID, "via MCP")
	return map[string]any{"deleted": true}, nil
}

func mcpGetOrganization(s *Server, u caller, args map[string]any) (any, error) {
	org, err := s.organizationFor(u, argString(args, "organization_id"))
	if err != nil {
		return nil, mcpOrgError(err)
	}
	return org, nil
}

func mcpListOrganizationNetworks(s *Server, u caller, args map[string]any) (any, error) {
	org, err := s.organizationFor(u, argString(args, "organization_id"))
	if err != nil {
		return nil, mcpOrgError(err)
	}
	return s.organizationNetworks(u, org)
}

func mcpOrgError(err error) error {
	if err == orgsvc.ErrNotFound {
		return errors.New("organization not found")
	}
	return errors.New("not a member of this organization")
}

// mcpTools describes every tool above for tools/list, as plain JSON
// Schema. Kept as data right next to the handler map above so a new
// tool is always added in both places at once.
var mcpTools = []map[string]any{
	{
		"name":        "list_networks",
		"description": "List the owner's personal networks. Viewers use list_organization_networks for their organizations.",
		"inputSchema": objSchema(nil, nil),
	},
	{
		"name":        "get_network",
		"description": "Get permitted details of a ZeroTier or AmneziaWG network.",
		"inputSchema": objSchema(map[string]any{"network_id": strSchema("Network ID returned by list_networks or list_organization_networks")}, []string{"network_id"}),
	},
	{
		"name":        "create_network",
		"description": "Create a new ZeroTier network.",
		"inputSchema": objSchema(map[string]any{"name": strSchema("A human-readable name for the network"), "subnet": strSchema("Optional private IPv4 CIDR /16 to /30, otherwise selected automatically")}, []string{"name"}),
	},
	{
		"name":        "update_network",
		"description": "Update a ZeroTier network. `fields` is merged into the network's config by the controller (e.g. name, private, routes, ipAssignmentPools, v4AssignMode, dns, authTokens).",
		"inputSchema": objSchema(map[string]any{
			"network_id": strSchema("The network's 16-character ID"),
			"fields":     map[string]any{"type": "object", "description": "Partial network object to merge, e.g. {\"name\": \"new-name\", \"private\": true}"},
		}, []string{"network_id", "fields"}),
	},
	{
		"name":        "delete_network",
		"description": "Permanently delete a ZeroTier network.",
		"inputSchema": objSchema(map[string]any{"network_id": strSchema("The network's 16-character ID")}, []string{"network_id"}),
	},
	{
		"name":        "list_members",
		"description": "List network members with available ZeroTier status or AmneziaWG handshake information.",
		"inputSchema": objSchema(map[string]any{"network_id": strSchema("Network ID returned by list_networks or list_organization_networks")}, []string{"network_id"}),
	},
	{
		"name":        "get_member",
		"description": "Get full detail for one network member by its 10-character ZeroTier address.",
		"inputSchema": objSchema(map[string]any{
			"network_id": strSchema("The network's 16-character ID"),
			"address":    strSchema("The member's 10-character ZeroTier address"),
		}, []string{"network_id", "address"}),
	},
	{
		"name":        "update_member",
		"description": "Update a network member. `fields` is merged into the member's config (e.g. authorized, activeBridge, name, ipAssignments).",
		"inputSchema": objSchema(map[string]any{
			"network_id": strSchema("The network's 16-character ID"),
			"address":    strSchema("The member's 10-character ZeroTier address"),
			"fields":     map[string]any{"type": "object", "description": "Partial member object to merge, e.g. {\"authorized\": true}"},
		}, []string{"network_id", "address", "fields"}),
	},
	{
		"name":        "delete_member",
		"description": "Remove a member from a network.",
		"inputSchema": objSchema(map[string]any{
			"network_id": strSchema("The network's 16-character ID"),
			"address":    strSchema("The member's 10-character ZeroTier address"),
		}, []string{"network_id", "address"}),
	},
	{
		"name":        "list_organizations",
		"description": "List organizations visible to this account.",
		"inputSchema": objSchema(nil, nil),
	},
	{
		"name":        "get_organization",
		"description": "Get a visible organization and assigned networks. Only the panel owner sees the roster.",
		"inputSchema": objSchema(map[string]any{"organization_id": strSchema("The organization's ID")}, []string{"organization_id"}),
	},
	{
		"name":        "list_organization_networks",
		"description": "List the networks assigned to a visible organization.",
		"inputSchema": objSchema(map[string]any{"organization_id": strSchema("The organization's ID")}, []string{"organization_id"}),
	},
	{
		"name":        "get_activity",
		"description": "Get the most recent activity log entries (who did what, and when).",
		"inputSchema": objSchema(map[string]any{"limit": map[string]any{"type": "integer", "description": "Max entries to return (default 50)"}}, nil),
	},
}

func strSchema(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func objSchema(properties map[string]any, required []string) map[string]any {
	schema := map[string]any{"type": "object"}
	if properties != nil {
		schema["properties"] = properties
	} else {
		schema["properties"] = map[string]any{}
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}
