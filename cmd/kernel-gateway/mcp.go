package main

import (
	"encoding/json"
	"net/http"

	"github.com/ai-development-kernel/ai-development-kernel/auth"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/workflow"
)

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type mcpToolCatalog struct {
	tools           []map[string]any
	commands        map[string]struct{}
	workflowExposed bool
}

func newMCPToolCatalog(service *gateway.Service, hosts []hostStatus) mcpToolCatalog {
	capabilities := service.Capabilities()
	catalog := mcpToolCatalog{
		commands: make(map[string]struct{}, len(capabilities)),
	}
	if len(hosts) == 0 {
		catalog.tools = make([]map[string]any, 0, len(capabilities)+1)
		for _, capability := range capabilities {
			catalog.addCommand(capability.Command, "Governed Kernel command")
		}
		catalog.tools = append(catalog.tools, map[string]any{
			"name":        "workflow.execute",
			"description": "Governed Kernel workflow",
			"inputSchema": map[string]any{"type": "object"},
		})
		catalog.workflowExposed = true
		return catalog
	}

	eligible := make(map[string]hostCapabilityStatus)
	for _, status := range hosts {
		for _, capability := range status.Capabilities {
			if capability.Active && capability.PolicyAligned {
				eligible[capability.Command] = capability
			}
		}
	}
	catalog.tools = make([]map[string]any, 0, len(eligible))
	for _, capability := range capabilities {
		hostCapability, found := eligible[capability.Command]
		if !found {
			continue
		}
		catalog.addCommand(
			capability.Command,
			"Governed Host command from "+hostCapability.Owner+
				" (risk "+hostCapability.RiskLevel+")",
		)
	}
	return catalog
}

func (catalog *mcpToolCatalog) addCommand(command string, description string) {
	catalog.commands[command] = struct{}{}
	catalog.tools = append(catalog.tools, map[string]any{
		"name":        "command." + command,
		"description": description,
		"inputSchema": map[string]any{"type": "object"},
	})
}

func handleMCP(
	writer http.ResponseWriter,
	request *http.Request,
	service *gateway.Service,
	executor *workflow.Executor,
	authenticator auth.Authenticator,
	hosts []hostStatus,
) {
	defer request.Body.Close()
	var input mcpRequest
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || input.JSONRPC != "2.0" {
		writeMCPError(writer, input.ID, -32600, "invalid JSON-RPC request")
		return
	}
	switch input.Method {
	case "initialize":
		writeMCPResult(writer, input.ID, map[string]any{
			"protocolVersion": "2025-06-18",
			"serverInfo":      map[string]string{"name": "ai-development-kernel", "version": "0.8.0"},
			"capabilities":    map[string]any{"tools": map[string]any{}},
		})
	case "tools/list":
		catalog := newMCPToolCatalog(service, hosts)
		writeMCPResult(writer, input.ID, map[string]any{"tools": catalog.tools})
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(input.Params, &params); err != nil {
			writeMCPError(writer, input.ID, -32602, "invalid tools/call parameters")
			return
		}
		catalog := newMCPToolCatalog(service, hosts)
		if params.Name == "workflow.execute" {
			if !catalog.workflowExposed {
				writeMCPError(writer, input.ID, -32602, "unknown governed tool")
				return
			}
			var value workflow.Request
			if err := json.Unmarshal(params.Arguments, &value); err != nil {
				writeMCPError(writer, input.ID, -32602, "invalid workflow request")
				return
			}
			if err := authenticateWorkflow(request, authenticator, &value); err != nil {
				writeMCPError(writer, input.ID, -32001, err.Error())
				return
			}
			result, err := executor.Execute(request.Context(), value)
			if err != nil {
				writeMCPError(writer, input.ID, -32002, err.Error())
				return
			}
			writeMCPResult(writer, input.ID, mcpContent(result))
			return
		}
		const prefix = "command."
		if len(params.Name) <= len(prefix) || params.Name[:len(prefix)] != prefix {
			writeMCPError(writer, input.ID, -32602, "unknown governed tool")
			return
		}
		var value gateway.Envelope
		if err := json.Unmarshal(params.Arguments, &value); err != nil {
			writeMCPError(writer, input.ID, -32602, "invalid command envelope")
			return
		}
		if err := authenticateEnvelope(request, authenticator, &value); err != nil {
			writeMCPError(writer, input.ID, -32001, err.Error())
			return
		}
		if params.Name != prefix+value.Command {
			writeMCPError(writer, input.ID, -32602, "tool name and command do not match")
			return
		}
		if _, found := catalog.commands[value.Command]; !found {
			writeMCPError(writer, input.ID, -32602, "unknown governed tool")
			return
		}
		record, replayed, err := service.Execute(request.Context(), value)
		if err != nil {
			writeMCPError(writer, input.ID, -32002, err.Error())
			return
		}
		writeMCPResult(writer, input.ID, mcpContent(map[string]any{
			"replayed": replayed, "evidence": record.Evidence, "result": record.Result,
		}))
	default:
		writeMCPError(writer, input.ID, -32601, "method not found")
	}
}

func mcpContent(value any) map[string]any {
	encoded, _ := json.Marshal(value)
	return map[string]any{"content": []map[string]string{{"type": "text", "text": string(encoded)}}}
}

func writeMCPResult(writer http.ResponseWriter, id json.RawMessage, result any) {
	writeJSON(writer, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func writeMCPError(writer http.ResponseWriter, id json.RawMessage, code int, message string) {
	writeJSON(writer, http.StatusOK, map[string]any{
		"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": message},
	})
}
