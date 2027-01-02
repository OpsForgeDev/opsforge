package mcp

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func object(required []string, props map[string]any) map[string]any {
	return map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}
}

var (
	str   = map[string]any{"type": "string"}
	files = map[string]any{"type": "array", "items": object([]string{"path", "content"},
		map[string]any{"path": str, "content": str})}
)

// tools is MCP contract v1.
var tools = []tool{
	{"project_list", "Registered projects, their environments and whether each is production. current is true when this session was started inside that project's folder; if more than one is current, ask the person which; if none is, do not use another: ask for opsforge init in this folder, or a start in the project's folder.", object([]string{}, map[string]any{})},
	{"project_inspect", "Health code of one project.", object([]string{"project"}, map[string]any{"project": str})},
	{"operation_catalog", "Operations, their classes, parameters and target kind.", object([]string{}, map[string]any{})},
	{"change_validate", "Check the format and limits of a change set, nothing else: it takes only files, has no project field and does not read any project. Paths are relative to the project root; content is the whole new file.",
		object([]string{"files"}, map[string]any{"files": files})},
	{"change_propose", "Save a file change set for the person to review. Writes nothing to the project. A set with nothing to change (every file already has the proposed content) is refused.",
		object([]string{"project", "files"}, map[string]any{"project": str, "files": files})},
	{"operation_propose", "Save one operation for the person to review. Runs nothing. Name an environment only for an operation with a target kind.",
		object([]string{"project", "operation"}, map[string]any{"project": str, "operation": str, "environment": str,
			"params": map[string]any{"type": "object", "additionalProperties": str},
			"flags":  map[string]any{"type": "array", "items": str}})},
	{"operation_status", "Status of a request from this session: pending, applied, closed or expired, with stored references.",
		object([]string{"request_id"}, map[string]any{"request_id": str})},
	{"request_cancel", "Withdraw a pending request from this session.", object([]string{"request_id"}, map[string]any{"request_id": str})},
}
