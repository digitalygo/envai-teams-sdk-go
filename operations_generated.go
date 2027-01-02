package envai

import (
	"context"
	"encoding/json"
)

type AcknowledgeImageGenerationNotificationParams struct {
}

func (c *PublicCallbackClient) AcknowledgeImageGenerationNotification(ctx context.Context, req AcknowledgeImageGenerationNotificationParams) error {
	p := map[string]any{}

	return c.core.call(ctx, "acknowledgeImageGenerationNotification", p, nil, nil)
}

type DeliverWorkflowResultParams struct {
	ChatID string
	Body   NativeDeliveryRequest
}

func (c *Client) DeliverWorkflowResult(ctx context.Context, req DeliverWorkflowResultParams) (NativeDeliveryReceipt, error) {
	p := map[string]any{}
	p["chat_id"] = req.ChatID
	var out NativeDeliveryReceipt
	err := c.call(ctx, "deliverWorkflowResult", p, req.Body, &out)
	return out, err
}

type DelegateToTeamParams struct {
	ChatID string
	Body   TeamDelegationRequest
}

func (c *Client) DelegateToTeam(ctx context.Context, req DelegateToTeamParams) (TeamDelegationReceipt, error) {
	p := map[string]any{}
	p["chat_id"] = req.ChatID
	var out TeamDelegationReceipt
	err := c.call(ctx, "delegateToTeam", p, req.Body, &out)
	return out, err
}

type GetDetachedTaskParams struct {
	ChatID string
	TaskID string
}

func (c *Client) GetDetachedTask(ctx context.Context, req GetDetachedTaskParams) (DetachedTaskSnapshot, error) {
	p := map[string]any{}
	p["chat_id"] = req.ChatID
	p["task_id"] = req.TaskID
	var out DetachedTaskSnapshot
	err := c.call(ctx, "getDetachedTask", p, nil, &out)
	return out, err
}

type CancelDetachedTaskParams struct {
	ChatID string
	TaskID string
	Body   CancelDetachedTaskBody
}

func (c *Client) CancelDetachedTask(ctx context.Context, req CancelDetachedTaskParams) (CancelDetachedTaskResult, error) {
	p := map[string]any{}
	p["chat_id"] = req.ChatID
	p["task_id"] = req.TaskID
	var out CancelDetachedTaskResult
	err := c.call(ctx, "cancelDetachedTask", p, req.Body, &out)
	return out, err
}

type ClassifyPhaseParams struct {
	ChatID string
	Body   PhaseClassificationRequest
}

func (c *Client) ClassifyPhase(ctx context.Context, req ClassifyPhaseParams) (PhaseClassificationResult, error) {
	p := map[string]any{}
	p["chat_id"] = req.ChatID
	var out PhaseClassificationResult
	err := c.call(ctx, "classifyPhase", p, req.Body, &out)
	return out, err
}

type ClassifyChoiceParams struct {
	ChatID string
	Body   ChoiceClassificationRequest
}

func (c *Client) ClassifyChoice(ctx context.Context, req ClassifyChoiceParams) (ChoiceClassificationResult, error) {
	p := map[string]any{}
	p["chat_id"] = req.ChatID
	var out ChoiceClassificationResult
	err := c.call(ctx, "classifyChoice", p, req.Body, &out)
	return out, err
}

type StartIndependentJobParams struct {
	ChatID string
	Body   IndependentJobRequest
}

func (c *Client) StartIndependentJob(ctx context.Context, req StartIndependentJobParams) (IndependentJobReceipt, error) {
	p := map[string]any{}
	p["chat_id"] = req.ChatID
	var out IndependentJobReceipt
	err := c.call(ctx, "startIndependentJob", p, req.Body, &out)
	return out, err
}

type SendChatMessageParams struct {
	ChatID         string
	IdempotencyKey Optional[string]
	Body           ChatMessageRequest
}

func (c *Client) SendChatMessage(ctx context.Context, req SendChatMessageParams) (ChatMessageAccepted, error) {
	p := map[string]any{}
	p["chat_id"] = req.ChatID
	if req.IdempotencyKey.Set {
		p["Idempotency-Key"] = req.IdempotencyKey.Value
	}
	var out ChatMessageAccepted
	err := c.call(ctx, "sendChatMessage", p, req.Body, &out)
	return out, err
}

type RecoverChatDictionaryParams struct {
	ChatID string
	TurnID Optional[string]
}

func (c *Client) RecoverChatDictionary(ctx context.Context, req RecoverChatDictionaryParams) (DictionaryRecoveryResponse, error) {
	p := map[string]any{}
	p["chat_id"] = req.ChatID
	if req.TurnID.Set {
		p["turn_id"] = req.TurnID.Value
	}
	var out DictionaryRecoveryResponse
	err := c.call(ctx, "recoverChatDictionary", p, nil, &out)
	return out, err
}

type StreamChatEventsParams struct {
	ChatID string
	After  Optional[int64]
}

func (c *Client) StreamChatEvents(ctx context.Context, req StreamChatEventsParams) (*EventStream, error) {
	return c.Events(ctx, req.ChatID, StreamOptions{After: req.After.Value})
}

type CancelChatTurnParams struct {
	ChatID string
}

func (c *Client) CancelChatTurn(ctx context.Context, req CancelChatTurnParams) (TurnAccepted, error) {
	p := map[string]any{}
	p["chat_id"] = req.ChatID
	var out TurnAccepted
	err := c.call(ctx, "cancelChatTurn", p, nil, &out)
	return out, err
}

type SteerChatTurnParams struct {
	ChatID string
	Body   SteerRequest
}

func (c *Client) SteerChatTurn(ctx context.Context, req SteerChatTurnParams) (TurnAccepted, error) {
	p := map[string]any{}
	p["chat_id"] = req.ChatID
	var out TurnAccepted
	err := c.call(ctx, "steerChatTurn", p, req.Body, &out)
	return out, err
}

type ResolveChatToolParams struct {
	ChatID string
	Body   ToolOutputRequest
}

func (c *Client) ResolveChatTool(ctx context.Context, req ResolveChatToolParams) error {
	p := map[string]any{}
	p["chat_id"] = req.ChatID
	return c.call(ctx, "resolveChatTool", p, req.Body, nil)
}

type ResolveChatApprovalParams struct {
	ChatID string
	Body   ApprovalRequest
}

func (c *Client) ResolveChatApproval(ctx context.Context, req ResolveChatApprovalParams) error {
	p := map[string]any{}
	p["chat_id"] = req.ChatID
	return c.call(ctx, "resolveChatApproval", p, req.Body, nil)
}

type ForkChatParams struct {
	ChatID string
	Body   ForkChatRequest
}

func (c *Client) ForkChat(ctx context.Context, req ForkChatParams) (ChatForked, error) {
	p := map[string]any{}
	p["chat_id"] = req.ChatID
	var out ChatForked
	err := c.call(ctx, "forkChat", p, req.Body, &out)
	return out, err
}

type RestoreChatParams struct {
	ChatID string
	Body   RestoreChatRequest
}

func (c *Client) RestoreChat(ctx context.Context, req RestoreChatParams) (RestoreChatAccepted, error) {
	p := map[string]any{}
	p["chat_id"] = req.ChatID
	var out RestoreChatAccepted
	err := c.call(ctx, "restoreChat", p, req.Body, &out)
	return out, err
}

type GetCapabilitiesParams struct {
}

func (c *Client) GetCapabilities(ctx context.Context, req GetCapabilitiesParams) (Capabilities, error) {
	p := map[string]any{}

	var out Capabilities
	err := c.call(ctx, "getCapabilities", p, nil, &out)
	return out, err
}

type HealthCheckParams struct {
}

func (c *Client) HealthCheck(ctx context.Context, req HealthCheckParams) (HealthCheckResult, error) {
	p := map[string]any{}

	var out HealthCheckResult
	err := c.call(ctx, "healthCheck", p, nil, &out)
	return out, err
}

func (c *PublicCallbackClient) HealthCheck(ctx context.Context, req HealthCheckParams) (HealthCheckResult, error) {
	p := map[string]any{}

	var out HealthCheckResult
	err := c.core.call(ctx, "healthCheck", p, nil, &out)
	return out, err
}

type GetJWKSParams struct {
}

func (c *Client) GetJWKS(ctx context.Context, req GetJWKSParams) (JWKSDocument, error) {
	p := map[string]any{}

	var out JWKSDocument
	err := c.call(ctx, "getJwks", p, nil, &out)
	return out, err
}

func (c *PublicCallbackClient) GetJWKS(ctx context.Context, req GetJWKSParams) (JWKSDocument, error) {
	p := map[string]any{}

	var out JWKSDocument
	err := c.core.call(ctx, "getJwks", p, nil, &out)
	return out, err
}

type CreateWorkspaceParams struct {
	XEnvaiProjectID Optional[string]
	Body            WorkspaceCreateRequest
}

func (c *Client) CreateWorkspace(ctx context.Context, req CreateWorkspaceParams) (Workspace, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out Workspace
	err := c.call(ctx, "createWorkspace", p, req.Body, &out)
	return out, err
}

func (c *HumanSessionClient) CreateWorkspace(ctx context.Context, req CreateWorkspaceParams) (Workspace, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out Workspace
	err := c.core.call(ctx, "createWorkspace", p, req.Body, &out)
	return out, err
}

type ListWorkspacesParams struct {
	XEnvaiProjectID Optional[string]
}

func (c *Client) ListWorkspaces(ctx context.Context, req ListWorkspacesParams) ([]Workspace, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out []Workspace
	err := c.call(ctx, "listWorkspaces", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) ListWorkspaces(ctx context.Context, req ListWorkspacesParams) ([]Workspace, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out []Workspace
	err := c.core.call(ctx, "listWorkspaces", p, nil, &out)
	return out, err
}

type GetWorkspaceParams struct {
	WorkspaceID string
}

func (c *Client) GetWorkspace(ctx context.Context, req GetWorkspaceParams) (Workspace, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	var out Workspace
	err := c.call(ctx, "getWorkspace", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) GetWorkspace(ctx context.Context, req GetWorkspaceParams) (Workspace, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	var out Workspace
	err := c.core.call(ctx, "getWorkspace", p, nil, &out)
	return out, err
}

type UpdateWorkspaceParams struct {
	WorkspaceID string
	Body        WorkspaceUpdateRequest
}

func (c *Client) UpdateWorkspace(ctx context.Context, req UpdateWorkspaceParams) (Workspace, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	var out Workspace
	err := c.call(ctx, "updateWorkspace", p, req.Body, &out)
	return out, err
}

func (c *HumanSessionClient) UpdateWorkspace(ctx context.Context, req UpdateWorkspaceParams) (Workspace, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	var out Workspace
	err := c.core.call(ctx, "updateWorkspace", p, req.Body, &out)
	return out, err
}

type DeleteWorkspaceParams struct {
	WorkspaceID string
}

func (c *Client) DeleteWorkspace(ctx context.Context, req DeleteWorkspaceParams) (CleanupResult, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	var out CleanupResult
	err := c.call(ctx, "deleteWorkspace", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) DeleteWorkspace(ctx context.Context, req DeleteWorkspaceParams) (CleanupResult, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	var out CleanupResult
	err := c.core.call(ctx, "deleteWorkspace", p, nil, &out)
	return out, err
}

type CreateProjectToolParams struct {
	XEnvaiProjectID Optional[string]
	Body            ProjectToolCreateRequest
}

func (c *Client) CreateProjectTool(ctx context.Context, req CreateProjectToolParams) (ProjectTool, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out ProjectTool
	err := c.call(ctx, "createProjectTool", p, req.Body, &out)
	return out, err
}

// Deprecated: use CreateProjectTool. Tools are scoped to the key project, not the user.
type CreateUserToolParams = CreateProjectToolParams

// Deprecated: use CreateProjectTool. This alias uses project scope.
func (c *Client) CreateUserTool(ctx context.Context, req CreateUserToolParams) (ProjectTool, error) {
	return c.CreateProjectTool(ctx, req)
}

func (c *HumanSessionClient) CreateProjectTool(ctx context.Context, req CreateProjectToolParams) (ProjectTool, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out ProjectTool
	err := c.core.call(ctx, "createProjectTool", p, req.Body, &out)
	return out, err
}

type ListProjectToolsParams struct {
	XEnvaiProjectID Optional[string]
}

func (c *Client) ListProjectTools(ctx context.Context, req ListProjectToolsParams) ([]ProjectTool, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out []ProjectTool
	err := c.call(ctx, "listProjectTools", p, nil, &out)
	return out, err
}

// Deprecated: use ListProjectTools. Tools are scoped to the key project, not the user.
type ListUserToolsParams = ListProjectToolsParams

// Deprecated: use ListProjectTools. This alias uses project scope.
func (c *Client) ListUserTools(ctx context.Context, req ListUserToolsParams) ([]ProjectTool, error) {
	return c.ListProjectTools(ctx, req)
}

func (c *HumanSessionClient) ListProjectTools(ctx context.Context, req ListProjectToolsParams) ([]ProjectTool, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out []ProjectTool
	err := c.core.call(ctx, "listProjectTools", p, nil, &out)
	return out, err
}

type GetProjectToolParams struct {
	Name            string
	XEnvaiProjectID Optional[string]
}

func (c *Client) GetProjectTool(ctx context.Context, req GetProjectToolParams) (ProjectTool, error) {
	p := map[string]any{}
	p["name"] = req.Name
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out ProjectTool
	err := c.call(ctx, "getProjectTool", p, nil, &out)
	return out, err
}

// Deprecated: use GetProjectTool. Tools are scoped to the key project, not the user.
type GetUserToolParams = GetProjectToolParams

// Deprecated: use GetProjectTool. This alias uses project scope.
func (c *Client) GetUserTool(ctx context.Context, req GetUserToolParams) (ProjectTool, error) {
	return c.GetProjectTool(ctx, req)
}

func (c *HumanSessionClient) GetProjectTool(ctx context.Context, req GetProjectToolParams) (ProjectTool, error) {
	p := map[string]any{}
	p["name"] = req.Name
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out ProjectTool
	err := c.core.call(ctx, "getProjectTool", p, nil, &out)
	return out, err
}

type UpdateProjectToolParams struct {
	Name            string
	XEnvaiProjectID Optional[string]
	Body            ProjectToolUpdateRequest
}

func (c *Client) UpdateProjectTool(ctx context.Context, req UpdateProjectToolParams) (ProjectTool, error) {
	p := map[string]any{}
	p["name"] = req.Name
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out ProjectTool
	err := c.call(ctx, "updateProjectTool", p, req.Body, &out)
	return out, err
}

// Deprecated: use UpdateProjectTool. Tools are scoped to the key project, not the user.
type UpdateUserToolParams = UpdateProjectToolParams

// Deprecated: use UpdateProjectTool. This alias uses project scope.
func (c *Client) UpdateUserTool(ctx context.Context, req UpdateUserToolParams) (ProjectTool, error) {
	return c.UpdateProjectTool(ctx, req)
}

func (c *HumanSessionClient) UpdateProjectTool(ctx context.Context, req UpdateProjectToolParams) (ProjectTool, error) {
	p := map[string]any{}
	p["name"] = req.Name
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out ProjectTool
	err := c.core.call(ctx, "updateProjectTool", p, req.Body, &out)
	return out, err
}

type DeleteProjectToolParams struct {
	Name            string
	XEnvaiProjectID Optional[string]
}

func (c *Client) DeleteProjectTool(ctx context.Context, req DeleteProjectToolParams) error {
	p := map[string]any{}
	p["name"] = req.Name
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	return c.call(ctx, "deleteProjectTool", p, nil, nil)
}

// Deprecated: use DeleteProjectTool. Tools are scoped to the key project, not the user.
type DeleteUserToolParams = DeleteProjectToolParams

// Deprecated: use DeleteProjectTool. This alias uses project scope.
func (c *Client) DeleteUserTool(ctx context.Context, req DeleteUserToolParams) error {
	return c.DeleteProjectTool(ctx, req)
}

func (c *HumanSessionClient) DeleteProjectTool(ctx context.Context, req DeleteProjectToolParams) error {
	p := map[string]any{}
	p["name"] = req.Name
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	return c.core.call(ctx, "deleteProjectTool", p, nil, nil)
}

type CreateChatParams struct {
	WorkspaceID string
	Body        ChatCreateRequest
}

func (c *Client) CreateChat(ctx context.Context, req CreateChatParams) (Chat, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	var out Chat
	err := c.call(ctx, "createChat", p, req.Body, &out)
	return out, err
}

func (c *HumanSessionClient) CreateChat(ctx context.Context, req CreateChatParams) (Chat, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	var out Chat
	err := c.core.call(ctx, "createChat", p, req.Body, &out)
	return out, err
}

type ListChatsParams struct {
	WorkspaceID string
}

func (c *Client) ListChats(ctx context.Context, req ListChatsParams) ([]Chat, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	var out []Chat
	err := c.call(ctx, "listChats", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) ListChats(ctx context.Context, req ListChatsParams) ([]Chat, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	var out []Chat
	err := c.core.call(ctx, "listChats", p, nil, &out)
	return out, err
}

type GetChatParams struct {
	WorkspaceID string
	ChatID      string
}

func (c *Client) GetChat(ctx context.Context, req GetChatParams) (Chat, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["chat_id"] = req.ChatID
	var out Chat
	err := c.call(ctx, "getChat", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) GetChat(ctx context.Context, req GetChatParams) (Chat, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["chat_id"] = req.ChatID
	var out Chat
	err := c.core.call(ctx, "getChat", p, nil, &out)
	return out, err
}

type UpdateChatParams struct {
	WorkspaceID string
	ChatID      string
	Body        ChatUpdateRequest
}

func (c *Client) UpdateChat(ctx context.Context, req UpdateChatParams) (Chat, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["chat_id"] = req.ChatID
	var out Chat
	err := c.call(ctx, "updateChat", p, req.Body, &out)
	return out, err
}

func (c *HumanSessionClient) UpdateChat(ctx context.Context, req UpdateChatParams) (Chat, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["chat_id"] = req.ChatID
	var out Chat
	err := c.core.call(ctx, "updateChat", p, req.Body, &out)
	return out, err
}

type DeleteChatParams struct {
	WorkspaceID string
	ChatID      string
}

func (c *Client) DeleteChat(ctx context.Context, req DeleteChatParams) (CleanupResult, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["chat_id"] = req.ChatID
	var out CleanupResult
	err := c.call(ctx, "deleteChat", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) DeleteChat(ctx context.Context, req DeleteChatParams) (CleanupResult, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["chat_id"] = req.ChatID
	var out CleanupResult
	err := c.core.call(ctx, "deleteChat", p, nil, &out)
	return out, err
}

type ListCompletionsParams struct {
	WorkspaceID       string
	ChatID            string
	Status            Optional[string]
	ModelOrchestrator Optional[string]
	StartedAtFrom     Optional[string]
	StartedAtTo       Optional[string]
	Page              Optional[int64]
	PerPage           Optional[int64]
}

func (c *Client) ListCompletions(ctx context.Context, req ListCompletionsParams) (CompletionCollection, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["chat_id"] = req.ChatID
	if req.Status.Set {
		p["status"] = req.Status.Value
	}
	if req.ModelOrchestrator.Set {
		p["model_orchestrator"] = req.ModelOrchestrator.Value
	}
	if req.StartedAtFrom.Set {
		p["started_at[from]"] = req.StartedAtFrom.Value
	}
	if req.StartedAtTo.Set {
		p["started_at[to]"] = req.StartedAtTo.Value
	}
	if req.Page.Set {
		p["page"] = req.Page.Value
	}
	if req.PerPage.Set {
		p["per_page"] = req.PerPage.Value
	}
	var out CompletionCollection
	err := c.call(ctx, "listCompletions", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) ListCompletions(ctx context.Context, req ListCompletionsParams) (CompletionCollection, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["chat_id"] = req.ChatID
	if req.Status.Set {
		p["status"] = req.Status.Value
	}
	if req.ModelOrchestrator.Set {
		p["model_orchestrator"] = req.ModelOrchestrator.Value
	}
	if req.StartedAtFrom.Set {
		p["started_at[from]"] = req.StartedAtFrom.Value
	}
	if req.StartedAtTo.Set {
		p["started_at[to]"] = req.StartedAtTo.Value
	}
	if req.Page.Set {
		p["page"] = req.Page.Value
	}
	if req.PerPage.Set {
		p["per_page"] = req.PerPage.Value
	}
	var out CompletionCollection
	err := c.core.call(ctx, "listCompletions", p, nil, &out)
	return out, err
}

type GetCompletionParams struct {
	WorkspaceID  string
	ChatID       string
	CompletionID string
}

func (c *Client) GetCompletion(ctx context.Context, req GetCompletionParams) (Completion, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["chat_id"] = req.ChatID
	p["completion_id"] = req.CompletionID
	var out Completion
	err := c.call(ctx, "getCompletion", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) GetCompletion(ctx context.Context, req GetCompletionParams) (Completion, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["chat_id"] = req.ChatID
	p["completion_id"] = req.CompletionID
	var out Completion
	err := c.core.call(ctx, "getCompletion", p, nil, &out)
	return out, err
}

type ListChatCronsParams struct {
	WorkspaceID     string
	XEnvaiProjectID Optional[string]
	OriginChatID    Optional[string]
	Status          Optional[string]
}

func (c *Client) ListChatCrons(ctx context.Context, req ListChatCronsParams) ([]ChatCron, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	if req.OriginChatID.Set {
		p["origin_chat_id"] = req.OriginChatID.Value
	}
	if req.Status.Set {
		p["status"] = req.Status.Value
	}
	var out []ChatCron
	err := c.call(ctx, "listChatCrons", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) ListChatCrons(ctx context.Context, req ListChatCronsParams) ([]ChatCron, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	if req.OriginChatID.Set {
		p["origin_chat_id"] = req.OriginChatID.Value
	}
	if req.Status.Set {
		p["status"] = req.Status.Value
	}
	var out []ChatCron
	err := c.core.call(ctx, "listChatCrons", p, nil, &out)
	return out, err
}

type GetChatCronParams struct {
	WorkspaceID     string
	XEnvaiProjectID Optional[string]
	CronID          string
}

func (c *Client) GetChatCron(ctx context.Context, req GetChatCronParams) (ChatCron, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	p["cron_id"] = req.CronID
	var out ChatCron
	err := c.call(ctx, "getChatCron", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) GetChatCron(ctx context.Context, req GetChatCronParams) (ChatCron, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	p["cron_id"] = req.CronID
	var out ChatCron
	err := c.core.call(ctx, "getChatCron", p, nil, &out)
	return out, err
}

type UpdateChatCronParams struct {
	WorkspaceID     string
	XEnvaiProjectID Optional[string]
	CronID          string
	Body            ChatCronUpdateRequest
}

func (c *Client) UpdateChatCron(ctx context.Context, req UpdateChatCronParams) (ChatCron, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	p["cron_id"] = req.CronID
	var out ChatCron
	err := c.call(ctx, "updateChatCron", p, req.Body, &out)
	return out, err
}

func (c *HumanSessionClient) UpdateChatCron(ctx context.Context, req UpdateChatCronParams) (ChatCron, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	p["cron_id"] = req.CronID
	var out ChatCron
	err := c.core.call(ctx, "updateChatCron", p, req.Body, &out)
	return out, err
}

type DeleteChatCronParams struct {
	WorkspaceID     string
	XEnvaiProjectID Optional[string]
	CronID          string
}

func (c *Client) DeleteChatCron(ctx context.Context, req DeleteChatCronParams) error {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	p["cron_id"] = req.CronID
	return c.call(ctx, "deleteChatCron", p, nil, nil)
}

func (c *HumanSessionClient) DeleteChatCron(ctx context.Context, req DeleteChatCronParams) error {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	p["cron_id"] = req.CronID
	return c.core.call(ctx, "deleteChatCron", p, nil, nil)
}

type IndexWorkspaceFilesParams struct {
	WorkspaceID string
	Path        string
}

func (c *Client) IndexWorkspaceFiles(ctx context.Context, req IndexWorkspaceFilesParams) (WorkspaceFile, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["path"] = req.Path
	var out WorkspaceFile
	err := c.call(ctx, "indexWorkspaceFiles", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) IndexWorkspaceFiles(ctx context.Context, req IndexWorkspaceFilesParams) (WorkspaceFile, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["path"] = req.Path
	var out WorkspaceFile
	err := c.core.call(ctx, "indexWorkspaceFiles", p, nil, &out)
	return out, err
}

type CreateWorkspaceFileParams struct {
	WorkspaceID string
	Body        WorkspaceFileRequest
}

func (c *Client) CreateWorkspaceFile(ctx context.Context, req CreateWorkspaceFileParams) (WorkspaceFile, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	var out WorkspaceFile
	err := c.call(ctx, "createWorkspaceFile", p, req.Body, &out)
	return out, err
}

func (c *HumanSessionClient) CreateWorkspaceFile(ctx context.Context, req CreateWorkspaceFileParams) (WorkspaceFile, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	var out WorkspaceFile
	err := c.core.call(ctx, "createWorkspaceFile", p, req.Body, &out)
	return out, err
}

type UpdateWorkspaceFileParams struct {
	WorkspaceID string
	Body        WorkspaceFileRequest
}

func (c *Client) UpdateWorkspaceFile(ctx context.Context, req UpdateWorkspaceFileParams) (WorkspaceFile, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	var out WorkspaceFile
	err := c.call(ctx, "updateWorkspaceFile", p, req.Body, &out)
	return out, err
}

func (c *HumanSessionClient) UpdateWorkspaceFile(ctx context.Context, req UpdateWorkspaceFileParams) (WorkspaceFile, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	var out WorkspaceFile
	err := c.core.call(ctx, "updateWorkspaceFile", p, req.Body, &out)
	return out, err
}

type DeleteWorkspaceFileParams struct {
	WorkspaceID string
	Path        string
	Recursive   Optional[bool]
}

func (c *Client) DeleteWorkspaceFile(ctx context.Context, req DeleteWorkspaceFileParams) error {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["path"] = req.Path
	if req.Recursive.Set {
		p["recursive"] = req.Recursive.Value
	}
	return c.call(ctx, "deleteWorkspaceFile", p, nil, nil)
}

func (c *HumanSessionClient) DeleteWorkspaceFile(ctx context.Context, req DeleteWorkspaceFileParams) error {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["path"] = req.Path
	if req.Recursive.Set {
		p["recursive"] = req.Recursive.Value
	}
	return c.core.call(ctx, "deleteWorkspaceFile", p, nil, nil)
}

type DownloadWorkspaceFileParams struct {
	WorkspaceID string
	Path        string
}

func (c *Client) DownloadWorkspaceFile(ctx context.Context, req DownloadWorkspaceFileParams) (*Download, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["path"] = req.Path
	return c.download(ctx, "downloadWorkspaceFile", p, nil)
}

func (c *HumanSessionClient) DownloadWorkspaceFile(ctx context.Context, req DownloadWorkspaceFileParams) (*Download, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["path"] = req.Path
	return c.core.download(ctx, "downloadWorkspaceFile", p, nil)
}

type ConvertWorkspaceFileToPDFParams struct {
	WorkspaceID string
	Body        ConvertToPDFRequest
}

func (c *Client) ConvertWorkspaceFileToPDF(ctx context.Context, req ConvertWorkspaceFileToPDFParams) (*Download, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	return c.download(ctx, "convertWorkspaceFileToPdf", p, req.Body)
}

func (c *HumanSessionClient) ConvertWorkspaceFileToPDF(ctx context.Context, req ConvertWorkspaceFileToPDFParams) (*Download, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	return c.core.download(ctx, "convertWorkspaceFileToPdf", p, req.Body)
}

type CreateAgentParams struct {
	XEnvaiProjectID Optional[string]
	Body            AgentCreateRequest
}

func (c *Client) CreateAgent(ctx context.Context, req CreateAgentParams) (Agent, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out Agent
	err := c.call(ctx, "createAgent", p, req.Body, &out)
	return out, err
}

func (c *HumanSessionClient) CreateAgent(ctx context.Context, req CreateAgentParams) (Agent, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out Agent
	err := c.core.call(ctx, "createAgent", p, req.Body, &out)
	return out, err
}

type ListAgentsParams struct {
	XEnvaiProjectID Optional[string]
}

func (c *Client) ListAgents(ctx context.Context, req ListAgentsParams) ([]Agent, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out []Agent
	err := c.call(ctx, "listAgents", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) ListAgents(ctx context.Context, req ListAgentsParams) ([]Agent, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out []Agent
	err := c.core.call(ctx, "listAgents", p, nil, &out)
	return out, err
}

type GetAgentParams struct {
	AgentID string
}

func (c *Client) GetAgent(ctx context.Context, req GetAgentParams) (Agent, error) {
	p := map[string]any{}
	p["agent_id"] = req.AgentID
	var out Agent
	err := c.call(ctx, "getAgent", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) GetAgent(ctx context.Context, req GetAgentParams) (Agent, error) {
	p := map[string]any{}
	p["agent_id"] = req.AgentID
	var out Agent
	err := c.core.call(ctx, "getAgent", p, nil, &out)
	return out, err
}

type UpdateAgentParams struct {
	AgentID string
	Body    AgentUpdateRequest
}

func (c *Client) UpdateAgent(ctx context.Context, req UpdateAgentParams) (Agent, error) {
	p := map[string]any{}
	p["agent_id"] = req.AgentID
	var out Agent
	err := c.call(ctx, "updateAgent", p, req.Body, &out)
	return out, err
}

func (c *HumanSessionClient) UpdateAgent(ctx context.Context, req UpdateAgentParams) (Agent, error) {
	p := map[string]any{}
	p["agent_id"] = req.AgentID
	var out Agent
	err := c.core.call(ctx, "updateAgent", p, req.Body, &out)
	return out, err
}

type DeleteAgentParams struct {
	AgentID string
}

func (c *Client) DeleteAgent(ctx context.Context, req DeleteAgentParams) error {
	p := map[string]any{}
	p["agent_id"] = req.AgentID
	return c.call(ctx, "deleteAgent", p, nil, nil)
}

func (c *HumanSessionClient) DeleteAgent(ctx context.Context, req DeleteAgentParams) error {
	p := map[string]any{}
	p["agent_id"] = req.AgentID
	return c.core.call(ctx, "deleteAgent", p, nil, nil)
}

type CreateTeamParams struct {
	XEnvaiProjectID Optional[string]
	Body            TeamCreateRequest
}

func (c *Client) CreateTeam(ctx context.Context, req CreateTeamParams) (Team, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out Team
	err := c.call(ctx, "createTeam", p, req.Body, &out)
	return out, err
}

func (c *HumanSessionClient) CreateTeam(ctx context.Context, req CreateTeamParams) (Team, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out Team
	err := c.core.call(ctx, "createTeam", p, req.Body, &out)
	return out, err
}

type ListTeamsParams struct {
	XEnvaiProjectID Optional[string]
}

func (c *Client) ListTeams(ctx context.Context, req ListTeamsParams) ([]Team, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out []Team
	err := c.call(ctx, "listTeams", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) ListTeams(ctx context.Context, req ListTeamsParams) ([]Team, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out []Team
	err := c.core.call(ctx, "listTeams", p, nil, &out)
	return out, err
}

type GetTeamParams struct {
	TeamID string
}

func (c *Client) GetTeam(ctx context.Context, req GetTeamParams) (Team, error) {
	p := map[string]any{}
	p["team_id"] = req.TeamID
	var out Team
	err := c.call(ctx, "getTeam", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) GetTeam(ctx context.Context, req GetTeamParams) (Team, error) {
	p := map[string]any{}
	p["team_id"] = req.TeamID
	var out Team
	err := c.core.call(ctx, "getTeam", p, nil, &out)
	return out, err
}

type UpdateTeamParams struct {
	TeamID string
	Body   TeamUpdateRequest
}

func (c *Client) UpdateTeam(ctx context.Context, req UpdateTeamParams) (Team, error) {
	p := map[string]any{}
	p["team_id"] = req.TeamID
	var out Team
	err := c.call(ctx, "updateTeam", p, req.Body, &out)
	return out, err
}

func (c *HumanSessionClient) UpdateTeam(ctx context.Context, req UpdateTeamParams) (Team, error) {
	p := map[string]any{}
	p["team_id"] = req.TeamID
	var out Team
	err := c.core.call(ctx, "updateTeam", p, req.Body, &out)
	return out, err
}

type DeleteTeamParams struct {
	TeamID string
}

func (c *Client) DeleteTeam(ctx context.Context, req DeleteTeamParams) error {
	p := map[string]any{}
	p["team_id"] = req.TeamID
	return c.call(ctx, "deleteTeam", p, nil, nil)
}

func (c *HumanSessionClient) DeleteTeam(ctx context.Context, req DeleteTeamParams) error {
	p := map[string]any{}
	p["team_id"] = req.TeamID
	return c.core.call(ctx, "deleteTeam", p, nil, nil)
}

type ListModelsParams struct {
	XEnvaiProjectID Optional[string]
}

func (c *Client) ListModels(ctx context.Context, req ListModelsParams) (ModelList, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out ModelList
	err := c.call(ctx, "listModels", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) ListModels(ctx context.Context, req ListModelsParams) (ModelList, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out ModelList
	err := c.core.call(ctx, "listModels", p, nil, &out)
	return out, err
}

type CreateAPIKeyParams struct {
	XEnvaiProjectID Optional[string]
	Body            APIKeyCreate
}

func (c *Client) CreateAPIKey(ctx context.Context, req CreateAPIKeyParams) (json.RawMessage, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out json.RawMessage
	err := c.call(ctx, "createApiKey", p, req.Body, &out)
	return out, err
}

func (c *HumanSessionClient) CreateAPIKey(ctx context.Context, req CreateAPIKeyParams) (json.RawMessage, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out json.RawMessage
	err := c.core.call(ctx, "createApiKey", p, req.Body, &out)
	return out, err
}

type ListAPIKeysParams struct {
	XEnvaiProjectID Optional[string]
}

func (c *Client) ListAPIKeys(ctx context.Context, req ListAPIKeysParams) ([]APIKey, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out []APIKey
	err := c.call(ctx, "listApiKeys", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) ListAPIKeys(ctx context.Context, req ListAPIKeysParams) ([]APIKey, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out []APIKey
	err := c.core.call(ctx, "listApiKeys", p, nil, &out)
	return out, err
}

type DeleteAPIKeyParams struct {
	KeyID           string
	XEnvaiProjectID Optional[string]
}

func (c *Client) DeleteAPIKey(ctx context.Context, req DeleteAPIKeyParams) error {
	p := map[string]any{}
	p["key_id"] = req.KeyID
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	return c.call(ctx, "deleteApiKey", p, nil, nil)
}

func (c *HumanSessionClient) DeleteAPIKey(ctx context.Context, req DeleteAPIKeyParams) error {
	p := map[string]any{}
	p["key_id"] = req.KeyID
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	return c.core.call(ctx, "deleteApiKey", p, nil, nil)
}

type TestGenerateImageParams struct {
	Body []MultipartPart
}

func (c *Client) TestGenerateImage(ctx context.Context, req TestGenerateImageParams) (TestGenerateImageResult, error) {
	p := map[string]any{}

	var out TestGenerateImageResult
	err := c.call(ctx, "testGenerateImage", p, req.Body, &out)
	return out, err
}

func (c *PublicCallbackClient) TestGenerateImage(ctx context.Context, req TestGenerateImageParams) (TestGenerateImageResult, error) {
	p := map[string]any{}

	var out TestGenerateImageResult
	err := c.core.call(ctx, "testGenerateImage", p, req.Body, &out)
	return out, err
}

type ListImageGenerationsParams struct {
	XEnvaiProjectID Optional[string]
	Status          Optional[string]
	Model           Optional[string]
	CreatedAfter    Optional[string]
	CreatedBefore   Optional[string]
	Cursor          Optional[string]
	PerPage         Optional[int64]
}

func (c *HumanSessionClient) ListImageGenerations(ctx context.Context, req ListImageGenerationsParams) (ImageGenerationSummaryListResource, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	if req.Status.Set {
		p["status"] = req.Status.Value
	}
	if req.Model.Set {
		p["model"] = req.Model.Value
	}
	if req.CreatedAfter.Set {
		p["created_after"] = req.CreatedAfter.Value
	}
	if req.CreatedBefore.Set {
		p["created_before"] = req.CreatedBefore.Value
	}
	if req.Cursor.Set {
		p["cursor"] = req.Cursor.Value
	}
	if req.PerPage.Set {
		p["per_page"] = req.PerPage.Value
	}
	var out ImageGenerationSummaryListResource
	err := c.core.call(ctx, "listImageGenerations", p, nil, &out)
	return out, err
}

type CreateImageGenerationParams struct {
	IdempotencyKey Optional[string]
	Body           ImageGenerationRequest
}

func (c *Client) CreateImageGeneration(ctx context.Context, req CreateImageGenerationParams) (ImageGenerationAcceptedRecord, error) {
	p := map[string]any{}
	if req.IdempotencyKey.Set {
		p["Idempotency-Key"] = req.IdempotencyKey.Value
	}
	var out ImageGenerationAcceptedRecord
	err := c.call(ctx, "createImageGeneration", p, req.Body, &out)
	return out, err
}

func (c *HumanSessionClient) CreateImageGeneration(ctx context.Context, req CreateImageGenerationParams) (ImageGenerationAcceptedRecord, error) {
	p := map[string]any{}
	if req.IdempotencyKey.Set {
		p["Idempotency-Key"] = req.IdempotencyKey.Value
	}
	var out ImageGenerationAcceptedRecord
	err := c.core.call(ctx, "createImageGeneration", p, req.Body, &out)
	return out, err
}

type GetImageGenerationParams struct {
	Record            string
	XEnvaiProjectID   Optional[string]
	RequireEncryption Optional[string]
}

func (c *Client) GetImageGeneration(ctx context.Context, req GetImageGenerationParams) (ImageGenerationStatusRecord, error) {
	p := map[string]any{}
	p["record"] = req.Record
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	if req.RequireEncryption.Set {
		p["require_encryption"] = req.RequireEncryption.Value
	}
	var out ImageGenerationStatusRecord
	err := c.call(ctx, "getImageGeneration", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) GetImageGeneration(ctx context.Context, req GetImageGenerationParams) (ImageGenerationStatusRecord, error) {
	p := map[string]any{}
	p["record"] = req.Record
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	if req.RequireEncryption.Set {
		p["require_encryption"] = req.RequireEncryption.Value
	}
	var out ImageGenerationStatusRecord
	err := c.core.call(ctx, "getImageGeneration", p, nil, &out)
	return out, err
}

type GetImageGenerationHistoryParams struct {
	Record          string
	XEnvaiProjectID Optional[string]
}

func (c *HumanSessionClient) GetImageGenerationHistory(ctx context.Context, req GetImageGenerationHistoryParams) (ImageGenerationSummaryRecord, error) {
	p := map[string]any{}
	p["record"] = req.Record
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out ImageGenerationSummaryRecord
	err := c.core.call(ctx, "getImageGenerationHistory", p, nil, &out)
	return out, err
}

type UploadImageParams struct {
	XEnvaiProjectID Optional[string]
	Body            []MultipartPart
}

func (c *Client) UploadImage(ctx context.Context, req UploadImageParams) (ImageUploadRecord, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out ImageUploadRecord
	err := c.call(ctx, "uploadImage", p, req.Body, &out)
	return out, err
}

func (c *HumanSessionClient) UploadImage(ctx context.Context, req UploadImageParams) (ImageUploadRecord, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out ImageUploadRecord
	err := c.core.call(ctx, "uploadImage", p, req.Body, &out)
	return out, err
}

type ListImageModelsParams struct {
	XEnvaiProjectID Optional[string]
}

func (c *Client) ListImageModels(ctx context.Context, req ListImageModelsParams) ([]ModelCatalogEntry, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out []ModelCatalogEntry
	err := c.call(ctx, "listImageModels", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) ListImageModels(ctx context.Context, req ListImageModelsParams) ([]ModelCatalogEntry, error) {
	p := map[string]any{}
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	var out []ModelCatalogEntry
	err := c.core.call(ctx, "listImageModels", p, nil, &out)
	return out, err
}

type DownloadArtifactParams struct {
	Generation string
	Artifact   string
	Expires    Optional[int64]
	Signature  string
}

func (c *Client) DownloadArtifact(ctx context.Context, req DownloadArtifactParams) (*Download, error) {
	p := map[string]any{}
	p["generation"] = req.Generation
	p["artifact"] = req.Artifact
	if req.Expires.Set {
		p["expires"] = req.Expires.Value
	}
	p["signature"] = req.Signature
	return c.download(ctx, "downloadArtifact", p, nil)
}

func (c *PublicCallbackClient) DownloadArtifact(ctx context.Context, req DownloadArtifactParams) (*Download, error) {
	p := map[string]any{}
	p["generation"] = req.Generation
	p["artifact"] = req.Artifact
	if req.Expires.Set {
		p["expires"] = req.Expires.Value
	}
	p["signature"] = req.Signature
	return c.core.download(ctx, "downloadArtifact", p, nil)
}

type HandleProviderWebhookParams struct {
	Provider             string
	CallbackToken        Optional[string]
	WebhookID            Optional[string]
	WebhookTimestamp     Optional[string]
	WebhookSignature     Optional[string]
	XFalWebhookRequestID Optional[string]
	XFalWebhookUserID    Optional[string]
	XFalWebhookTimestamp Optional[string]
	XFalWebhookSignature Optional[string]
	XBFLSignature        Optional[string]
	Body                 ProviderWebhookPayload
}

func (c *Client) HandleProviderWebhook(ctx context.Context, req HandleProviderWebhookParams) (WebhookOk, error) {
	p := map[string]any{}
	p["provider"] = req.Provider
	if req.CallbackToken.Set {
		p["callback_token"] = req.CallbackToken.Value
	}
	if req.WebhookID.Set {
		p["webhook-id"] = req.WebhookID.Value
	}
	if req.WebhookTimestamp.Set {
		p["webhook-timestamp"] = req.WebhookTimestamp.Value
	}
	if req.WebhookSignature.Set {
		p["webhook-signature"] = req.WebhookSignature.Value
	}
	if req.XFalWebhookRequestID.Set {
		p["X-Fal-Webhook-Request-Id"] = req.XFalWebhookRequestID.Value
	}
	if req.XFalWebhookUserID.Set {
		p["X-Fal-Webhook-User-Id"] = req.XFalWebhookUserID.Value
	}
	if req.XFalWebhookTimestamp.Set {
		p["X-Fal-Webhook-Timestamp"] = req.XFalWebhookTimestamp.Value
	}
	if req.XFalWebhookSignature.Set {
		p["X-Fal-Webhook-Signature"] = req.XFalWebhookSignature.Value
	}
	if req.XBFLSignature.Set {
		p["X-BFL-Signature"] = req.XBFLSignature.Value
	}
	var out WebhookOk
	err := c.call(ctx, "handleProviderWebhook", p, req.Body, &out)
	return out, err
}

type HandleProviderWebhookRawParams struct {
	Provider             string
	CallbackToken        Optional[string]
	WebhookID            Optional[string]
	WebhookTimestamp     Optional[string]
	WebhookSignature     Optional[string]
	XFalWebhookRequestID Optional[string]
	XFalWebhookUserID    Optional[string]
	XFalWebhookTimestamp Optional[string]
	XFalWebhookSignature Optional[string]
	XBFLSignature        Optional[string]
	Body                 []byte
}

func (c *PublicCallbackClient) HandleProviderWebhook(ctx context.Context, req HandleProviderWebhookRawParams) (WebhookOk, error) {
	p := map[string]any{}
	p["provider"] = req.Provider
	if req.CallbackToken.Set {
		p["callback_token"] = req.CallbackToken.Value
	}
	if req.WebhookID.Set {
		p["webhook-id"] = req.WebhookID.Value
	}
	if req.WebhookTimestamp.Set {
		p["webhook-timestamp"] = req.WebhookTimestamp.Value
	}
	if req.WebhookSignature.Set {
		p["webhook-signature"] = req.WebhookSignature.Value
	}
	if req.XFalWebhookRequestID.Set {
		p["X-Fal-Webhook-Request-Id"] = req.XFalWebhookRequestID.Value
	}
	if req.XFalWebhookUserID.Set {
		p["X-Fal-Webhook-User-Id"] = req.XFalWebhookUserID.Value
	}
	if req.XFalWebhookTimestamp.Set {
		p["X-Fal-Webhook-Timestamp"] = req.XFalWebhookTimestamp.Value
	}
	if req.XFalWebhookSignature.Set {
		p["X-Fal-Webhook-Signature"] = req.XFalWebhookSignature.Value
	}
	if req.XBFLSignature.Set {
		p["X-BFL-Signature"] = req.XBFLSignature.Value
	}
	var out WebhookOk
	err := c.core.call(ctx, "handleProviderWebhook", p, req.Body, &out)
	return out, err
}

type UploadChatAttachmentParams struct {
	WorkspaceID    string
	ChatID         string
	IdempotencyKey string
	Body           []MultipartPart
}

func (c *Client) UploadChatAttachment(ctx context.Context, req UploadChatAttachmentParams) (ChatAttachment, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["chat_id"] = req.ChatID
	p["Idempotency-Key"] = req.IdempotencyKey
	var out ChatAttachment
	err := c.call(ctx, "uploadChatAttachment", p, req.Body, &out)
	return out, err
}

type ListChatAttachmentsParams struct {
	WorkspaceID string
	ChatID      string
}

func (c *Client) ListChatAttachments(ctx context.Context, req ListChatAttachmentsParams) (ListChatAttachmentsResult, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["chat_id"] = req.ChatID
	var out ListChatAttachmentsResult
	err := c.call(ctx, "listChatAttachments", p, nil, &out)
	return out, err
}

type GetChatAttachmentParams struct {
	WorkspaceID  string
	ChatID       string
	AttachmentID string
}

func (c *Client) GetChatAttachment(ctx context.Context, req GetChatAttachmentParams) (ChatAttachment, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["chat_id"] = req.ChatID
	p["attachment_id"] = req.AttachmentID
	var out ChatAttachment
	err := c.call(ctx, "getChatAttachment", p, nil, &out)
	return out, err
}

type DeleteChatAttachmentParams struct {
	WorkspaceID  string
	ChatID       string
	AttachmentID string
}

func (c *Client) DeleteChatAttachment(ctx context.Context, req DeleteChatAttachmentParams) (ChatAttachment, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["chat_id"] = req.ChatID
	p["attachment_id"] = req.AttachmentID
	var out ChatAttachment
	err := c.call(ctx, "deleteChatAttachment", p, nil, &out)
	return out, err
}

type RetryChatAttachmentParams struct {
	WorkspaceID    string
	ChatID         string
	AttachmentID   string
	IdempotencyKey string
}

func (c *Client) RetryChatAttachment(ctx context.Context, req RetryChatAttachmentParams) (ChatAttachment, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["chat_id"] = req.ChatID
	p["attachment_id"] = req.AttachmentID
	p["Idempotency-Key"] = req.IdempotencyKey
	var out ChatAttachment
	err := c.call(ctx, "retryChatAttachment", p, nil, &out)
	return out, err
}

type DownloadChatAttachmentParams struct {
	WorkspaceID  string
	ChatID       string
	AttachmentID string
	Kind         string
}

func (c *Client) DownloadChatAttachment(ctx context.Context, req DownloadChatAttachmentParams) (*Download, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["chat_id"] = req.ChatID
	p["attachment_id"] = req.AttachmentID
	p["kind"] = req.Kind
	return c.download(ctx, "downloadChatAttachment", p, nil)
}

type UploadWikiSourceParams struct {
	WorkspaceID    string
	IdempotencyKey string
	Body           []MultipartPart
}

func (c *Client) UploadWikiSource(ctx context.Context, req UploadWikiSourceParams) (WikiSource, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["Idempotency-Key"] = req.IdempotencyKey
	var out WikiSource
	err := c.call(ctx, "uploadWikiSource", p, req.Body, &out)
	return out, err
}

type GetWikiSourceParams struct {
	WorkspaceID string
	FileID      string
}

func (c *Client) GetWikiSource(ctx context.Context, req GetWikiSourceParams) (WikiSource, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["file_id"] = req.FileID
	var out WikiSource
	err := c.call(ctx, "getWikiSource", p, nil, &out)
	return out, err
}

type DownloadWikiSourceParams struct {
	WorkspaceID string
	FileID      string
}

func (c *Client) DownloadWikiSource(ctx context.Context, req DownloadWikiSourceParams) (*Download, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["file_id"] = req.FileID
	return c.download(ctx, "downloadWikiSource", p, nil)
}

type WithdrawWikiSourceParams struct {
	WorkspaceID string
	Body        WithdrawWikiSourceBody
}

func (c *Client) WithdrawWikiSource(ctx context.Context, req WithdrawWikiSourceParams) (WikiSource, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	var out WikiSource
	err := c.call(ctx, "withdrawWikiSource", p, req.Body, &out)
	return out, err
}

type CreateWikiInboxRunParams struct {
	WorkspaceID    string
	IdempotencyKey string
	Body           CreateWikiInboxRunBody
}

func (c *Client) CreateWikiInboxRun(ctx context.Context, req CreateWikiInboxRunParams) (WikiOperation, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["Idempotency-Key"] = req.IdempotencyKey
	var out WikiOperation
	err := c.call(ctx, "createWikiInboxRun", p, req.Body, &out)
	return out, err
}

type CreateWikiOutboxRunParams struct {
	WorkspaceID    string
	IdempotencyKey string
	Body           CreateWikiOutboxRunBody
}

func (c *Client) CreateWikiOutboxRun(ctx context.Context, req CreateWikiOutboxRunParams) (WikiOperation, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["Idempotency-Key"] = req.IdempotencyKey
	var out WikiOperation
	err := c.call(ctx, "createWikiOutboxRun", p, req.Body, &out)
	return out, err
}

type CreateWikiSyncRunParams struct {
	WorkspaceID    string
	IdempotencyKey string
	Body           CreateWikiSyncRunBody
}

func (c *Client) CreateWikiSyncRun(ctx context.Context, req CreateWikiSyncRunParams) (WikiOperation, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["Idempotency-Key"] = req.IdempotencyKey
	var out WikiOperation
	err := c.call(ctx, "createWikiSyncRun", p, req.Body, &out)
	return out, err
}

type GetWikiOperationParams struct {
	WorkspaceID string
	OperationID string
}

func (c *Client) GetWikiOperation(ctx context.Context, req GetWikiOperationParams) (WikiOperation, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["operation_id"] = req.OperationID
	var out WikiOperation
	err := c.call(ctx, "getWikiOperation", p, nil, &out)
	return out, err
}

type ListWikiCategoriesParams struct {
	WorkspaceID string
}

func (c *Client) ListWikiCategories(ctx context.Context, req ListWikiCategoriesParams) (Categories, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	var out Categories
	err := c.call(ctx, "listWikiCategories", p, nil, &out)
	return out, err
}

type GetWikiCategoryIndexParams struct {
	WorkspaceID     string
	CategoryID      string
	From            Optional[int64]
	To              Optional[int64]
	All             Optional[bool]
	Type            Optional[string]
	CatalogRevision Optional[int64]
}

func (c *Client) GetWikiCategoryIndex(ctx context.Context, req GetWikiCategoryIndexParams) (CategoryIndex, error) {
	p := map[string]any{}
	p["workspace_id"] = req.WorkspaceID
	p["category_id"] = req.CategoryID
	if req.From.Set {
		p["from"] = req.From.Value
	}
	if req.To.Set {
		p["to"] = req.To.Value
	}
	if req.All.Set {
		p["all"] = req.All.Value
	}
	if req.Type.Set {
		p["type"] = req.Type.Value
	}
	if req.CatalogRevision.Set {
		p["catalog_revision"] = req.CatalogRevision.Value
	}
	var out CategoryIndex
	err := c.call(ctx, "getWikiCategoryIndex", p, nil, &out)
	return out, err
}

type GetWikiWebhookJWKSParams struct {
}

func (c *Client) GetWikiWebhookJWKS(ctx context.Context, req GetWikiWebhookJWKSParams) (JWKSDocument, error) {
	p := map[string]any{}

	var out JWKSDocument
	err := c.call(ctx, "getWikiWebhookJwks", p, nil, &out)
	return out, err
}

func (c *PublicCallbackClient) GetWikiWebhookJWKS(ctx context.Context, req GetWikiWebhookJWKSParams) (JWKSDocument, error) {
	p := map[string]any{}

	var out JWKSDocument
	err := c.core.call(ctx, "getWikiWebhookJwks", p, nil, &out)
	return out, err
}

type StreamChatEventsLegacyParams struct {
	ChatID string
	After  Optional[int64]
}

func (c *Client) StreamChatEventsLegacy(ctx context.Context, req StreamChatEventsLegacyParams) (*EventStream, error) {
	return c.LegacyEvents(ctx, req.ChatID, StreamOptions{After: req.After.Value})
}

type GetCapabilitiesLegacyParams struct {
}

func (c *Client) GetCapabilitiesLegacy(ctx context.Context, req GetCapabilitiesLegacyParams) (CapabilitiesLegacy, error) {
	p := map[string]any{}

	var out CapabilitiesLegacy
	err := c.call(ctx, "getCapabilitiesLegacy", p, nil, &out)
	return out, err
}

type GetAuthCsrfParams struct {
}

func (c *HumanSessionClient) GetAuthCsrf(ctx context.Context, req GetAuthCsrfParams) (GetAuthCsrfResult, error) {
	p := map[string]any{}

	var out GetAuthCsrfResult
	err := c.core.call(ctx, "getAuthCsrf", p, nil, &out)
	return out, err
}

type RegisterUserParams struct {
	Body RegisterRequest
}

func (c *HumanSessionClient) RegisterUser(ctx context.Context, req RegisterUserParams) (AuthUser, error) {
	p := map[string]any{}

	var out AuthUser
	err := c.core.call(ctx, "registerUser", p, req.Body, &out)
	return out, err
}

type RegisterFromInvitationParams struct {
	Body RegisterFromInvitationRequest
}

func (c *HumanSessionClient) RegisterFromInvitation(ctx context.Context, req RegisterFromInvitationParams) (AuthUser, error) {
	p := map[string]any{}

	var out AuthUser
	err := c.core.call(ctx, "registerFromInvitation", p, req.Body, &out)
	return out, err
}

type LoginParams struct {
	Body LoginRequest
}

func (c *HumanSessionClient) Login(ctx context.Context, req LoginParams) (AuthUser, error) {
	p := map[string]any{}

	var out AuthUser
	err := c.core.call(ctx, "login", p, req.Body, &out)
	return out, err
}

type ForgotPasswordParams struct {
	Body ForgotPasswordRequest
}

func (c *HumanSessionClient) ForgotPassword(ctx context.Context, req ForgotPasswordParams) (ForgotPasswordResult, error) {
	p := map[string]any{}

	var out ForgotPasswordResult
	err := c.core.call(ctx, "forgotPassword", p, req.Body, &out)
	return out, err
}

type ResetPasswordParams struct {
	Body ResetPasswordRequest
}

func (c *HumanSessionClient) ResetPassword(ctx context.Context, req ResetPasswordParams) (ResetPasswordResult, error) {
	p := map[string]any{}

	var out ResetPasswordResult
	err := c.core.call(ctx, "resetPassword", p, req.Body, &out)
	return out, err
}

type LogoutParams struct {
}

func (c *HumanSessionClient) Logout(ctx context.Context, req LogoutParams) error {
	p := map[string]any{}

	return c.core.call(ctx, "logout", p, nil, nil)
}

type GetAuthenticatedUserParams struct {
}

func (c *HumanSessionClient) GetAuthenticatedUser(ctx context.Context, req GetAuthenticatedUserParams) (AuthUser, error) {
	p := map[string]any{}

	var out AuthUser
	err := c.core.call(ctx, "getAuthenticatedUser", p, nil, &out)
	return out, err
}

type SendEmailVerificationParams struct {
}

func (c *HumanSessionClient) SendEmailVerification(ctx context.Context, req SendEmailVerificationParams) (SendEmailVerificationResult, error) {
	p := map[string]any{}

	var out SendEmailVerificationResult
	err := c.core.call(ctx, "sendEmailVerification", p, nil, &out)
	return out, err
}

type VerifyEmailParams struct {
	ID        string
	Hash      string
	Expires   int64
	Signature string
}

func (c *HumanSessionClient) VerifyEmail(ctx context.Context, req VerifyEmailParams) (VerifyEmailResult, error) {
	p := map[string]any{}
	p["id"] = req.ID
	p["hash"] = req.Hash
	p["expires"] = req.Expires
	p["signature"] = req.Signature
	var out VerifyEmailResult
	err := c.core.call(ctx, "verifyEmail", p, nil, &out)
	return out, err
}

type ResolveInvitationParams struct {
	Body ResolveInvitationRequest
}

func (c *HumanSessionClient) ResolveInvitation(ctx context.Context, req ResolveInvitationParams) (InvitationResolution, error) {
	p := map[string]any{}

	var out InvitationResolution
	err := c.core.call(ctx, "resolveInvitation", p, req.Body, &out)
	return out, err
}

type AcceptInvitationParams struct {
	Body AcceptInvitationRequest
}

func (c *HumanSessionClient) AcceptInvitation(ctx context.Context, req AcceptInvitationParams) (AuthUser, error) {
	p := map[string]any{}

	var out AuthUser
	err := c.core.call(ctx, "acceptInvitation", p, req.Body, &out)
	return out, err
}

type ListCompaniesParams struct {
	Page    Optional[int64]
	PerPage Optional[int64]
}

func (c *HumanSessionClient) ListCompanies(ctx context.Context, req ListCompaniesParams) (CompanyCollection, error) {
	p := map[string]any{}
	if req.Page.Set {
		p["page"] = req.Page.Value
	}
	if req.PerPage.Set {
		p["per_page"] = req.PerPage.Value
	}
	var out CompanyCollection
	err := c.core.call(ctx, "listCompanies", p, nil, &out)
	return out, err
}

type CreateCompanyParams struct {
	Body CompanyCreateRequest
}

func (c *HumanSessionClient) CreateCompany(ctx context.Context, req CreateCompanyParams) (Company, error) {
	p := map[string]any{}

	var out Company
	err := c.core.call(ctx, "createCompany", p, req.Body, &out)
	return out, err
}

type GetCompanyParams struct {
	CompanyID string
}

func (c *HumanSessionClient) GetCompany(ctx context.Context, req GetCompanyParams) (Company, error) {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	var out Company
	err := c.core.call(ctx, "getCompany", p, nil, &out)
	return out, err
}

type UpdateCompanyParams struct {
	CompanyID string
	Body      CompanyUpdateRequest
}

func (c *HumanSessionClient) UpdateCompany(ctx context.Context, req UpdateCompanyParams) (Company, error) {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	var out Company
	err := c.core.call(ctx, "updateCompany", p, req.Body, &out)
	return out, err
}

type DeleteCompanyParams struct {
	CompanyID string
}

func (c *HumanSessionClient) DeleteCompany(ctx context.Context, req DeleteCompanyParams) (CleanupResult, error) {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	var out CleanupResult
	err := c.core.call(ctx, "deleteCompany", p, nil, &out)
	return out, err
}

type GetCompanyUsageParams struct {
	CompanyID string
	From      Optional[string]
	To        Optional[string]
	APIKeyID  Optional[string]
	Page      Optional[int64]
	PerPage   Optional[int64]
}

func (c *HumanSessionClient) GetCompanyUsage(ctx context.Context, req GetCompanyUsageParams) (UsageReportCollection, error) {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	if req.From.Set {
		p["from"] = req.From.Value
	}
	if req.To.Set {
		p["to"] = req.To.Value
	}
	if req.APIKeyID.Set {
		p["api_key_id"] = req.APIKeyID.Value
	}
	if req.Page.Set {
		p["page"] = req.Page.Value
	}
	if req.PerPage.Set {
		p["per_page"] = req.PerPage.Value
	}
	var out UsageReportCollection
	err := c.core.call(ctx, "getCompanyUsage", p, nil, &out)
	return out, err
}

type ListCompanyMembersParams struct {
	CompanyID string
	Page      Optional[int64]
	PerPage   Optional[int64]
}

func (c *HumanSessionClient) ListCompanyMembers(ctx context.Context, req ListCompanyMembersParams) (CompanyMemberCollection, error) {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	if req.Page.Set {
		p["page"] = req.Page.Value
	}
	if req.PerPage.Set {
		p["per_page"] = req.PerPage.Value
	}
	var out CompanyMemberCollection
	err := c.core.call(ctx, "listCompanyMembers", p, nil, &out)
	return out, err
}

type UpdateCompanyMemberParams struct {
	CompanyID string
	UserID    string
	Body      CompanyMemberRoleUpdateRequest
}

func (c *HumanSessionClient) UpdateCompanyMember(ctx context.Context, req UpdateCompanyMemberParams) (CompanyMember, error) {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	p["user_id"] = req.UserID
	var out CompanyMember
	err := c.core.call(ctx, "updateCompanyMember", p, req.Body, &out)
	return out, err
}

type DeleteCompanyMemberParams struct {
	CompanyID string
	UserID    string
}

func (c *HumanSessionClient) DeleteCompanyMember(ctx context.Context, req DeleteCompanyMemberParams) error {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	p["user_id"] = req.UserID
	return c.core.call(ctx, "deleteCompanyMember", p, nil, nil)
}

type ListCompanyInvitationsParams struct {
	CompanyID       string
	Page            Optional[int64]
	PerPage         Optional[int64]
	ExcludeAccepted Optional[int64]
}

func (c *HumanSessionClient) ListCompanyInvitations(ctx context.Context, req ListCompanyInvitationsParams) (CompanyInvitationCollection, error) {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	if req.Page.Set {
		p["page"] = req.Page.Value
	}
	if req.PerPage.Set {
		p["per_page"] = req.PerPage.Value
	}
	if req.ExcludeAccepted.Set {
		p["exclude_accepted"] = req.ExcludeAccepted.Value
	}
	var out CompanyInvitationCollection
	err := c.core.call(ctx, "listCompanyInvitations", p, nil, &out)
	return out, err
}

type InviteCompanyMemberParams struct {
	CompanyID string
	Body      CompanyInvitationCreateRequest
}

func (c *HumanSessionClient) InviteCompanyMember(ctx context.Context, req InviteCompanyMemberParams) (CompanyInvitation, error) {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	var out CompanyInvitation
	err := c.core.call(ctx, "inviteCompanyMember", p, req.Body, &out)
	return out, err
}

type DeleteCompanyInvitationParams struct {
	CompanyID    string
	InvitationID string
}

func (c *HumanSessionClient) DeleteCompanyInvitation(ctx context.Context, req DeleteCompanyInvitationParams) error {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	p["invitation_id"] = req.InvitationID
	return c.core.call(ctx, "deleteCompanyInvitation", p, nil, nil)
}

type ResendCompanyInvitationParams struct {
	CompanyID    string
	InvitationID string
}

func (c *HumanSessionClient) ResendCompanyInvitation(ctx context.Context, req ResendCompanyInvitationParams) (CompanyInvitation, error) {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	p["invitation_id"] = req.InvitationID
	var out CompanyInvitation
	err := c.core.call(ctx, "resendCompanyInvitation", p, nil, &out)
	return out, err
}

type ListCompanyProjectsParams struct {
	CompanyID string
	Page      Optional[int64]
	PerPage   Optional[int64]
}

func (c *HumanSessionClient) ListCompanyProjects(ctx context.Context, req ListCompanyProjectsParams) (ProjectCollection, error) {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	if req.Page.Set {
		p["page"] = req.Page.Value
	}
	if req.PerPage.Set {
		p["per_page"] = req.PerPage.Value
	}
	var out ProjectCollection
	err := c.core.call(ctx, "listCompanyProjects", p, nil, &out)
	return out, err
}

type CreateProjectParams struct {
	CompanyID string
	Body      ProjectCreateRequest
}

func (c *HumanSessionClient) CreateProject(ctx context.Context, req CreateProjectParams) (Project, error) {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	var out Project
	err := c.core.call(ctx, "createProject", p, req.Body, &out)
	return out, err
}

type GetCompanyBillingWalletParams struct {
	CompanyID string
}

func (c *HumanSessionClient) GetCompanyBillingWallet(ctx context.Context, req GetCompanyBillingWalletParams) (BillingWallet, error) {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	var out BillingWallet
	err := c.core.call(ctx, "getCompanyBillingWallet", p, nil, &out)
	return out, err
}

type ListCompanyBillingTransactionsParams struct {
	CompanyID string
	Page      Optional[int64]
	PerPage   Optional[int64]
}

func (c *HumanSessionClient) ListCompanyBillingTransactions(ctx context.Context, req ListCompanyBillingTransactionsParams) (BillingTransactionCollection, error) {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	if req.Page.Set {
		p["page"] = req.Page.Value
	}
	if req.PerPage.Set {
		p["per_page"] = req.PerPage.Value
	}
	var out BillingTransactionCollection
	err := c.core.call(ctx, "listCompanyBillingTransactions", p, nil, &out)
	return out, err
}

type QuoteCompanyBillingTopupParams struct {
	CompanyID string
	Body      BillingTopupQuoteRequest
}

func (c *HumanSessionClient) QuoteCompanyBillingTopup(ctx context.Context, req QuoteCompanyBillingTopupParams) (BillingTopupQuote, error) {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	var out BillingTopupQuote
	err := c.core.call(ctx, "quoteCompanyBillingTopup", p, req.Body, &out)
	return out, err
}

type CreateCompanyBillingTopupParams struct {
	CompanyID string
	Body      BillingTopupRequest
}

func (c *HumanSessionClient) CreateCompanyBillingTopup(ctx context.Context, req CreateCompanyBillingTopupParams) (BillingTopupCheckout, error) {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	var out BillingTopupCheckout
	err := c.core.call(ctx, "createCompanyBillingTopup", p, req.Body, &out)
	return out, err
}

type SetupCompanyBillingPaymentMethodParams struct {
	CompanyID string
	Body      BillingPaymentMethodSetupRequest
}

func (c *HumanSessionClient) SetupCompanyBillingPaymentMethod(ctx context.Context, req SetupCompanyBillingPaymentMethodParams) (BillingPaymentMethodSetup, error) {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	var out BillingPaymentMethodSetup
	err := c.core.call(ctx, "setupCompanyBillingPaymentMethod", p, req.Body, &out)
	return out, err
}

type UpdateCompanyAutoRechargeParams struct {
	CompanyID string
	Body      BillingAutoRechargeUpdateRequest
}

func (c *HumanSessionClient) UpdateCompanyAutoRecharge(ctx context.Context, req UpdateCompanyAutoRechargeParams) (BillingAutoRecharge, error) {
	p := map[string]any{}
	p["company_id"] = req.CompanyID
	var out BillingAutoRecharge
	err := c.core.call(ctx, "updateCompanyAutoRecharge", p, req.Body, &out)
	return out, err
}

type ReceiveStripeBillingWebhookParams struct {
	StripeSignature string
	Body            []byte
}

func (c *PublicCallbackClient) ReceiveStripeBillingWebhook(ctx context.Context, req ReceiveStripeBillingWebhookParams) (BillingWebhookOk, error) {
	p := map[string]any{}
	p["Stripe-Signature"] = req.StripeSignature
	var out BillingWebhookOk
	err := c.core.call(ctx, "receiveStripeBillingWebhook", p, req.Body, &out)
	return out, err
}

type GetProjectSpendLimitParams struct {
	ProjectID string
}

func (c *HumanSessionClient) GetProjectSpendLimit(ctx context.Context, req GetProjectSpendLimitParams) (BillingSpendLimit, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	var out BillingSpendLimit
	err := c.core.call(ctx, "getProjectSpendLimit", p, nil, &out)
	return out, err
}

type UpdateProjectSpendLimitParams struct {
	ProjectID string
	Body      BillingSpendLimitUpdateRequest
}

func (c *HumanSessionClient) UpdateProjectSpendLimit(ctx context.Context, req UpdateProjectSpendLimitParams) (BillingSpendLimit, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	var out BillingSpendLimit
	err := c.core.call(ctx, "updateProjectSpendLimit", p, req.Body, &out)
	return out, err
}

type GetAPIKeySpendLimitParams struct {
	KeyID           string
	XEnvaiProjectID string
}

func (c *HumanSessionClient) GetAPIKeySpendLimit(ctx context.Context, req GetAPIKeySpendLimitParams) (BillingSpendLimit, error) {
	p := map[string]any{}
	p["key_id"] = req.KeyID
	p["X-Envai-Project-Id"] = req.XEnvaiProjectID
	var out BillingSpendLimit
	err := c.core.call(ctx, "getApiKeySpendLimit", p, nil, &out)
	return out, err
}

type UpdateAPIKeySpendLimitParams struct {
	KeyID           string
	XEnvaiProjectID string
	Body            BillingSpendLimitUpdateRequest
}

func (c *HumanSessionClient) UpdateAPIKeySpendLimit(ctx context.Context, req UpdateAPIKeySpendLimitParams) (BillingSpendLimit, error) {
	p := map[string]any{}
	p["key_id"] = req.KeyID
	p["X-Envai-Project-Id"] = req.XEnvaiProjectID
	var out BillingSpendLimit
	err := c.core.call(ctx, "updateApiKeySpendLimit", p, req.Body, &out)
	return out, err
}

type GetProjectParams struct {
	ProjectID string
}

func (c *HumanSessionClient) GetProject(ctx context.Context, req GetProjectParams) (Project, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	var out Project
	err := c.core.call(ctx, "getProject", p, nil, &out)
	return out, err
}

type UpdateProjectParams struct {
	ProjectID string
	Body      ProjectUpdateRequest
}

func (c *HumanSessionClient) UpdateProject(ctx context.Context, req UpdateProjectParams) (Project, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	var out Project
	err := c.core.call(ctx, "updateProject", p, req.Body, &out)
	return out, err
}

type DeleteProjectParams struct {
	ProjectID string
}

func (c *HumanSessionClient) DeleteProject(ctx context.Context, req DeleteProjectParams) (CleanupResult, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	var out CleanupResult
	err := c.core.call(ctx, "deleteProject", p, nil, &out)
	return out, err
}

type ListProjectSkillsParams struct {
	ProjectID string
}

func (c *Client) ListProjectSkills(ctx context.Context, req ListProjectSkillsParams) ([]ProjectSkill, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	var out []ProjectSkill
	err := c.call(ctx, "listProjectSkills", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) ListProjectSkills(ctx context.Context, req ListProjectSkillsParams) ([]ProjectSkill, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	var out []ProjectSkill
	err := c.core.call(ctx, "listProjectSkills", p, nil, &out)
	return out, err
}

type CreateProjectSkillParams struct {
	ProjectID string
	Body      ProjectSkillCreateRequest
}

func (c *Client) CreateProjectSkill(ctx context.Context, req CreateProjectSkillParams) (ProjectSkill, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	var out ProjectSkill
	err := c.call(ctx, "createProjectSkill", p, req.Body, &out)
	return out, err
}

func (c *HumanSessionClient) CreateProjectSkill(ctx context.Context, req CreateProjectSkillParams) (ProjectSkill, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	var out ProjectSkill
	err := c.core.call(ctx, "createProjectSkill", p, req.Body, &out)
	return out, err
}

type GetProjectSkillParams struct {
	ProjectID string
	SkillID   string
}

func (c *Client) GetProjectSkill(ctx context.Context, req GetProjectSkillParams) (ProjectSkill, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	p["skill_id"] = req.SkillID
	var out ProjectSkill
	err := c.call(ctx, "getProjectSkill", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) GetProjectSkill(ctx context.Context, req GetProjectSkillParams) (ProjectSkill, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	p["skill_id"] = req.SkillID
	var out ProjectSkill
	err := c.core.call(ctx, "getProjectSkill", p, nil, &out)
	return out, err
}

type UpdateProjectSkillParams struct {
	ProjectID string
	SkillID   string
	Body      ProjectSkillUpdateRequest
}

func (c *Client) UpdateProjectSkill(ctx context.Context, req UpdateProjectSkillParams) (ProjectSkill, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	p["skill_id"] = req.SkillID
	var out ProjectSkill
	err := c.call(ctx, "updateProjectSkill", p, req.Body, &out)
	return out, err
}

func (c *HumanSessionClient) UpdateProjectSkill(ctx context.Context, req UpdateProjectSkillParams) (ProjectSkill, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	p["skill_id"] = req.SkillID
	var out ProjectSkill
	err := c.core.call(ctx, "updateProjectSkill", p, req.Body, &out)
	return out, err
}

type DeleteProjectSkillParams struct {
	ProjectID string
	SkillID   string
}

func (c *Client) DeleteProjectSkill(ctx context.Context, req DeleteProjectSkillParams) error {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	p["skill_id"] = req.SkillID
	return c.call(ctx, "deleteProjectSkill", p, nil, nil)
}

func (c *HumanSessionClient) DeleteProjectSkill(ctx context.Context, req DeleteProjectSkillParams) error {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	p["skill_id"] = req.SkillID
	return c.core.call(ctx, "deleteProjectSkill", p, nil, nil)
}

type ListProjectMembersParams struct {
	ProjectID string
	Page      Optional[int64]
	PerPage   Optional[int64]
}

func (c *HumanSessionClient) ListProjectMembers(ctx context.Context, req ListProjectMembersParams) (ProjectMemberCollection, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	if req.Page.Set {
		p["page"] = req.Page.Value
	}
	if req.PerPage.Set {
		p["per_page"] = req.PerPage.Value
	}
	var out ProjectMemberCollection
	err := c.core.call(ctx, "listProjectMembers", p, nil, &out)
	return out, err
}

type AssignProjectMemberParams struct {
	ProjectID string
	UserID    string
}

func (c *HumanSessionClient) AssignProjectMember(ctx context.Context, req AssignProjectMemberParams) (ProjectMember, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	p["user_id"] = req.UserID
	var out ProjectMember
	err := c.core.call(ctx, "assignProjectMember", p, nil, &out)
	return out, err
}

type UnassignProjectMemberParams struct {
	ProjectID string
	UserID    string
}

func (c *HumanSessionClient) UnassignProjectMember(ctx context.Context, req UnassignProjectMemberParams) error {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	p["user_id"] = req.UserID
	return c.core.call(ctx, "unassignProjectMember", p, nil, nil)
}

type GetProjectUsageParams struct {
	ProjectID       string
	XEnvaiProjectID Optional[string]
	From            Optional[string]
	To              Optional[string]
	APIKeyID        Optional[string]
	Page            Optional[int64]
	PerPage         Optional[int64]
}

func (c *Client) GetProjectUsage(ctx context.Context, req GetProjectUsageParams) (UsageReportCollection, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	if req.From.Set {
		p["from"] = req.From.Value
	}
	if req.To.Set {
		p["to"] = req.To.Value
	}
	if req.APIKeyID.Set {
		p["api_key_id"] = req.APIKeyID.Value
	}
	if req.Page.Set {
		p["page"] = req.Page.Value
	}
	if req.PerPage.Set {
		p["per_page"] = req.PerPage.Value
	}
	var out UsageReportCollection
	err := c.call(ctx, "getProjectUsage", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) GetProjectUsage(ctx context.Context, req GetProjectUsageParams) (UsageReportCollection, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	if req.From.Set {
		p["from"] = req.From.Value
	}
	if req.To.Set {
		p["to"] = req.To.Value
	}
	if req.APIKeyID.Set {
		p["api_key_id"] = req.APIKeyID.Value
	}
	if req.Page.Set {
		p["page"] = req.Page.Value
	}
	if req.PerPage.Set {
		p["per_page"] = req.PerPage.Value
	}
	var out UsageReportCollection
	err := c.core.call(ctx, "getProjectUsage", p, nil, &out)
	return out, err
}

type GetProjectLogsParams struct {
	ProjectID       string
	XEnvaiProjectID Optional[string]
	View            Optional[string]
	From            Optional[string]
	To              Optional[string]
	APIKeyID        Optional[string]
	ChatID          Optional[string]
	Type            Optional[string]
	Types           Optional[[]string]
	WorkspaceIDs    Optional[[]string]
	APIKeyIDs       Optional[[]string]
	Page            Optional[int64]
	PerPage         Optional[int64]
}

func (c *Client) GetProjectLogs(ctx context.Context, req GetProjectLogsParams) (json.RawMessage, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	if req.View.Set {
		p["view"] = req.View.Value
	}
	if req.From.Set {
		p["from"] = req.From.Value
	}
	if req.To.Set {
		p["to"] = req.To.Value
	}
	if req.APIKeyID.Set {
		p["api_key_id"] = req.APIKeyID.Value
	}
	if req.ChatID.Set {
		p["chat_id"] = req.ChatID.Value
	}
	if req.Type.Set {
		p["type"] = req.Type.Value
	}
	if req.Types.Set {
		p["types[]"] = req.Types.Value
	}
	if req.WorkspaceIDs.Set {
		p["workspace_ids[]"] = req.WorkspaceIDs.Value
	}
	if req.APIKeyIDs.Set {
		p["api_key_ids[]"] = req.APIKeyIDs.Value
	}
	if req.Page.Set {
		p["page"] = req.Page.Value
	}
	if req.PerPage.Set {
		p["per_page"] = req.PerPage.Value
	}
	var out json.RawMessage
	err := c.call(ctx, "getProjectLogs", p, nil, &out)
	return out, err
}

func (c *HumanSessionClient) GetProjectLogs(ctx context.Context, req GetProjectLogsParams) (json.RawMessage, error) {
	p := map[string]any{}
	p["project_id"] = req.ProjectID
	if req.XEnvaiProjectID.Set {
		p["X-Envai-Project-Id"] = req.XEnvaiProjectID.Value
	}
	if req.View.Set {
		p["view"] = req.View.Value
	}
	if req.From.Set {
		p["from"] = req.From.Value
	}
	if req.To.Set {
		p["to"] = req.To.Value
	}
	if req.APIKeyID.Set {
		p["api_key_id"] = req.APIKeyID.Value
	}
	if req.ChatID.Set {
		p["chat_id"] = req.ChatID.Value
	}
	if req.Type.Set {
		p["type"] = req.Type.Value
	}
	if req.Types.Set {
		p["types[]"] = req.Types.Value
	}
	if req.WorkspaceIDs.Set {
		p["workspace_ids[]"] = req.WorkspaceIDs.Value
	}
	if req.APIKeyIDs.Set {
		p["api_key_ids[]"] = req.APIKeyIDs.Value
	}
	if req.Page.Set {
		p["page"] = req.Page.Value
	}
	if req.PerPage.Set {
		p["per_page"] = req.PerPage.Value
	}
	var out json.RawMessage
	err := c.core.call(ctx, "getProjectLogs", p, nil, &out)
	return out, err
}

type ListUsersParams struct {
	Page    Optional[int64]
	PerPage Optional[int64]
}

func (c *HumanSessionClient) ListUsers(ctx context.Context, req ListUsersParams) (AuthUserCollection, error) {
	p := map[string]any{}
	if req.Page.Set {
		p["page"] = req.Page.Value
	}
	if req.PerPage.Set {
		p["per_page"] = req.PerPage.Value
	}
	var out AuthUserCollection
	err := c.core.call(ctx, "listUsers", p, nil, &out)
	return out, err
}

type GetUserParams struct {
	UserID string
}

func (c *HumanSessionClient) GetUser(ctx context.Context, req GetUserParams) (AuthUser, error) {
	p := map[string]any{}
	p["user_id"] = req.UserID
	var out AuthUser
	err := c.core.call(ctx, "getUser", p, nil, &out)
	return out, err
}

type UpdateUserPlatformRoleParams struct {
	UserID string
	Body   PlatformRoleUpdateRequest
}

func (c *HumanSessionClient) UpdateUserPlatformRole(ctx context.Context, req UpdateUserPlatformRoleParams) (AuthUser, error) {
	p := map[string]any{}
	p["user_id"] = req.UserID
	var out AuthUser
	err := c.core.call(ctx, "updateUserPlatformRole", p, req.Body, &out)
	return out, err
}

type ReceiveElevenLabsCallbackParams struct {
	ElevenLabsSignature string
	Body                []byte
}

func (c *PublicCallbackClient) ReceiveElevenLabsCallback(ctx context.Context, req ReceiveElevenLabsCallbackParams) (ReceiveElevenLabsCallbackResult, error) {
	p := map[string]any{}
	p["ElevenLabs-Signature"] = req.ElevenLabsSignature
	var out ReceiveElevenLabsCallbackResult
	err := c.core.call(ctx, "receiveElevenLabsCallback", p, req.Body, &out)
	return out, err
}

type InternalWikiDispatchParams struct {
	Body InternalWikiDispatchRequest
}

func (c *InternalServiceClient) InternalWikiDispatch(ctx context.Context, req InternalWikiDispatchParams) (map[string]json.RawMessage, error) {
	p := map[string]any{}

	var out map[string]json.RawMessage
	err := c.core.call(ctx, "internalWikiDispatch", p, req.Body, &out)
	return out, err
}

type InternalChatAttachmentResolveParams struct {
	Body InternalAttachmentResolveRequest
}

func (c *InternalServiceClient) InternalChatAttachmentResolve(ctx context.Context, req InternalChatAttachmentResolveParams) (json.RawMessage, error) {
	p := map[string]any{}

	var out json.RawMessage
	err := c.core.call(ctx, "internalChatAttachmentResolve", p, req.Body, &out)
	return out, err
}

type CheckAdmissionBillingParams struct {
	Body InternalBillingAdmissionRequest
}

func (c *BillingServiceClient) CheckAdmissionBilling(ctx context.Context, req CheckAdmissionBillingParams) (CheckAdmissionBillingResult, error) {
	p := map[string]any{}

	var out CheckAdmissionBillingResult
	err := c.core.call(ctx, "checkAdmissionBilling", p, req.Body, &out)
	return out, err
}

type ReserveBillingParams struct {
	Body InternalBillingReserveRequest
}

func (c *BillingServiceClient) ReserveBilling(ctx context.Context, req ReserveBillingParams) (InternalBillingReservation, error) {
	p := map[string]any{}

	var out InternalBillingReservation
	err := c.core.call(ctx, "reserveBilling", p, req.Body, &out)
	return out, err
}

type SettleBillingParams struct {
	ReservationID string
	Body          InternalBillingSettleRequest
}

func (c *BillingServiceClient) SettleBilling(ctx context.Context, req SettleBillingParams) (SettleBillingResult, error) {
	p := map[string]any{}
	p["reservation_id"] = req.ReservationID
	var out SettleBillingResult
	err := c.core.call(ctx, "settleBilling", p, req.Body, &out)
	return out, err
}

type ReleaseBillingParams struct {
	ReservationID string
	Body          InternalBillingReleaseRequest
}

func (c *BillingServiceClient) ReleaseBilling(ctx context.Context, req ReleaseBillingParams) (ReleaseBillingResult, error) {
	p := map[string]any{}
	p["reservation_id"] = req.ReservationID
	var out ReleaseBillingResult
	err := c.core.call(ctx, "releaseBilling", p, req.Body, &out)
	return out, err
}

type RecoverProtectedContextParams struct {
	ChatID string
	TurnID string
}

func (c *Client) RecoverProtectedContext(ctx context.Context, req RecoverProtectedContextParams) (ProtectedContextResponse, error) {
	p := map[string]any{}
	p["chat_id"] = req.ChatID
	p["turn_id"] = req.TurnID
	var out ProtectedContextResponse
	err := c.call(ctx, "recoverProtectedContext", p, nil, &out)
	return out, err
}

type SendChatMessageWithModelParams struct {
	ChatID         string
	IdempotencyKey Optional[string]
	Body           ChatMessageWithModelRequest
}

func (c *Client) SendChatMessageWithModel(ctx context.Context, req SendChatMessageWithModelParams) (ChatMessageAccepted, error) {
	p := map[string]any{}
	p["chat_id"] = req.ChatID
	if req.IdempotencyKey.Set {
		p["Idempotency-Key"] = req.IdempotencyKey.Value
	}
	var out ChatMessageAccepted
	err := c.call(ctx, "sendChatMessageWithModel", p, req.Body, &out)
	return out, err
}
